package game

// Tests named after the playtest issues filed on GitHub (Dec 2026).

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// #1 (L14): Peg said "I've booked..." before the player confirmed, and promised errands the
// game can't run.
func TestPegProposesRatherThanBooks(t *testing.T) {
	h := newHarness(t)
	tx, _ := NewTx(h.c, h.log, MockAI{})
	sys := assistantRequest(tx).System
	if strings.Contains(sys, "what you've set up") || !strings.Contains(sys, `never say "I've booked"`) || !strings.Contains(sys, "never promise anything else") {
		t.Fatal("Peg must propose, not claim it's booked, and promise only what plans can do")
	}
}

// #9: a player-named real place keeps its well-known facts.
func TestRealPlacesKeepTheirFacts(t *testing.T) {
	h := newHarness(t)
	tx, _ := NewTx(h.c, h.log, MockAI{})
	if !strings.Contains(placeRequest(tx, "Yrjönkatu Swimming Hall").System, "keep its well-known facts") {
		t.Fatal("the place prompt should keep the facts of real named places")
	}
}

// lunchWithLaine books a confirmed lunch with Laine for the next afternoon.
func lunchWithLaine(h *harness) Plan {
	s := h.state()
	p := Plan{ID: "lunch1", Kind: "meeting", Title: "Lunch with Juhani Laine", Day: s.Day + 1, Slot: 1, Venue: "Kappeli", Invitees: []string{"laine"}, Status: "confirmed"}
	h.log = append(h.log, mkEvent(h, "PlanProposed", PlanProposed{Plan: p}))
	return p
}

func waitFor(h *harness, p Plan) {
	for {
		s := h.state()
		if s.Day == p.Day && s.Slot == p.Slot {
			return
		}
		if s.Scene != nil {
			h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
			continue
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
}

type appointmentAI struct{ coming bool }

func (a appointmentAI) Call(ctx context.Context, r Request) (json.RawMessage, error) {
	if r.Role != "npc" {
		return MockAI{}.Call(ctx, r)
	}
	var rep npcReply
	rep.Reply = "Kappeli, yes. I'll see you there."
	rep.Appointments = append(rep.Appointments, struct {
		Plan   string `json:"plan"`
		Coming bool   `json:"coming"`
	}{"A1", a.coming})
	return json.Marshal(rep)
}

// #3: the character knows about the lunch, and saying so to your face is a commitment.
func TestAgreeingInPersonIsACommitment(t *testing.T) {
	for _, coming := range []bool{true, false} {
		h := newHarness(t)
		p := lunchWithLaine(h)
		scene(h, "place", "ekberg", "Café Ekberg", "laine")
		prompt := promptAfter(h, "laine", "Is lunch still on for tomorrow?")
		if !strings.Contains(prompt, "A1: Lunch with Juhani Laine") {
			t.Fatalf("Laine should know about the lunch; prompt:\n%s", prompt)
		}
		h.ai = appointmentAI{coming}
		h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "laine", "Is lunch still on?") })
		if got, ok := h.state().Plan(p.ID).Answers["laine"]; !ok || got != coming {
			t.Fatalf("coming=%v: his answer should be recorded, got %v %v", coming, got, ok)
		}
		h.ai = MockAI{}
		waitFor(h, p)
		h.must(func(tx *Tx) error { return tx.Attend(p.ID) })
		s := h.state()
		came := hasStr(s.Plan(p.ID).Attendees, "laine")
		if !coming && came {
			t.Fatal("he said he can't come, and came anyway")
		}
		if !coming && hasStr(s.Plan(p.ID).Excused, "laine") {
			t.Fatal("he already told you; no apology message needed")
		}
	}
}

// #3: whoever doesn't come to a meeting sends word through Peg, and later knows why.
func TestNoShowsSendWord(t *testing.T) {
	for seed := int64(1); seed < 40; seed++ {
		h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
		tx, _ := NewTx(h.c, nil, h.ai)
		tx.Start(seed, "Test")
		h.log = tx.Out
		p := lunchWithLaine(h)
		waitFor(h, p)
		h.must(func(tx *Tx) error { return tx.Attend(p.ID) })
		s := h.state()
		if hasStr(s.Plan(p.ID).Attendees, "laine") {
			continue
		}
		if !hasStr(s.Plan(p.ID).Excused, "laine") {
			t.Fatal("a no-show should send apologies")
		}
		last := s.Assistant[len(s.Assistant)-1].Text
		if !strings.Contains(last, "can't make Lunch with Juhani Laine") {
			t.Fatalf("Peg should pass on the message, got %q", last)
		}
		v := BuildView(h.c, s, nil)
		for _, pv := range v.Plans {
			if pv.ID == p.ID && len(pv.AttendeeNames) != 0 {
				t.Fatal("nobody came, and the card should say so")
			}
		}
		h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		scene(h, "place", "ekberg", "Café Ekberg", "laine")
		if pr := promptAfter(h, "laine", "What happened yesterday?"); !strings.Contains(pr, "you were held up") {
			t.Fatal("Laine should know he missed the lunch and why")
		}
		return
	}
	t.Skip("Laine came on every seed")
}

