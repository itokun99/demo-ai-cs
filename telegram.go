package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

type telegram struct{ endpoint }

type telegramResponse[T any] struct {
	OK        bool `json:"ok"`
	ErrorCode int  `json:"error_code"`
	Result    T    `json:"result"`
}

type telegramUpdate struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		From *struct {
			Bot bool `json:"is_bot"`
		} `json:"from"`
	} `json:"message"`
}

func (t telegram) send(ctx context.Context, chatID, text string) error {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("invalid Telegram chat ID")
	}
	output, err := telegramCall[struct {
		ID int64 `json:"message_id"`
	}](ctx, t, "/sendMessage", map[string]any{"chat_id": id, "text": text})
	if err == nil && output.ID <= 0 {
		err = fmt.Errorf("missing Telegram message ID")
	}
	return err
}

func telegramCall[T any](ctx context.Context, t telegram, method string, input any) (T, error) {
	var response telegramResponse[T]
	if err := t.request(ctx, http.MethodPost, method, input, &response); err != nil {
		return response.Result, err
	}
	if !response.OK {
		return response.Result, fmt.Errorf("request %s to Telegram failed (code %d)", method, response.ErrorCode)
	}
	return response.Result, nil
}

type updateEnqueuer interface {
	enqueue(context.Context, job) error
}

func (t telegram) batch(ctx context.Context, queue updateEnqueuer, offset int64) (int64, error) {
	updates, err := telegramCall[[]telegramUpdate](ctx, t, "/getUpdates", struct {
		Offset  int64    `json:"offset"`
		Timeout int      `json:"timeout"`
		Allowed []string `json:"allowed_updates"`
	}{offset, 25, []string{"message"}})
	if err != nil {
		return offset, err
	}
	if len(updates) == 0 {
		// The previous offset was acknowledged; Telegram can reset update IDs after prolonged inactivity.
		return 0, nil
	}
	for _, update := range updates {
		if update.ID < offset || update.ID <= 0 {
			continue
		}
		m := update.Message
		if m != nil && m.From != nil && !m.From.Bot && m.Chat.Type == "private" && m.Chat.ID > 0 {
			if text := textContent(m.Text); text != "" {
				if text == "/start" {
					text = "Halo"
				}
				if err := queue.enqueue(ctx, job{direction: incoming, externalID: strconv.FormatInt(update.ID, 10),
					chatID: strconv.FormatInt(m.Chat.ID, 10), content: text}); err != nil {
					return offset, fmt.Errorf("enqueue Telegram update: %w", err)
				}
			}
		}
		// Only advance after a relevant update is durably queued.
		offset = update.ID + 1
	}
	return offset, nil
}

func (t telegram) poll(ctx context.Context, queue updateEnqueuer) error {
	var offset int64
	for ctx.Err() == nil {
		var err error
		offset, err = t.batch(ctx, queue, offset)
		if err == nil || ctx.Err() != nil {
			continue
		}
		slog.Warn("telegram.poll_failed", "error", err)
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
	return nil
}
