package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE SCHEMA IF NOT EXISTS demo_cs;
CREATE TABLE IF NOT EXISTS demo_cs.conversations (
  inbox_id bigint NOT NULL,
  chat_id text NOT NULL,
  conversation_id bigint NOT NULL,
  PRIMARY KEY (inbox_id, chat_id),
  UNIQUE (inbox_id, conversation_id)
);
CREATE TABLE IF NOT EXISTS demo_cs.jobs (
  seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  inbox_id bigint NOT NULL,
  direction text NOT NULL CHECK (direction IN ('incoming', 'outgoing')),
  external_id text NOT NULL,
  chat_id text NOT NULL,
  conversation_id bigint NOT NULL,
  content text NOT NULL,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'processing', 'done', 'failed')),
  UNIQUE (inbox_id, direction, external_id)
);
CREATE INDEX IF NOT EXISTS demo_cs_jobs_pending ON demo_cs.jobs (inbox_id, seq) WHERE state = 'pending';
`

type direction string

const (
	incoming direction = "incoming"
	outgoing direction = "outgoing"
)

type job struct {
	seq            int64
	direction      direction
	externalID     string
	chatID         string
	conversationID int64
	content        string
}

type store struct {
	db      *pgxpool.Pool
	inboxID int64
}

func (s store) enqueue(ctx context.Context, j job) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO demo_cs.jobs (inbox_id, direction, external_id, chat_id, conversation_id, content)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (inbox_id, direction, external_id) DO NOTHING`,
		s.inboxID, j.direction, j.externalID, j.chatID, j.conversationID, j.content)
	return err
}

func (s store) claim(ctx context.Context, conn *pgxpool.Conn) (job, error) {
	var j job
	err := conn.QueryRow(ctx, `
		UPDATE demo_cs.jobs SET state = 'processing'
		WHERE seq = (SELECT seq FROM demo_cs.jobs WHERE state = 'pending' AND inbox_id = $1 ORDER BY seq LIMIT 1)
		RETURNING seq, direction, external_id, chat_id, conversation_id, content`, s.inboxID).
		Scan(&j.seq, &j.direction, &j.externalID, &j.chatID, &j.conversationID, &j.content)
	return j, err
}

func (s store) finish(ctx context.Context, seq int64, completed bool) error {
	state := "failed"
	if completed {
		state = "done"
	}
	_, err := s.db.Exec(ctx, `UPDATE demo_cs.jobs SET state = $1, content = '', chat_id = '' WHERE seq = $2`, state, seq)
	return err
}

func (s store) conversationFor(ctx context.Context, chatID string) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, `SELECT conversation_id FROM demo_cs.conversations
		WHERE inbox_id = $1 AND chat_id = $2`, s.inboxID, chatID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (s store) chatFor(ctx context.Context, conversationID int64) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, `SELECT chat_id FROM demo_cs.conversations
		WHERE inbox_id = $1 AND conversation_id = $2`, s.inboxID, conversationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (s store) link(ctx context.Context, j job) error {
	_, err := s.db.Exec(ctx, `INSERT INTO demo_cs.conversations (inbox_id, chat_id, conversation_id)
		VALUES ($1, $2, $3)`, s.inboxID, j.chatID, j.conversationID)
	return err
}

func (s store) lock(ctx context.Context, conn *pgxpool.Conn) error {
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('demo_cs/inbox/' || $1::text, 0))`,
		fmt.Sprint(s.inboxID)).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire inbox worker lock: %w", err)
	}
	if !acquired {
		return fmt.Errorf("another bridge is already running for inbox %d", s.inboxID)
	}
	// A crash can happen after an external side effect. Do not retry an uncertain delivery.
	_, err := conn.Exec(ctx, `UPDATE demo_cs.jobs SET state = 'failed', content = '', chat_id = ''
		WHERE inbox_id = $1 AND state = 'processing'`, s.inboxID)
	return err
}
