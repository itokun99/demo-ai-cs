package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newClassifier(kb knowledge) (classifier, error) {
	ai, err := newEndpoint(newClient(30*time.Second), os.Getenv("AI_BASE_URL"), "Authorization",
		"Bearer "+os.Getenv("AI_API_KEY"))
	if err != nil || (!strings.HasPrefix(ai.base, "https://") && os.Getenv("AI_ALLOW_INSECURE_HTTP") != "true") {
		return classifier{}, fmt.Errorf("AI_BASE_URL must be an HTTPS OpenAI-compatible base URL")
	}
	return classifier{ai, os.Getenv("AI_MODEL"), kb}, nil
}

func newClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

type channelRegistration struct {
	db        *pgxpool.Pool
	accountID int64
	chatwoot  endpoint
	ai        classifier
	mux       *http.ServeMux
	workers   []worker
	releases  []func()
}

func registerChannels(ctx context.Context, db *pgxpool.Pool, c config, ai classifier, mux *http.ServeMux) ([]worker, []func(), error) {
	if c.whatsapp.id == 0 && c.telegram.id == 0 {
		return nil, nil, nil
	}
	client := newClient(15 * time.Second)
	cw, err := newEndpoint(client, os.Getenv("CHATWOOT_URL"), "api_access_token", os.Getenv("CHATWOOT_API_TOKEN"))
	if err != nil {
		return nil, nil, fmt.Errorf("CHATWOOT_URL: %w", err)
	}
	cw.base += "/api/v1/accounts/" + strconv.FormatInt(c.accountID, 10)
	reg := channelRegistration{db: db, accountID: c.accountID, chatwoot: cw, ai: ai, mux: mux}
	err = reg.whatsapp(ctx, c.whatsapp, client)
	if err == nil {
		err = reg.telegram(ctx, c)
	}
	return reg.workers, reg.releases, err
}

func (r *channelRegistration) add(ctx context.Context, h hooks, name string, sender textSender) error {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("reserve %s worker connection: %w", name, err)
	}
	r.releases = append(r.releases, conn.Release)
	if err := h.store.lock(ctx, conn); err != nil {
		return err
	}
	b := bridge{h.store, chatwoot{r.chatwoot, h.store.inboxID, name}, sender, r.ai}
	r.workers = append(r.workers, func(ctx context.Context) error { return b.work(ctx, conn) })
	return nil
}

func (r *channelRegistration) whatsapp(ctx context.Context, inbox inboxConfig, client *http.Client) error {
	if inbox.id == 0 {
		return nil
	}
	wa, err := newEndpoint(client, os.Getenv("WAHA_URL"), "X-Api-Key", os.Getenv("WAHA_API_KEY"))
	if err != nil {
		return fmt.Errorf("WAHA_URL: %w", err)
	}
	send := true
	if raw := os.Getenv("WAHA_SEND_ENABLED"); raw != "" {
		send, err = strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("WAHA_SEND_ENABLED must be a boolean")
		}
	}
	h := hooks{store{r.db, inbox.id}, os.Getenv("WAHA_WEBHOOK_SECRET"), inbox.secret, r.accountID}
	r.mux.HandleFunc("POST /webhooks/waha", h.inbound)
	r.mux.HandleFunc("POST /webhooks/chatwoot", h.outbound)
	return r.add(ctx, h, "WhatsApp", waha{wa, send})
}

func (r *channelRegistration) telegram(ctx context.Context, c config) error {
	if c.telegram.id == 0 {
		return nil
	}
	base := os.Getenv("TELEGRAM_API_BASE_URL")
	if base == "" {
		base = "https://api.telegram.org"
	}
	api, err := newEndpoint(newClient(35*time.Second), base, "", "")
	if err != nil {
		return fmt.Errorf("TELEGRAM_API_BASE_URL: %w", err)
	}
	api.base += "/bot" + c.telegramToken
	t := telegram{api}
	h := hooks{store: store{r.db, c.telegram.id}, cwSecret: c.telegram.secret, accountID: r.accountID}
	r.mux.HandleFunc("POST /webhooks/chatwoot/telegram", h.outbound)
	if err := r.add(ctx, h, "Telegram", t); err != nil {
		return err
	}
	r.workers = append(r.workers, func(ctx context.Context) error { return t.poll(ctx, h.store) })
	return nil
}
