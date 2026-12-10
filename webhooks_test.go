package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWahaRejectsUnsignedEvents(t *testing.T) {
	handler := hooks{wahaSecret: "configured-secret"}
	req := httptest.NewRequest(http.MethodPost, "/webhooks/waha", strings.NewReader(
		`{"event":"message","session":"default","payload":{"id":"m1","from":"123@lid","body":"Hi"}}`))
	rec := httptest.NewRecorder()
	handler.inbound(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestChatwootSignatureBindsTimestampAndBody(t *testing.T) {
	const key = "chatwoot-secret"
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"id":42}`)
	stamp := fmt.Sprint(now.Unix())
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	headers := make(http.Header)
	headers.Set("X-Chatwoot-Timestamp", stamp)
	headers.Set("X-Chatwoot-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	if !validChatwoot(headers, body, key, now) {
		t.Fatal("valid signed callback was rejected")
	}
	if validChatwoot(headers, []byte(`{"id":43}`), key, now) {
		t.Fatal("a signature was accepted on a changed payload")
	}
	if validChatwoot(headers, body, key, now.Add(301*time.Second)) {
		t.Fatal("a stale signed callback was accepted")
	}
}
