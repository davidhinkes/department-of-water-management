package game

import (
	"encoding/json"
	"fmt"
)

// Event is one entry in a game's append-only log. Data holds the typed payload.
type Event struct {
	Seq  int             `json:"seq"`
	Type string          `json:"type"`
	Day  int             `json:"day"`
	Slot int             `json:"slot"`
	Data json.RawMessage `json:"data"`
}

type Line struct {
	Speaker string `json:"speaker"` // "you", "them", "peg", or a name in interrogations
	Text    string `json:"text"`
	Day     int    `json:"day"`
	Slot    int    `json:"slot"`
}

type Claim struct {
	Topic string `json:"topic"`
	Text  string `json:"text"`
	True  bool   `json:"true"`
}

type CharState struct {
	Trust        int      `json:"trust"`
	Met          bool     `json:"met"`
	KnownName    bool     `json:"known_name"`
	Recruited    bool     `json:"recruited"`
	Reported     bool     `json:"reported"`
	Rumor        int      `json:"rumor"` // how much they've heard about the attaché's real work, 0..3
	Lines        []Line   `json:"lines"`
	Summary      string   `json:"summary"`
	SummaryUpto  int      `json:"summary_upto"`
	Claims       []Claim  `json:"claims"`
	Notes        []string `json:"notes"`
	IntroducedBy string   `json:"introduced_by,omitempty"`
	Learned      []string `json:"learned"`
	LearnedAt    []int    `json:"learned_at"` // when each fact in Learned came out (day*4+slot)
	NameAt       int      `json:"name_at"`    // when you learned their name, -1 if not (or known from a file)
	// From operations: compromising material on them, their habits known from a tail, and
	// whether they're dead (then they're gone from the game for good).
	Leverage bool `json:"leverage,omitempty"`
	Tailed   bool `json:"tailed,omitempty"`
	Dead     bool `json:"dead,omitempty"`
	DiedDay  int  `json:"died_day,omitempty"`
}

type Plan struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"` // event | meeting | invitation (someone else's event)
	Title      string   `json:"title"`
	Day        int      `json:"day"`
	Slot       int      `json:"slot"`
	Venue      string   `json:"venue"`
	Invitees   []string `json:"invitees"`
	Size       string   `json:"size"` // small | medium | large
	Discreet   bool     `json:"discreet"`
	Illicit    bool     `json:"illicit"`
	Tags       []string `json:"tags"`
	Cost       int      `json:"cost"`
	Host       string   `json:"host,omitempty"`
	Assessment string   `json:"assessment,omitempty"`
	Status     string   `json:"status"`            // proposed | confirmed | invited | accepted | cancelled | withdrawn | lapsed | done | missed | declined
	Talked     []string `json:"talked,omitempty"`  // after it happened: who you spoke to
	Learned    []string `json:"learned,omitempty"` // and what you learned ("char:fact")
	Attendees  []string `json:"attendees,omitempty"`
	// Operations (kind "operation"): what kind, against whom, and Peg's two possible reports.
	Op        string `json:"op,omitempty"` // dirt | leverage | tail | smear | wet | other
	// Saved in the log; BuildView clears them (the target's id must never reach the client).
	Target    string `json:"target,omitempty"`
	IfSuccess string `json:"if_success,omitempty"`
	IfFailure string `json:"if_failure,omitempty"`
	Result    string `json:"result,omitempty"` // after it ran: what happened
	// Place: for a meeting agreed face to face, the game place it's at (#10). The character
	// is really there then, and walking in counts as attending.
	Place string `json:"place,omitempty"`
	// Answers: invitees who told the attaché whether they're coming (#3). Engine-only.
	Answers map[string]bool `json:"-"`
	// Excused: invitees who didn't come and sent apologies through Peg. Engine-only.
	Excused []string `json:"-"`
}

