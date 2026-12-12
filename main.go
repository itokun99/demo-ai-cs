package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type worker func(context.Context) error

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
	ai, err := newClassifier(kb)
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
	if _, err := db.Exec(startup, schema); err != nil {
		return fmt.Errorf("initialize PostgreSQL schema: %w", err)
	}

	mux := http.NewServeMux()
	workers, releases, err := registerChannels(startup, db, c, ai, mux)
	for _, release := range releases {
		defer release()
	}
	if err != nil {
		return err
	}
	cancel()

	widget := widgetAPI{ai: ai, contacts: c.widgetContacts, slots: make(chan struct{}, 4)}
	mux.HandleFunc("GET /api/widget/contacts", widget.contactInfo)
	mux.HandleFunc("POST /api/widget/chat", widget.chat)
	if dir := os.Getenv("WIDGET_DIST_DIR"); dir != "" {
		mux.Handle("GET /{$}", http.FileServer(http.Dir(dir)))
		mux.Handle("GET /assets/", http.FileServer(http.Dir(dir)))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		probe, stop := context.WithTimeout(r.Context(), 2*time.Second)
		defer stop()
		if err := db.Ping(probe); err != nil {
			http.Error(w, "postgres unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return serve(ctx, mux, workers)
}

func serve(ctx context.Context, mux http.Handler, workers []worker) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout: 8 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 30 * time.Second}
	listen := make(chan error, 1)
	go func() { listen <- server.ListenAndServe() }()
	results := make(chan error, len(workers))
	for _, work := range workers {
		go func() { results <- work(ctx) }()
	}
	var serveErr error
	pending := len(workers)
	select {
	case <-ctx.Done():
	case serveErr = <-listen:
	case serveErr = <-results:
		pending--
	}
	cancel()
	stop, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer done()
	shutdownErr := server.Shutdown(stop)
	for range pending {
		shutdownErr = errors.Join(shutdownErr, <-results)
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
