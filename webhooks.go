package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"hash"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const wahaSession = "default"

var directChat = regexp.MustCompile(`^[0-9]{1,24}@(c\.us|lid)$`)

type hooks struct {
	store      store
	wahaSecret string
	cwSecret   string
	accountID  int64
}

type wahaEvent struct {
	Event   string `json:"event"`
	Session string `json:"session"`
	Message struct {
		ID       string `json:"id"`
		From     string `json:"from"`
		FromMe   bool   `json:"fromMe"`
		HasMedia bool   `json:"hasMedia"`
		Body     string `json:"body"`
	} `json:"payload"`
}

type cwEvent struct {
	Event        string             `json:"event"`
	MessageID    int64              `json:"id"`
	MessageType  string             `json:"message_type"`
	ContentType  string             `json:"content_type"`
	Private      bool               `json:"private"`
	Content      string             `json:"content"`
	Inbox        struct{ ID int64 } `json:"inbox"`
	Account      struct{ ID int64 } `json:"account"`
	Conversation struct{ ID int64 } `json:"conversation"`
}

func validHMAC(algo func() hash.Hash, secret, encoded string, parts ...[]byte) bool {
	if secret == "" {
		return false
	}
	expected, err := hex.DecodeString(encoded)
	if err != nil {
		return false
	}
	mac := hmac.New(algo, []byte(secret))
	for _, part := range parts {
		mac.Write(part)
	}
	return hmac.Equal(expected, mac.Sum(nil))
}

func validChatwoot(headers http.Header, body []byte, secret string, now time.Time) bool {
	ts := headers.Get("X-Chatwoot-Timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sec < now.Unix()-300 || sec > now.Unix()+300 {
		return false
	}
	sig, ok := strings.CutPrefix(headers.Get("X-Chatwoot-Signature"), "sha256=")
	return ok && validHMAC(sha256.New, secret, sig, []byte(ts+"."), body)
}

func textContent(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 4000 {
		return ""
	}
	return text
}

func webhookBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "unreadable or oversized webhook body", http.StatusBadRequest)
		return nil, false
	}
	return body, true
}

func (h hooks) inbound(w http.ResponseWriter, r *http.Request) {
	body, ok := webhookBody(w, r)
	if !ok {
		return
	}
	if r.Header.Get("X-Webhook-Hmac-Algorithm") != "sha512" ||
		!validHMAC(sha512.New, h.wahaSecret, r.Header.Get("X-Webhook-Hmac"), body) {
		http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
		return
	}
	var event wahaEvent
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	m := event.Message
	text := textContent(m.Body)
	if event.Event != "message" || event.Session != wahaSession || m.FromMe || m.HasMedia ||
		m.ID == "" || len(m.ID) > 256 || text == "" || !directChat.MatchString(m.From) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.accept(w, r, job{direction: incoming, externalID: m.ID, chatID: m.From, content: text})
}

func (h hooks) outbound(w http.ResponseWriter, r *http.Request) {
	body, ok := webhookBody(w, r)
	if !ok {
		return
	}
	if !validChatwoot(r.Header, body, h.cwSecret, time.Now()) {
		http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
		return
	}
	var event cwEvent
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	text := textContent(event.Content)
	if event.Event != "message_created" || event.Account.ID != h.accountID || event.Inbox.ID != h.store.inboxID ||
		event.MessageType != "outgoing" || event.Private || event.ContentType != "text" || text == "" ||
		event.MessageID <= 0 || event.Conversation.ID <= 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.accept(w, r, job{direction: outgoing, externalID: strconv.FormatInt(event.MessageID, 10),
		conversationID: event.Conversation.ID, content: text})
}

func (h hooks) accept(w http.ResponseWriter, r *http.Request, j job) {
	if err := h.store.enqueue(r.Context(), j); err != nil {
		slog.Error("webhook.enqueue_failed", "direction", j.direction, "error", err)
		http.Error(w, "queue unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