// Scene is where the attaché is right now. It lives only in the server's state.
type Scene struct {
	Kind       string // place | event | meeting
	Place      string
	Name       string
	Desc       string
	PlanID     string
	Present    []string
	KGBWatched bool            // a KGB front or Soviet function: everything you say is noted
	Gained     map[string]int  // trust gained per character this scene
	Talked     map[string]bool // characters spoken to this scene
	Learned    []string        // "char:fact" learned this scene
}

type Interrogation struct {
	Lines   []Line `json:"lines"`
	Answers int    `json:"answers"`
	Active  bool   `json:"active"`
	Outcome string `json:"outcome,omitempty"`
}

type Cable struct {
	Day  int    `json:"day"`
	Text string `json:"text"`
}

type State struct {
	Seq        int
	Seed       int64
	Name       string
	Day, Slot  int
	Budget     int
	Staff      int
	Suspicion  int
	Watched    bool // the Security Police keep a tail on you after an interrogation
	Chars      map[string]*CharState
	Where      map[string]string // "char|day|slot" -> place id, "" = elsewhere
	Scene      *Scene
	Plans      []*Plan
	Assistant  []Line
	Disclosed  map[string]string // fact id -> who disclosed it
	Reports    []string          // what the Security Police have heard, in their words
	Cables     []Cable
	Signs      []Cable // warning signs you've noticed, by day
	SignsSeen  int     // how many of the content's signs have shown
	Detentions int
	Found      []*Place                   // places the player went to on their own, added to their map
	Canon      map[string][]Detail        // truths established in play, by the character they're about
	Rels       map[string]map[string]*Rel // what characters have learned about each other in play
	Interro    *Interrogation
	Over       bool
	EndReason  string
	Score      int
	Grade      string
	Started    bool
}

func NewState(c *Content) *State {
	s := &State{Chars: map[string]*CharState{}, Where: map[string]string{}, Disclosed: map[string]string{}, Canon: map[string][]Detail{}}
	for _, ch := range c.Characters {
		s.Chars[ch.ID] = &CharState{KnownName: ch.Known, NameAt: -1}
	}
	return s
}

func whereKey(char string, day, slot int) string { return fmt.Sprintf("%s|%d|%d", char, day, slot) }

