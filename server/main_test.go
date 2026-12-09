package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/davidhinkes/department-of-water-management/server/game"
)

func testServer(t *testing.T, st Store) *httptest.Server {
	s := &server{content: game.LoadContent(), store: st, ai: game.MockAI{}, aiKind: "offline", staticDir: t.TempDir(),
		dailyLimit: 100, perMinute: 40, perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, url string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	r, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var out map[string]any
	json.NewDecoder(r.Body).Decode(&out)
	return r.StatusCode, out
}

func playThrough(t *testing.T, st Store) {
	ts := testServer(t, st)
	code, g := post(t, ts.URL+"/api/games", map[string]string{"name": "Smith"})
	if code != 200 {
		t.Fatalf("new game: %d %v", code, g)
	}
	id := g["id"].(string)
	if code, out := post(t, ts.URL+"/api/games/"+id+"/act", map[string]string{"action": "goto", "place": "ekberg"}); code != 200 {
		t.Fatalf("goto: %d %v", code, out)
	}
	if code, out := post(t, ts.URL+"/api/games/"+id+"/act", map[string]string{"action": "goto", "place": "office"}); code != 400 || !strings.Contains(out["error"].(string), "Leave") {
		t.Fatalf("a refused move should explain itself: %d %v", code, out)
	}
	if code, _ := post(t, ts.URL+"/api/games/"+id+"/act", map[string]string{"action": "leave"}); code != 200 {
		t.Fatal("leave")
	}
	r, _ := http.Get(ts.URL + "/api/games/" + id)
	var v struct{ View game.View }
	json.NewDecoder(r.Body).Decode(&v)
	if v.View.Name != "Smith" || v.View.Slot != 1 {
		t.Fatalf("reloaded game is wrong: %+v", v.View)
	}
}

func TestPlayThroughMemory(t *testing.T) { playThrough(t, newMemStore()) }

// Runs against a real Postgres when PG_TEST_URL is set.
func TestPlayThroughPostgres(t *testing.T) {
	url := os.Getenv("PG_TEST_URL")
	if url == "" {
		t.Skip("PG_TEST_URL not set")
	}
	pg, err := newPGStore(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	playThrough(t, pg)
}

func TestAppendRejectsAStaleWriter(t *testing.T) {
	m := newMemStore()
	ev := game.Event{Seq: 1, Type: "GameStarted", Data: json.RawMessage(`{}`)}
	if err := m.Append(context.Background(), "g", []game.Event{ev}); err != nil {
		t.Fatal(err)
	}
	if err := m.Append(context.Background(), "g", []game.Event{ev}); err != ErrConflict {
		t.Fatalf("second writer with the same seq got %v", err)
	}
}

func TestClientIPUsesProxyEntry(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")
	if got := clientIP(r); got != "1.2.3.4" {
		t.Fatalf("got %s", got)
	}
}

func TestAccessCodeIsEnforced(t *testing.T) {
	s := &server{content: game.LoadContent(), store: newMemStore(), ai: game.MockAI{}, staticDir: t.TempDir(), accessCode: "sauna",
		dailyLimit: 100, perMinute: 40, perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	if code, _ := post(t, ts.URL+"/api/games", map[string]string{}); code != 401 {
		t.Fatalf("no code: got %d", code)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/games", strings.NewReader("{}"))
	req.Header.Set("X-Access-Code", "sauna")
	r, _ := http.DefaultClient.Do(req)
	if r.StatusCode != 200 {
		t.Fatalf("right code: got %d", r.StatusCode)
	}
}

func TestBadRequestsAreRefusedCleanly(t *testing.T) {
	ts := testServer(t, newMemStore())
	if code, _ := post(t, ts.URL+"/api/games/notagame/act", map[string]string{"action": "wait"}); code != 404 {
		t.Fatalf("bad id: %d", code)
	}
	_, g := post(t, ts.URL+"/api/games", map[string]string{})
	id := g["id"].(string)
	if code, out := post(t, ts.URL+"/api/games/"+id+"/act", map[string]string{"action": "fly"}); code != 400 || out["error"] == "" {
		t.Fatalf("unknown action: %d %v", code, out)
	}
	if code, _ := post(t, ts.URL+"/api/games/"+id+"/act", map[string]string{"action": "talk", "char": "halme", "text": "hi"}); code != 400 {
		t.Fatalf("an internal id is not a handle: %d", code)
	}
}

func TestRateLimitPerAddress(t *testing.T) {
	s := &server{content: game.LoadContent(), store: newMemStore(), ai: game.MockAI{}, staticDir: t.TempDir(),
		dailyLimit: 100, perMinute: 3, perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	codes := []int{}
	for i := 0; i < 5; i++ {
		c, _ := post(t, ts.URL+"/api/games", map[string]string{})
		codes = append(codes, c)
	}
	if codes[2] != 200 || codes[3] != 429 {
		t.Fatalf("want 3 allowed then 429, got %v", codes)
	}
}

func TestGameLocksAreReleased(t *testing.T) {
	s := &server{locks: map[string]*gameLock{}}
	for i := 0; i < 100; i++ {
		s.lock(newID())()
	}
	if len(s.locks) != 0 {
		t.Fatalf("%d locks left behind", len(s.locks))
	}
}

func TestAdminNeedsToken(t *testing.T) {
	s := &server{content: game.LoadContent(), store: newMemStore(), perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	h := s.routes()
	for _, tc := range []struct {
		token, header string
		want          int
	}{
		{"", "", 404}, {"", "Bearer ", 404}, {"sekrit", "", 404}, {"sekrit", "Bearer nope", 404}, {"sekrit", "Bearer sekrit", 200},
	} {
		s.adminToken = tc.token
		req := httptest.NewRequest("GET", "/api/admin/recent", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("token %q header %q: got %d, want %d", tc.token, tc.header, rec.Code, tc.want)
		}
	}
}

func TestAdminCallNeedsToken(t *testing.T) {
	s := &server{content: game.LoadContent(), store: newMemStore(), ai: game.MockAI{}, perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	h := s.routes()
	body := `{"Role":"npc","Prompt":"Attaché: hi"}`
	for _, tc := range []struct {
		token, header string
		want          int
	}{{"", "", 404}, {"sekrit", "Bearer nope", 404}, {"sekrit", "Bearer sekrit", 200}} {
		s.adminToken = tc.token
		req := httptest.NewRequest("POST", "/api/admin/call", strings.NewReader(body))
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("token %q header %q: got %d, want %d", tc.token, tc.header, rec.Code, tc.want)
		}
	}
}
