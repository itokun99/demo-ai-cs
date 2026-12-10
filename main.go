package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	accountID  int64
	inboxID    int64
	cwSecret   string
	wahaSecret string
	knowledge  string
}

func readConfig() (config, error) {
	for _, name := range []string{
		"CHATWOOT_URL", "CHATWOOT_API_TOKEN", "CHATWOOT_WEBHOOK_SECRET", "WAHA_URL",
		"WAHA_WEBHOOK_SECRET", "WAHA_API_KEY", "AI_BASE_URL", "AI_MODEL", "AI_API_KEY", "KNOWLEDGE_PATH",
	} {
		value := strings.TrimSpace(os.Getenv(name))
		if value == "" || value == "REPLACE_ME" {
			return config{}, fmt.Errorf("set %s", name)
		}
	}
	account, err := strconv.ParseInt(os.Getenv("CHATWOOT_ACCOUNT_ID"), 10, 64)
	if err != nil || account <= 0 {
		return config{}, fmt.Errorf("CHATWOOT_ACCOUNT_ID must be a positive integer")
	}
	inbox, err := strconv.ParseInt(os.Getenv("CHATWOOT_INBOX_ID"), 10, 64)
	if err != nil || inbox <= 0 {
		return config{}, fmt.Errorf("CHATWOOT_INBOX_ID must be a positive integer")
	}
	return config{account, inbox, os.Getenv("CHATWOOT_WEBHOOK_SECRET"), os.Getenv("WAHA_WEBHOOK_SECRET"),
		os.Getenv("KNOWLEDGE_PATH")}, nil
}

func newBridge(s store, c config, kb knowledge) (bridge, error) {
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: refuseRedirect}
	cw, err := newEndpoint(client, os.Getenv("CHATWOOT_URL"), "api_access_token", os.Getenv("CHATWOOT_API_TOKEN"))
	if err != nil {
		return bridge{}, fmt.Errorf("CHATWOOT_URL: %w", err)
	}
	cw.base += "/api/v1/accounts/" + strconv.FormatInt(c.accountID, 10)
	wa, err := newEndpoint(client, os.Getenv("WAHA_URL"), "X-Api-Key", os.Getenv("WAHA_API_KEY"))
	if err != nil {
		return bridge{}, fmt.Errorf("WAHA_URL: %w", err)
	}
	raw := os.Getenv("WAHA_SEND_ENABLED")
	send := true
	if raw != "" {
		send, err = strconv.ParseBool(raw)
		if err != nil {
			return bridge{}, fmt.Errorf("WAHA_SEND_ENABLED must be a boolean")
		}
	}
	ai, err := newEndpoint(&http.Client{Timeout: 30 * time.Second, CheckRedirect: refuseRedirect},
		os.Getenv("AI_BASE_URL"), "Authorization", "Bearer "+os.Getenv("AI_API_KEY"))
	if err != nil || (!strings.HasPrefix(ai.base, "https://") && os.Getenv("AI_ALLOW_INSECURE_HTTP") != "true") {
		return bridge{}, fmt.Errorf("AI_BASE_URL must be an HTTPS OpenAI-compatible base URL")
	}
	return bridge{s, chatwoot{cw, c.inboxID}, waha{wa, send}, classifier{ai, os.Getenv("AI_MODEL"), kb}}, nil
}

func refuseRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

func run(ctx context.Context) error {
	c, err := readConfig()
	if err != nil {
		return err
	}
	f, err := os.Open(c.knowledge)
	if err != nil {
		return fmt.Errorf("open knowledge: %w", err)
	}
	kb, err := readKnowledge(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := pgxpool.New(startup, "")
	if err != nil {
		return fmt.Errorf("configure PostgreSQL: %w", err)
	}
	defer db.Close()
	s := store{db, c.inboxID}
	b, err := newBridge(s, c, kb)
	if err != nil {
		return err
	}
	if _, err := db.Exec(startup, schema); err != nil {
		return fmt.Errorf("initialize PostgreSQL schema: %w", err)
	}
	conn, err := db.Acquire(startup)
	if err != nil {
		return fmt.Errorf("reserve worker connection: %w", err)
	}
	defer conn.Release()
	if err := s.lock(startup, conn); err != nil {
		return err
	}
	cancel()

	h := hooks{s, c.wahaSecret, c.cwSecret, c.accountID}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhooks/waha", h.inbound)
	mux.HandleFunc("POST /webhooks/chatwoot", h.outbound)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		probe, stop := context.WithTimeout(r.Context(), 2*time.Second)
		defer stop()
		if err := db.Ping(probe); err != nil {
			http.Error(w, "postgres unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return serve(ctx, mux, func(ctx context.Context) error { return b.work(ctx, conn) })
}

func serve(ctx context.Context, mux http.Handler, work func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout: 8 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second}
	listen := make(chan error, 1)
	go func() { listen <- server.ListenAndServe() }()
	worker := make(chan error, 1)
	go func() { worker <- work(ctx) }()
	var serveErr error
	workerActive := true
	select {
	case <-ctx.Done():
	case serveErr = <-listen:
	case serveErr = <-worker:
		workerActive = false
	}
	cancel()
	stop, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer done()
	shutdownErr := server.Shutdown(stop)
	if workerActive {
		shutdownErr = errors.Join(shutdownErr, <-worker)
	}
	return errors.Join(serveErr, shutdownErr)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("bridge.stopped", "error", err)
		os.Exit(1)
	}
}
