package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type telegramTestQueue struct {
	jobs   []job
	failID string
}

func (q *telegramTestQueue) enqueue(_ context.Context, j job) error {
	if j.externalID == q.failID {
		return errors.New("queue unavailable")
	}
	q.jobs = append(q.jobs, j)
	return nil
}

func TestTelegramBatchOnlyQueuesDirectUserMessages(t *testing.T) {
	want := []job{
		{direction: incoming, externalID: "42", chatID: "123", content: "Halo"},
		{direction: incoming, externalID: "45", chatID: "456", content: "Cek harga"},
	}
	queue := new(telegramTestQueue)
	bot := telegramFixture(t)
	offset, err := bot.batch(t.Context(), queue, 42)
	if err != nil || offset != 46 {
		t.Fatalf("offset = %d; error = %v", offset, err)
	}
	if !reflect.DeepEqual(queue.jobs, want) {
		t.Fatalf("queued %+v; want %+v", queue.jobs, want)
	}
}

func TestTelegramBatchDoesNotAcknowledgeFailedEnqueue(t *testing.T) {
	queue := &telegramTestQueue{failID: "45"}
	bot := telegramFixture(t)
	offset, err := bot.batch(t.Context(), queue, 42)
	if err == nil || offset != 45 {
		t.Fatalf("offset = %d; error = %v; want retry at 45", offset, err)
	}
}

func telegramFixture(t *testing.T) telegram {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var params struct {
			Offset  int64    `json:"offset"`
			Allowed []string `json:"allowed_updates"`
		}
		if err := json.NewDecoder(r.Body).Decode(&params); err != nil || r.Method != "POST" ||
			r.URL.Path != "/bot1:test/getUpdates" || params.Offset != 42 || !reflect.DeepEqual(params.Allowed, []string{"message"}) {
			http.Error(w, "invalid poll", http.StatusBadRequest)
			return
		}
		if _, err := w.Write([]byte(`{"ok":true,"result":[
			{"update_id":42,"message":{"chat":{"id":123,"type":"private"},"from":{"is_bot":false},"text":"/start"}},
			{"update_id":43,"message":{"chat":{"id":123,"type":"private"},"from":{"is_bot":true},"text":"echo"}},
			{"update_id":44,"message":{"chat":{"id":-123,"type":"group"},"from":{"is_bot":false},"text":"group"}},
			{"update_id":45,"message":{"chat":{"id":456,"type":"private"},"from":{"is_bot":false},"text":"Cek harga"}}
		]}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	api, err := newEndpoint(server.Client(), server.URL+"/bot1:test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return telegram{api}
}
