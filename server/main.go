// Command dwm serves Department of Water Management: the game engine, its API and the web client.
//
// The server owns every game. The browser only ever receives a game's View, built from what
// the player character knows; hidden traits, true whereabouts and the Security Police's file
// never leave the server.
//
// Environment:
//
//	ANTHROPIC_API_KEY   required for AI play (without it, offline replies)
//	DATABASE_URL        Postgres; without it, games live in memory and vanish on restart
//	PORT                default 8080
//	STATIC_DIR          built client, default ./dist
//	ADMIN_TOKEN         optional; enables GET /api/admin/recent (bearer token) for investigating games
//	ACCESS_CODE         optional; when set, every /api call must send it (X-Access-Code)
//	MODEL_QUICK         default claude-haiku-5-5
//	MODEL_DEFAULT       default claude-sonnet-5-5
//	DAILY_REQUEST_LIMIT default 3000 Claude calls per day across all players
//	PER_IP_PER_MINUTE   default 40 requests a minute per address
//	ANTHROPIC_BASE_URL  default https://api.anthropic.com
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/davidhinkes/department-of-water-management/server/game"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type server struct {
	content    *game.Content
	store      Store
	ai         game.AI
	aiKind     string
	staticDir  string
	accessCode string
	adminToken string
	dailyLimit int
	perMinute  int

	mu    sync.Mutex
	day   string
	count int
	perIP map[string][]time.Time
	locks map[string]*gameLock
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/games", s.auth(s.newGame))
	mux.HandleFunc("GET /api/games/{id}", s.auth(s.getGame))
	mux.HandleFunc("POST /api/games/{id}/act", s.auth(s.act))
	mux.HandleFunc("GET /api/admin/recent", s.adminRecent)
	mux.HandleFunc("POST /api/admin/call", s.adminCall)
	mux.Handle("/", staticHandler(s.staticDir))
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "ai": s.aiKind, "store": s.store.Kind(), "auth": s.accessCode != ""})
}

func (s *server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.accessCode != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Access-Code")), []byte(s.accessCode)) != 1 {
			writeJSON(w, 401, map[string]string{"error": "access code required"})
			return
		}
		if err := s.allowIP(clientIP(r)); err != nil {
			writeJSON(w, 429, map[string]string{"error": err.Error()})
			return
		}
		next(w, r)
	}
}

// allowIP caps requests per address (PER_IP_PER_MINUTE, default 40).
func (s *server) allowIP(ip string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollDay()
	now := time.Now()
	var keep []time.Time
	for _, t := range s.perIP[ip] {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= s.perMinute {
		s.perIP[ip] = keep
		return errors.New("slow down: too many requests this minute")
	}
	s.perIP[ip] = append(keep, now)
	return nil
}

// allowAI caps Claude calls per day across all players, so an open server can't run up the bill.
func (s *server) allowAI() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollDay()
	if s.count >= s.dailyLimit {
		return errors.New("the game has reached today's limit; try again tomorrow")
	}
	s.count++
	return nil
}

func (s *server) rollDay() {
	if d := time.Now().UTC().Format("2006-01-02"); d != s.day {
		s.day, s.count, s.perIP = d, 0, map[string][]time.Time{}
	}
}

// clientIP is the last X-Forwarded-For entry: the one our hosting proxy appended. Earlier
// entries come from the client and can be faked (Mens Rea L22).
func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		parts := strings.Split(f, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}

// gameLock serializes actions on one game. Locks are dropped once nobody holds or waits
// for them, so the map doesn't grow with every game ever played.
type gameLock struct {
	sync.Mutex
	users int
}

func (s *server) lock(id string) func() {
	s.mu.Lock()
	l, ok := s.locks[id]
	if !ok {
		l = &gameLock{}
		s.locks[id] = l
	}
	l.users++
	s.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		s.mu.Lock()
		if l.users--; l.users == 0 {
			delete(s.locks, id)
		}
		s.mu.Unlock()
	}
}

var idRe = regexp.MustCompile(`^[a-z2-7]{26}$`)

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func (s *server) newGame(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
	id := newID()
	tx, _ := game.NewTx(s.content, nil, s.ai)
	var seed [8]byte
	rand.Read(seed[:])
	tx.Start(int64(binary.LittleEndian.Uint64(seed[:])>>1), req.Name)
	if err := s.store.Append(r.Context(), id, tx.Out); err != nil {
		writeJSON(w, 500, map[string]string{"error": "couldn't save the new game"})
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "view": game.BuildView(s.content, tx.S, nil)})
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		writeJSON(w, 404, map[string]string{"error": "no such game"})
		return
	}
	evs, err := s.store.Load(r.Context(), id)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "no such game"})
		return
	}
	st, err := game.Replay(s.content, evs)
	if err != nil {
		log.Printf("replay %s: %v", id, err)
		writeJSON(w, 500, map[string]string{"error": "this game's log is damaged"})
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "view": game.BuildView(s.content, st, nil)})
}