func (s *State) Plan(id string) *Plan {
	for _, p := range s.Plans {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// ---------- payloads ----------

type (
	GameStarted struct {
		Seed   int64  `json:"seed"`
		Name   string `json:"name"`
		Budget int    `json:"budget"`
		Staff  int    `json:"staff"`
	}
	ClockAdvanced     struct{ Day, Slot int }
	WhereaboutsRolled struct {
		Char  string `json:"char"`
		Day   int    `json:"day"`
		Slot  int    `json:"slot"`
		Place string `json:"place"`
	}
	SceneEntered struct {
		Kind       string   `json:"kind"`
		Place      string   `json:"place"`
		Name       string   `json:"name"`
		Desc       string   `json:"desc"`
		PlanID     string   `json:"plan_id,omitempty"`
		Present    []string `json:"present"`
		KGBWatched bool     `json:"watched,omitempty"`
	}
	LineSpoken struct {
		Char    string `json:"char"`
		Speaker string `json:"speaker"`
		Text    string `json:"text"`
	}
	TrustChanged struct {
		Char  string `json:"char"`
		Delta int    `json:"delta"`
	}
	CharFlag struct {
		Char string `json:"char"`
	}
	FactDisclosed struct {
		Char string `json:"char"`
		Fact string `json:"fact"`
	}
	ClaimMade struct {
		Char string `json:"char"`
		Claim
	}
	SuspicionChanged struct {
		Delta  int    `json:"delta"`
		Report string `json:"report,omitempty"` // what reached the Security Police
	}
	RumorHeard struct {
		Char  string `json:"char"`
		Level int    `json:"level"`
	}
	// PlanAnswered: an invitee told the attaché, in conversation, whether they'll come.
	PlanAnswered struct {
		Plan   string `json:"plan"`
		Char   string `json:"char"`
		Coming bool   `json:"coming"`
	}
	// PlanExcused: an invitee didn't come to a meeting, and their apology reached Peg.
	PlanExcused struct {
		Plan string `json:"plan"`
		Char string `json:"char"`
	}
	// OpResolved: an operation ran. The engine rolled the outcome; Result is Peg's report.
	OpResolved struct {
		Plan    string `json:"plan"`
		Success bool   `json:"success"`
		Result  string `json:"result"`
	}
	// Died: a character is dead, and gone from the game.
	Died struct {
		Char string `json:"char"`
		Day  int    `json:"day"`
	}
	// GhostFlagged records a reply that placed people in the room who weren't there (L13).
	// It changes nothing in the game; it's an alarm, read via /api/admin/recent.
	GhostFlagged struct {
		Char   string   `json:"char"`
		Ghosts []string `json:"ghosts"`
		Draft  string   `json:"draft"`
	}
	DiceRolled struct {
		Purpose string  `json:"purpose"`
		Odds    float64 `json:"odds"`
		Roll    float64 `json:"roll"`
		Success bool    `json:"success"`
	}
	SummaryWritten struct {
		Char string `json:"char"`
		Text string `json:"text"`
		Upto int    `json:"upto"`
	}
	AssistantSaid struct {
		Speaker string `json:"speaker"`
		Text    string `json:"text"`
	}
	PlanProposed struct{ Plan Plan }
	SceneSummary struct {
		PlanID  string   `json:"plan_id"`
		Talked  []string `json:"talked"`
		Learned []string `json:"learned"`
	}
	DetailEstablished struct {
		About  string `json:"about"`
		Text   string `json:"text"`
		Source string `json:"source"` // who said it
		Told   bool   `json:"told"`   // said to the attaché
	}
	PlaceFound struct {
		Place Place `json:"place"`
	}
	SignSeen struct {
		Text string `json:"text"`
	}
	PlanStatus struct {
		ID        string   `json:"id"`
		Status    string   `json:"status"`
		Attendees []string `json:"attendees,omitempty"`
	}
	BudgetChanged struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	NoteAdded struct {
		Char string `json:"char"`
		Text string `json:"text"`
	}
	CableReceived struct{ Text string }
	InterroLine   struct{ Speaker, Text string }
	InterroEnded  struct {
		Outcome string `json:"outcome"`
	}
	GameEnded struct {
		Reason string `json:"reason"`
		Score  int    `json:"score"`
		Grade  string `json:"grade"`
	}
)

// Apply folds one event into the state. It must stay free of randomness and AI calls, so
// replaying a log always rebuilds the same state.
func (s *State) Apply(e Event) error {
	s.Seq = e.Seq
	var err error
	dec := func(v any) { err = json.Unmarshal(e.Data, v) }
	switch e.Type {
	case "GameStarted":
		var p GameStarted
		dec(&p)
		s.Seed, s.Name, s.Budget, s.Staff, s.Started = p.Seed, p.Name, p.Budget, p.Staff, true
	case "ClockAdvanced":
		var p ClockAdvanced
		dec(&p)
		s.Day, s.Slot = p.Day, p.Slot
	case "WhereaboutsRolled":
		var p WhereaboutsRolled
		dec(&p)
		s.Where[whereKey(p.Char, p.Day, p.Slot)] = p.Place
	case "SceneEntered":
		var p SceneEntered
		dec(&p)
		// Being in the same room isn't meeting someone: Met is set only once you speak (LineSpoken).
		s.Scene = &Scene{Kind: p.Kind, Place: p.Place, Name: p.Name, Desc: p.Desc, PlanID: p.PlanID, Present: p.Present, KGBWatched: p.KGBWatched, Gained: map[string]int{}, Talked: map[string]bool{}}
	case "SceneLeft":
		s.Scene = nil
	case "LineSpoken":
		var p LineSpoken
		dec(&p)
		if c := s.Chars[p.Char]; c != nil {
			c.Lines = append(c.Lines, Line{Speaker: p.Speaker, Text: p.Text, Day: e.Day, Slot: e.Slot})
			c.Met = true
		}
		if s.Scene != nil {
			s.Scene.Talked[p.Char] = true
		}
	case "TrustChanged":
		var p TrustChanged
		dec(&p)
		if c := s.Chars[p.Char]; c != nil {
			c.Trust = clamp(c.Trust+p.Delta, 0, 5)
			if s.Scene != nil && p.Delta > 0 {
				s.Scene.Gained[p.Char] += p.Delta
			}
		}
	case "Introduced":
		var p struct{ Char, By string }
		dec(&p)
		s.Chars[p.Char].IntroducedBy = p.By
	case "NameLearned":
		var p CharFlag
		dec(&p)
		s.Chars[p.Char].KnownName = true
		s.Chars[p.Char].NameAt = e.Day*4 + e.Slot
	case "Recruited":
		var p CharFlag
		dec(&p)
		s.Chars[p.Char].Recruited = true
	case "Reported":
		var p CharFlag
		dec(&p)
		s.Chars[p.Char].Reported = true
	case "FactDisclosed":
		var p FactDisclosed
		dec(&p)
		if _, ok := s.Disclosed[p.Fact]; !ok {
			s.Disclosed[p.Fact] = p.Char
		}
		if s.Scene != nil {
			s.Scene.Learned = append(s.Scene.Learned, p.Char+":"+p.Fact)
		}
		c := s.Chars[p.Char]
		if !contains(c.Learned, p.Fact) {
			c.Learned = append(c.Learned, p.Fact)
			c.LearnedAt = append(c.LearnedAt, e.Day*4+e.Slot)
		}
	case "ClaimMade":
		var p ClaimMade
		dec(&p)
		s.Chars[p.Char].Claims = append(s.Chars[p.Char].Claims, p.Claim)
	case "SuspicionChanged":
		var p SuspicionChanged
		dec(&p)
		s.Suspicion = clamp(s.Suspicion+p.Delta, 0, 200)
		if p.Report != "" {
			s.Reports = append(s.Reports, p.Report)
		}
	case "RumorHeard":
		var p RumorHeard
		dec(&p)
		if c := s.Chars[p.Char]; c != nil && p.Level > c.Rumor {
			c.Rumor = p.Level
		}
	case "DiceRolled":
		// recorded for audit and replay; no state change
	case "SummaryWritten":
		var p SummaryWritten
		dec(&p)
		c := s.Chars[p.Char]
		c.Summary, c.SummaryUpto = p.Text, p.Upto
	case "AssistantSaid":
		var p AssistantSaid
		dec(&p)
		s.Assistant = append(s.Assistant, Line{Speaker: p.Speaker, Text: p.Text, Day: e.Day, Slot: e.Slot})
	case "PlanProposed":
		var p PlanProposed
		dec(&p)
		pl := p.Plan
		s.Plans = append(s.Plans, &pl)
	case "PlanStatus":
		var p PlanStatus
		dec(&p)
		if pl := s.Plan(p.ID); pl != nil {
			pl.Status = p.Status
			if p.Attendees != nil {
				pl.Attendees = p.Attendees
			}
		}
	case "BudgetChanged":
		var p BudgetChanged
		dec(&p)
		s.Budget += p.Delta
	case "NoteAdded":
		var p NoteAdded
		dec(&p)
		s.Chars[p.Char].Notes = append(s.Chars[p.Char].Notes, p.Text)
	case "CableReceived":
		var p CableReceived
		dec(&p)
		s.Cables = append(s.Cables, Cable{Day: e.Day, Text: p.Text})
	case "Detained":
		s.Scene = nil
		s.Interro = &Interrogation{Active: true}
		s.Detentions++
	case "DetailEstablished":
		var p DetailEstablished
		dec(&p)
		d := Detail{Text: p.Text, Source: p.Source, KnownBy: []string{p.About}}
		if p.Source != p.About {
			d.KnownBy = append(d.KnownBy, p.Source)
		}
		if p.Told {
			d.KnownBy = append(d.KnownBy, Attache)
		}
		s.Canon[p.About] = append(s.Canon[p.About], d)
	case "Acquainted":
		var p Acquainted
		dec(&p)
		s.rel(p.A, p.B).Name, s.rel(p.A, p.B).How = true, p.How
		s.rel(p.B, p.A).Name, s.rel(p.B, p.A).How = true, p.How
	case "DetailSpread":
		var p DetailSpread
		dec(&p)
		if ds := s.Canon[p.About]; p.Index >= 0 && p.Index < len(ds) && !contains(ds[p.Index].KnownBy, p.To) {
			ds[p.Index].KnownBy = append(ds[p.Index].KnownBy, p.To)
		}
	case "PlaceFound":
		var p PlaceFound
		dec(&p)
		pl := p.Place
		s.Found = append(s.Found, &pl)
	case "SignSeen":
		var p SignSeen
		dec(&p)
		s.Signs = append(s.Signs, Cable{Day: e.Day, Text: p.Text})
		s.SignsSeen++
	case "SceneSummary":
		var p SceneSummary
		dec(&p)
		if pl := s.Plan(p.PlanID); pl != nil {
			pl.Talked, pl.Learned = p.Talked, p.Learned
		}
	case "InterroLine":
		var p InterroLine
		dec(&p)
		s.Interro.Lines = append(s.Interro.Lines, Line{Speaker: p.Speaker, Text: p.Text, Day: e.Day, Slot: e.Slot})
		if p.Speaker == "you" {
			s.Interro.Answers++
		}
	case "InterroEnded":
		var p InterroEnded
		dec(&p)
		s.Interro.Active, s.Interro.Outcome = false, p.Outcome
		if p.Outcome == "watched" {
			s.Watched = true
		}
	case "InterroClosed":
		s.Interro = nil
	case "PlanAnswered":
		var p PlanAnswered
		dec(&p)
		if pl := s.Plan(p.Plan); pl != nil {
			if pl.Answers == nil {
				pl.Answers = map[string]bool{}
			}
			pl.Answers[p.Char] = p.Coming
		}
	case "PlanExcused":
		var p PlanExcused
		dec(&p)
		if pl := s.Plan(p.Plan); pl != nil {
			pl.Excused = append(pl.Excused, p.Char)
		}
	case "OpResolved":
		var p OpResolved
		dec(&p)
		if pl := s.Plan(p.Plan); pl != nil {
			pl.Status, pl.Result = "done", p.Result
		}
	case "LeverageGained":
		var p CharFlag
		dec(&p)
		s.Chars[p.Char].Leverage = true
	case "Tailed":
		var p CharFlag
		dec(&p)
		s.Chars[p.Char].Tailed = true
	case "Died":
		var p Died
		dec(&p)
		s.Chars[p.Char].Dead, s.Chars[p.Char].DiedDay = true, p.Day
	case "GhostFlagged":
		// A record only.
	case "GameEnded":
		var p GameEnded
		dec(&p)
		s.Over, s.EndReason, s.Score, s.Grade = true, p.Reason, p.Score, p.Grade
	default:
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	if err != nil {
		return fmt.Errorf("event %d %s: %w", e.Seq, e.Type, err)
	}
	return nil
}

// Replay rebuilds a state from a log.
func Replay(c *Content, events []Event) (*State, error) {
	s := NewState(c)
	for _, e := range events {
		if err := s.Apply(e); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Attache stands for the player in knowledge lists.
const Attache = "attaché"

// Detail is something established as true in play: invented by a character, checked against
// everything already true, and permanent from then on. Only some people know it.
type Detail struct {
	Text    string   `json:"text"`
	Source  string   `json:"source"`
	KnownBy []string `json:"known_by"`
}

// DetailsKnownBy lists what one person knows of the established truths about another.
func (s *State) DetailsKnownBy(about, knower string) []string {
	var out []string
	for _, d := range s.Canon[about] {
		if knower == about || contains(d.KnownBy, knower) {
			out = append(out, d.Text)
		}
	}
	return out
}
