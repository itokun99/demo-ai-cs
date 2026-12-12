package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type endpoint struct {
	base   string
	header string
	token  string
	client *http.Client
}

func newEndpoint(client *http.Client, base, header, token string) (endpoint, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		return endpoint{}, fmt.Errorf("expected an HTTP(S) base URL without credentials, query, or fragment")
	}
	return endpoint{strings.TrimRight(base, "/"), header, token, client}, nil
}

func (e endpoint) request(ctx context.Context, method, path string, input, output any) (err error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, e.base+path, body)
	if err != nil {
		return fmt.Errorf("build HTTP request: %w", err)
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if e.header != "" {
		req.Header.Set(e.header, e.token)
	}
	res, err := e.client.Do(req)
	if err != nil {
		var transportErr *url.Error
		if errors.As(err, &transportErr) {
			err = transportErr.Err
		}
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() {
		if closeErr := res.Body.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close HTTP response: %w", closeErr)
		}
	}()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d", method, path, res.StatusCode)
	}
	if output != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(output); err != nil {
			return fmt.Errorf("decode %s %s: %w", method, path, err)
		}
	}
	return nil
}

type chatwoot struct {
	endpoint
	inboxID     int64
	channelName string
}

type conversation struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

type cwMessage struct {
	Content string `json:"content"`
	Type    string `json:"message_type"`
	Source  string `json:"source_id,omitempty"`
}

func (c chatwoot) createConversation(ctx context.Context, chatID string) (int64, error) {
	var contact struct {
		Payload struct {
			Contact struct {
				ID int64 `json:"id"`
			} `json:"contact"`
		} `json:"payload"`
	}
	err := c.request(ctx, http.MethodPost, "/contacts", map[string]any{
		"inbox_id": c.inboxID, "source_id": chatID, "name": c.channelName + " " + chatID,
	}, &contact)
	if err != nil {
		return 0, err
	}
	if contact.Payload.Contact.ID <= 0 {
		return 0, fmt.Errorf("missing contact ID in Chatwoot response")
	}
	var result conversation
	err = c.request(ctx, http.MethodPost, "/conversations", map[string]any{
		"inbox_id": c.inboxID, "contact_id": contact.Payload.Contact.ID, "source_id": chatID, "status": "pending",
	}, &result)
	if err == nil && result.ID <= 0 {
		err = fmt.Errorf("missing conversation ID in Chatwoot response")
	}
	return result.ID, err
}

func (c chatwoot) status(ctx context.Context, id int64) (string, error) {
	var result conversation
	err := c.request(ctx, http.MethodGet, fmt.Sprintf("/conversations/%d", id), nil, &result)
	return result.Status, err
}

func (c chatwoot) message(ctx context.Context, id int64, message cwMessage) error {
	return c.request(ctx, http.MethodPost, fmt.Sprintf("/conversations/%d/messages", id), message, nil)
}

func (c chatwoot) open(ctx context.Context, id int64) error {
	return c.request(ctx, http.MethodPost, fmt.Sprintf("/conversations/%d/toggle_status", id),
		map[string]string{"status": "open"}, nil)
}

type waha struct {
	endpoint
	enabled bool
}

func (w waha) send(ctx context.Context, chatID, text string) error {
	if !w.enabled {
		return nil
	}
	return w.request(ctx, http.MethodPost, "/api/sendText", map[string]string{
		"session": wahaSession, "chatId": chatID, "text": text,
	}, nil)
}
