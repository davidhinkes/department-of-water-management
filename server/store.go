package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/davidhinkes/department-of-water-management/server/game"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store keeps each game's append-only event log. Nothing is ever updated or deleted.
type Store interface {
	Load(ctx context.Context, game string) ([]game.Event, error)
	// Append adds events after the last one; it fails with ErrConflict if someone else
	// appended first.
	Append(ctx context.Context, game string, events []game.Event) error
	Kind() string
}

var (
	ErrConflict = errors.New("game changed underneath us; reload")
	ErrNoGame   = errors.New("no such game")
)

// ---------- memory (tests, and local play without a database) ----------

type memStore struct {
	mu   sync.Mutex
	logs map[string][]game.Event
}

func newMemStore() *memStore { return &memStore{logs: map[string][]game.Event{}} }

func (m *memStore) Kind() string { return "memory" }

func (m *memStore) Load(_ context.Context, id string) ([]game.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.logs[id]
	if !ok {
		return nil, ErrNoGame
	}
	return append([]game.Event(nil), l...), nil
}

func (m *memStore) Append(_ context.Context, id string, evs []game.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.logs[id]
	for _, e := range evs {
		if e.Seq != len(l)+1 {
			return ErrConflict
		}
		l = append(l, e)
	}
	m.logs[id] = l
	return nil
}

// ---------- Postgres ----------

type pgStore struct{ db *pgxpool.Pool }

const schema = `
CREATE TABLE IF NOT EXISTS events (
	game_id    text        NOT NULL,
	seq        integer     NOT NULL,
	type       text        NOT NULL,
	day        integer     NOT NULL,
	slot       integer     NOT NULL,
	data       jsonb       NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (game_id, seq)
);`

func newPGStore(ctx context.Context, url string) (*pgStore, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		db.Close()
		return nil, err
	}
	return &pgStore{db: db}, nil
}

func (p *pgStore) Kind() string { return "postgres" }

func (p *pgStore) Load(ctx context.Context, id string) ([]game.Event, error) {
	rows, err := p.db.Query(ctx, `SELECT seq, type, day, slot, data FROM events WHERE game_id = $1 ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []game.Event
	for rows.Next() {
		var e game.Event
		var data []byte
		if err := rows.Scan(&e.Seq, &e.Type, &e.Day, &e.Slot, &data); err != nil {
			return nil, err
		}
		e.Data = json.RawMessage(data)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNoGame
	}
	return out, nil
}

func (p *pgStore) Append(ctx context.Context, id string, evs []game.Event) error {
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var last int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events WHERE game_id = $1`, id).Scan(&last); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, e := range evs {
		if e.Seq != last+1 {
			return ErrConflict
		}
		last = e.Seq
		batch.Queue(`INSERT INTO events (game_id, seq, type, day, slot, data) VALUES ($1, $2, $3, $4, $5, $6)`, id, e.Seq, e.Type, e.Day, e.Slot, []byte(e.Data))
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		// A duplicate (game_id, seq) means another writer won the race.
		return errors.Join(ErrConflict, err)
	}
	return tx.Commit(ctx)
}
