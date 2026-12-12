package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strings"
)

type widgetContacts struct {
	WhatsApp string `json:"whatsapp,omitempty"`
	Telegram string `json:"telegram,omitempty"`
}

var (
	operatorNumber   = regexp.MustCompile(`^[1-9][0-9]{6,14}$`)
	operatorUsername = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`)
)

func newWidgetContacts(number, username string) (widgetContacts, error) {
	var c widgetContacts
	number = strings.TrimPrefix(strings.TrimSpace(number), "+")
	if number != "" {
		if !operatorNumber.MatchString(number) {
			return c, fmt.Errorf("CS_WHATSAPP_NUMBER must use international digits without spaces")
		}
		c.WhatsApp = "https://wa.me/" + number
	}
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username != "" {
		if !operatorUsername.MatchString(username) {
			return c, fmt.Errorf("CS_TELEGRAM_USERNAME must be a public Telegram username")
		}
		c.Telegram = "https://t.me/" + username
	}
	return c, nil
}

type widgetAPI struct {
	ai       classifier
	contacts widgetContacts
	slots    chan struct{}
}

type widgetReply struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

func (a widgetAPI) contactInfo(w http.ResponseWriter, _ *http.Request) {
	writeWidgetJSON(w, a.contacts)
}

func (a widgetAPI) chat(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return
	}
	var input struct {
		Message string `json:"message"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "invalid message", http.StatusBadRequest)
		return
	}
	question := textContent(input.Message)
	if question == "" {
		http.Error(w, "invalid message", http.StatusBadRequest)
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		http.Error(w, "demo is busy", http.StatusTooManyRequests)
		return
	}
	text, err := a.ai.answer(r.Context(), question)
	if err != nil {
		slog.Warn("widget.ai_unavailable", "error", err)
		writeWidgetJSON(w, widgetReply{"handoff", "Asisten AI sedang tidak tersedia. Kamu bisa melanjutkan dengan tim CS."})
		return
	}
	if text == "" {
		writeWidgetJSON(w, widgetReply{"handoff", "Saya belum punya jawaban untuk pertanyaan ini. Kamu bisa melanjutkan dengan tim CS."})
		return
	}
	writeWidgetJSON(w, widgetReply{"answer", text})
}

func writeWidgetJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Debug("widget.response_interrupted", "error", err)
	}
}
