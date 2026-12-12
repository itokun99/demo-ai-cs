package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWidgetEscalatesUnknownAndProviderFailure(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
	}{
		{"unknown", http.StatusOK},
		{"provider unavailable", http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				if _, err := w.Write([]byte(`{"choices":[{"message":{"content":"unknown"}}]}`)); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(provider.Close)
			ai, err := newEndpoint(provider.Client(), provider.URL, "Authorization", "Bearer test")
			if err != nil {
				t.Fatal(err)
			}
			a := widgetAPI{ai: classifier{endpoint: ai, model: "test"}, slots: make(chan struct{}, 1)}
			r := httptest.NewRequest(http.MethodPost, "/api/widget/chat", strings.NewReader(`{"message":"Dapatkah saya berbicara dengan operator?"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			a.chat(w, r)
			var reply widgetReply
			if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != http.StatusOK || reply.Kind != "handoff" || reply.Text == "" {
				t.Fatalf("status %d; body %q; error %v", w.Code, w.Body, err)
			}
		})
	}
}

func TestWidgetRejectsUnconfiguredOrInvalidContactDestinations(t *testing.T) {
	c, err := newWidgetContacts("", "")
	if err != nil || c != (widgetContacts{}) {
		t.Fatalf("unconfigured contact must not expose links; got %+v, %v", c, err)
	}
	if _, err := newWidgetContacts("+628123456789", "https://example.test"); err == nil {
		t.Fatal("invalid Telegram username should be refused, not interpreted as a link")
	}
	if _, err := newWidgetContacts("08123456789", "@staff_test"); err == nil {
		t.Fatal("a domestic phone number cannot create a WhatsApp link")
	}
}