type action struct {
	Action string `json:"action"`
	Place  string `json:"place,omitempty"`
	Plan   string `json:"plan,omitempty"`
	Char   string `json:"char,omitempty"`
	Text   string `json:"text,omitempty"`
}

func (s *server) act(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		writeJSON(w, 404, map[string]string{"error": "no such game"})
		return
	}
	var a action
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&a); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	unlock := s.lock(id)
	defer unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	evs, err := s.store.Load(ctx, id)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "no such game"})
		return
	}
	tx, err := game.NewTx(s.content, evs, s.ai)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "this game's log is damaged"})
		return
	}
	if a.Char != "" {
		a.Char = game.CharByHandle(s.content, tx.S, a.Char)
	}
	switch a.Action {
	case "goto":
		err = tx.GoTo(a.Place)
	case "goto_somewhere":
		err = tx.GoSomewhere(ctx, a.Text)
	case "attend":
		err = tx.Attend(a.Plan)
	case "leave":
		err = tx.Leave(ctx)
	case "wait":
		err = tx.Wait()
	case "talk":
		err = tx.Talk(ctx, a.Char, a.Text)
	case "assistant":
		err = tx.AskAssistant(ctx, a.Text)
	case "confirm":
		err = tx.Confirm(a.Plan)
	case "cancel":
		err = tx.Cancel(a.Plan)
	case "rsvp_yes":
		err = tx.RSVP(a.Plan, true)
	case "rsvp_no":
		err = tx.RSVP(a.Plan, false)
	case "note":
		err = tx.Note(a.Char, a.Text)
	case "answer":
		err = tx.Answer(ctx, a.Text)
	case "close_interrogation":
		err = tx.CloseInterrogation()
	default:
		err = game.ErrRule{Msg: "Unknown action."}
	}
	var re game.ErrRule
	if errors.As(err, &re) {
		writeJSON(w, 400, map[string]string{"error": re.Msg})
		return
	}
	if err != nil {
		log.Printf("act %s %s: %v", id, a.Action, err)
		writeJSON(w, 502, map[string]string{"error": "The line to Langley is down (an AI call failed). Nothing changed; try again."})
		return
	}
	if len(tx.Out) > 0 {
		if err := s.store.Append(ctx, id, tx.Out); err != nil {
			log.Printf("append %s: %v", id, err)
			writeJSON(w, 409, map[string]string{"error": "Couldn't save that. Reload and try again."})
			return
		}
	}
	writeJSON(w, 200, map[string]any{"id": id, "view": game.BuildView(s.content, tx.S, tx.Notices())})
}

func staticHandler(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.Clean(r.URL.Path))); err != nil {
			r.URL.Path = "/"
		}
		fs.ServeHTTP(w, r)
	})
}

func newServer(ctx context.Context) (*server, error) {
	limit := 3000
	fmt.Sscanf(env("DAILY_REQUEST_LIMIT", "3000"), "%d", &limit)
	perMinute := 40
	fmt.Sscanf(env("PER_IP_PER_MINUTE", "40"), "%d", &perMinute)
	s := &server{content: game.LoadContent(), staticDir: env("STATIC_DIR", "./dist"), accessCode: os.Getenv("ACCESS_CODE"), adminToken: os.Getenv("ADMIN_TOKEN"),
		dailyLimit: limit, perMinute: perMinute, perIP: map[string][]time.Time{}, locks: map[string]*gameLock{}}
	if url := os.Getenv("DATABASE_URL"); url != "" {
		pg, err := newPGStore(ctx, url)
		if err != nil {
			return nil, fmt.Errorf("postgres: %w", err)
		}
		s.store = pg
	} else {
		log.Print("DATABASE_URL not set: games live in memory and vanish on restart")
		s.store = newMemStore()
	}
	if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		s.ai = &claudeAI{key: key, baseURL: strings.TrimRight(env("ANTHROPIC_BASE_URL", "https://api.anthropic.com"), "/"),
			models: map[string]string{"quick": env("MODEL_QUICK", "claude-haiku-5-5"), "default": env("MODEL_DEFAULT", "claude-sonnet-5-5")},
			client: &http.Client{Timeout: 90 * time.Second}, limit: s.allowAI}
		s.aiKind = "claude"
	} else {
		log.Print("ANTHROPIC_API_KEY not set: offline replies")
		s.ai = game.MockAI{}
		s.aiKind = "offline"
	}
	return s, nil
}

func main() {
	s, err := newServer(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	port := env("PORT", "8080")
	log.Printf("dwm on :%s (ai %s, store %s, static %s)", port, s.aiKind, s.store.Kind(), s.staticDir)
	log.Fatal(http.ListenAndServe(":"+port, s.routes()))
}
