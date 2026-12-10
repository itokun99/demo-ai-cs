package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSampleKnowledgeCanBeLoaded(t *testing.T) {
	f, err := os.Open("data/knowledge.csv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := readKnowledge(f); err != nil {
		t.Fatal(err)
	}
}

func TestKnowledgeRejectsDuplicateIDs(t *testing.T) {
	input := strings.NewReader("id,question,answer\nstock,Is it available?,Yes\nstock,Is it sold out?,No\n")
	if _, err := readKnowledge(input); err == nil {
		t.Fatal("duplicate IDs would silently replace an answer")
	}
}

func TestClassifierReturnsOnlyCSVAnswer(t *testing.T) {
	kb, err := readKnowledge(strings.NewReader("id,question,answer\nprice,How much?,Rp123.000\n"))
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Messages []aiMessage `json:"messages"`
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "provider rejected request", http.StatusBadRequest)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Messages) != 2 {
			http.Error(w, "invalid chat request", http.StatusBadRequest)
			return
		}
		response := `{"choices":[{"message":{"content":"Your custom price is Rp999."}}]}`
		if input.Messages[1].Content == "How much?" {
			response = `{"choices":[{"message":{"content":"price"}}]}`
		}
		if _, err := fmt.Fprint(w, response); err != nil {
			t.Error(err)
		}
	}))
	defer provider.Close()
	api, err := newEndpoint(provider.Client(), provider.URL+"/v1", "Authorization", "Bearer test-key")
	if err != nil {
		t.Fatal(err)
	}
	a := classifier{api, "qa-model", kb}
	for _, tt := range []struct{ input, want string }{
		{"How much?", "Rp123.000"},
		{"Invent a custom price", ""},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got, err := a.answer(context.Background(), tt.input)
			if err != nil || got != tt.want {
				t.Fatalf("answer = %q, err = %v; want %q", got, err, tt.want)
			}
		})
	}
}
