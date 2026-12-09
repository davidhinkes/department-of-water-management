package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/davidhinkes/department-of-water-management/server/game"
)

// The admin endpoint is for investigating bugs in real games: it returns the full event logs
// of games played recently. It exists only when ADMIN_TOKEN is set, and needs that token as a
// bearer token. Read-only.

// recentLister is implemented by stores that can find games played recently.
type recentLister interface {
	Recent(ctx context.Context, since time.Time) (map[string][]game.Event, error)
}

func (m *memStore) Recent(_ context.Context, _ time.Time) (map[string][]game.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string][]game.Event{}
	for id, evs := range m.logs {
		out[id] = append([]game.Event(nil), evs...)
	}
	return out, nil
}

func (p *pgStore) Recent(ctx context.Context, since time.Time) (map[string][]game.Event, error) {
	rows, err := p.db.Query(ctx, `SELECT game_id FROM events GROUP BY game_id HAVING MAX(created_at) >= $1`, since)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	out := map[string][]game.Event{}
	for _, id := range ids {
		evs, err := p.Load(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = evs
	}
	return out, nil
}

func (s *server) adminRecent(w http.ResponseWriter, r *http.Request) {
	want := "Bearer " + s.adminToken
	if s.adminToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours <= 0 {
		hours = 72
	}
	rl, ok := s.store.(recentLister)
	if !ok {
		writeJSON(w, 500, map[string]string{"error": "store can't list games"})
		return
	}
	games, err := rl.Recent(r.Context(), time.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, games)
}

// adminCall sends one prompt straight to the model, for evaluating prompts against the real
// thing (old prompt vs new) without a key on the machine doing the evaluating.
func (s *server) adminCall(w http.ResponseWriter, r *http.Request) {
	want := "Bearer " + s.adminToken
	if s.adminToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	var req game.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	out, err := s.ai.Call(r.Context(), req)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}