// #6: a fixture knows the regulars at their place by name.
func TestTheBartenderKnowsTheRegularsByName(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	p := promptAfter(h, "salo", "Do you know Liisa Aaltonen, the reporter?")
	if strings.Contains(p, "never heard of this person") {
		t.Fatal("Aaltonen drinks at the Torni; the bartender knows her")
	}
	if !strings.Contains(p, "Liisa Aaltonen, the journalist with the notebook: Hotel Torni bar") {
		t.Fatalf("her Torni habits should come with her name; prompt:\n%s", p)
	}
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	if p := promptAfter(h, "koski", "Do you know Bill Harmon?"); !strings.Contains(p, "never heard of this person") {
		t.Fatal("the waitress has no reason to know a bar regular")
	}
}

// #8: diplomats know each other, and official receptions introduce people.
func TestDiplomatsKnowEachOther(t *testing.T) {
	c := LoadContent()
	s := &State{Rels: map[string]map[string]*Rel{}}
	for _, pair := range [][2]string{{"volkov", "nordstrom"}, {"nordstrom", "volkov"}, {"kuznetsov", "nordstrom"}, {"sobolev", "kuznetsov"}} {
		if k := Knows(c, s, pair[0], pair[1]); k == nil || !k.Name {
			t.Errorf("%s should know %s by name", pair[0], pair[1])
		}
	}
}

func TestReceptionsIntroducePeople(t *testing.T) {
	met := func(tags []string) int {
		n := 0
		for seed := int64(1); seed <= 20; seed++ {
			h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
			tx, _ := NewTx(h.c, nil, h.ai)
			tx.Start(seed, "Test")
			h.log = tx.Out
			tx2 := h.must(func(tx *Tx) error { tx.mingle([]string{"harmon", "kivi", "rautio", "koski"}, "a gathering", tags); return nil })
			n += len(tx2.Out)
		}
		return n
	}
	if official, party := met([]string{"official"}), met([]string{"jazz"}); official <= party {
		t.Fatalf("an official reception should introduce more people than a jazz night: %d vs %d", official, party)
	}
}

// #7: a notable line gets an in-world note; the character never sees it.
func TestNotableLinesGetAnAside(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "volkov")
	h.ai = fakeAI{"npc", npcReply{Reply: "Ha! A KGB nest. You Americans and your films.", Exposure: 2, Trust: -1}}
	h.must(func(tx *Tx) error {
		return tx.Talk(context.Background(), "volkov", "Everyone says your embassy is a KGB nest and you're the boss.")
	})
	s := h.state()
	lines := s.Chars["volkov"].Lines
	last := lines[len(lines)-1]
	if last.Speaker != "aside" || !strings.Contains(last.Text, "went still") || !strings.Contains(last.Text, "cooled") {
		t.Fatalf("expected an aside about how that landed, got %+v", last)
	}
	tx, _ := NewTx(h.c, h.log, MockAI{})
	if strings.Contains(npcRequest(tx, "volkov", "").Prompt, "went still") {
		t.Fatal("the aside is the player's read, not part of the conversation")
	}
	var seen bool
	for _, p := range BuildView(h.c, s, nil).People {
		for _, e := range p.Encounters {
			seen = seen || len(e.Asides) > 0
		}
	}
	if !seen {
		t.Fatal("the contact log should keep the aside")
	}
	h2 := newHarness(t)
	scene(h2, "place", "torni", "Hotel Torni bar", "volkov")
	h2.ai = fakeAI{"npc", npcReply{Reply: "The weather, yes."}}
	h2.must(func(tx *Tx) error { return tx.Talk(context.Background(), "volkov", "Cold today.") })
	if l := h2.state().Chars["volkov"].Lines; l[len(l)-1].Speaker == "aside" {
		t.Fatal("ordinary talk gets no aside")
	}
}
