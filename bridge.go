package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type bridge struct {
	store    store
	chatwoot chatwoot
	channel  textSender
	ai       classifier
}

type textSender interface {
	send(ctx context.Context, chatID, text string) error
}

func (b bridge) work(ctx context.Context, conn *pgxpool.Conn) error {
	delay := time.NewTicker(400 * time.Millisecond)
	defer delay.Stop()
	for {
		j, err := b.store.claim(ctx, conn)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			select {
			case <-ctx.Done():
				return nil
			case <-delay.C:
			}
			continue
		case err != nil:
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("claim queue job: %w", err)
		}

		jobCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		err = b.process(jobCtx, j)
		cancel()
		if err != nil {
			slog.Error("job.failed", "job", j.seq, "direction", j.direction, "error", err)
		}
		writeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		writeErr := b.store.finish(writeCtx, j.seq, err == nil)
		stop()
		if writeErr != nil {
			return fmt.Errorf("finish queue job %d: %w", j.seq, writeErr)
		}
	}
}

func (b bridge) process(ctx context.Context, j job) error {
	switch j.direction {
	case incoming:
		return b.reply(ctx, j)
	case outgoing:
		id, err := b.store.chatFor(ctx, j.conversationID)
		if err != nil || id == "" {
			return err
		}
		return b.channel.send(ctx, id, j.content)
	default:
		return fmt.Errorf("invalid job direction %q", j.direction)
	}
}

func (b bridge) reply(ctx context.Context, j job) error {
	id, err := b.store.conversationFor(ctx, j.chatID)
	if err != nil {
		return err
	}
	if id == 0 {
		id, err = b.chatwoot.createConversation(ctx, j.chatID)
		if err != nil {
			return err
		}
		j.conversationID = id
		if err := b.store.link(ctx, j); err != nil {
			return err
		}
	}
	if err := b.chatwoot.message(ctx, id, cwMessage{j.content, "incoming", j.externalID}); err != nil {
		return err
	}
	if status, err := b.chatwoot.status(ctx, id); err != nil || status != "pending" {
		return err
	}
	text, err := b.ai.answer(ctx, j.content)
	if err != nil {
		slog.Warn("ai.handoff", "job", j.seq, "error", err)
	}
	// A human may open the conversation while the provider is classifying it.
	if status, err := b.chatwoot.status(ctx, id); err != nil || status != "pending" {
		return err
	}
	if text == "" {
		if err := b.chatwoot.open(ctx, id); err != nil {
			return err
		}
		text = handoffText
	}
	return b.chatwoot.message(ctx, id, cwMessage{text, "outgoing", ""})
}
