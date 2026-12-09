package game

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func scene(h *harness, kind, place, name string, present ...string) {
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: kind, Place: place, Name: name, Present: present}))
}

func promptAfter(h *harness, speaker, said string) string {
	h.log = append(h.log, mkEvent(h, "LineSpoken", LineSpoken{Char: speaker, Speaker: "you", Text: said}))
	tx, _ := NewTx(h.c, h.log, MockAI{})
	return npcRequest(tx, speaker, "").Prompt
}

func TestAskingAboutSomeoneTheyNeverHeardOf(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "harmon")
	p := promptAfter(h, "harmon", "Do you know a nervous young Russian, Viktor?")
	if !strings.Contains(p, "never heard of this person") {
		t.Fatal("Harmon has never heard of Sobolev and must say so")
	}
	if strings.Contains(p, "Sobolev") || strings.Contains(p, "cipher") {
		t.Fatal("the prompt must not leak who the person really is")
	}
}

func TestAskingAboutSomeoneTheyKnow(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	p := promptAfter(h, "salo", "What's the story with Volkov?")
	if !strings.Contains(p, "PEOPLE THE ATTACHÉ JUST ASKED ABOUT") || !strings.Contains(p, "tips in dollars") {
		t.Fatal("the bartender should get his own beliefs about Volkov")
	}
	if !strings.Contains(p, "don't know where they are") {
		t.Fatal("he hasn't seen Volkov lately, so he doesn't know where he is")
	}
}

func TestWhereaboutsOfAbsentPeopleComeFromWhatTheySaw(t *testing.T) {
	h := newHarness(t)
	// Yesterday evening both the bartender and Volkov were at the Torni.
	h.log = append(h.log, mkEvent(h, "WhereaboutsRolled", WhereaboutsRolled{Char: "salo", Day: 0, Slot: 2, Place: "torni"}))
	h.log = append(h.log, mkEvent(h, "WhereaboutsRolled", WhereaboutsRolled{Char: "volkov", Day: 0, Slot: 2, Place: "torni"}))
	for i := 0; i < 6; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	p := promptAfter(h, "salo", "Was Arkady in here last night?")
	if !strings.Contains(p, "You saw them recently: Monday 3 January, evening, at Hotel Torni bar") {
		t.Fatalf("the bartender saw Volkov on Monday evening; prompt:\n%s", p)
	}
}

func TestMentionsMatchNamesNotWords(t *testing.T) {
	h := newHarness(t)
	tx, _ := NewTx(h.c, h.log, h.ai)
	if got := tx.mentions("Can I pay the bill?", "salo"); len(got) != 0 {
		t.Fatalf("'bill' isn't Bill Harmon: %v", got)
	}
	if got := tx.mentions("Is Bill around? And the photographer?", "salo"); len(got) != 2 {
		t.Fatalf("want Harmon and Lehto, got %v", got)
	}
}

func TestPeopleMeetEachOtherAtEvents(t *testing.T) {
	h := newHarness(t)
	met := false
	for seed := int64(1); seed < 40 && !met; seed++ {
		tx, _ := NewTx(h.c, nil, MockAI{})
		tx.Start(seed, "T")
		tx.mingle([]string{"harmon", "kivi", "rautio", "koski"}, "a jazz night")
		for _, e := range tx.Out {
			if e.Type == "Acquainted" {
				met = true
				var a Acquainted
				json.Unmarshal(e.Data, &a)
				if k := Knows(tx.C, tx.S, a.A, a.B); k == nil || !k.Name || !strings.Contains(k.Believes, "jazz night") {
					t.Fatalf("after meeting, %s should know %s's name and where they met: %+v", a.A, a.B, k)
				}
			}
		}
	}
	if !met {
		t.Fatal("over many seeds, strangers at an event should sometimes meet")
	}
}

func TestGossipSpreadsDetailsAlongTies(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "DetailEstablished", DetailEstablished{About: "kivi", Text: "Marjatta Kivi sings in a church choir.", Source: "kivi", Told: true}))
	// Kivi's ties are Laine and Aaltonen. Over a few weeks, one of them should hear it.
	for i := 0; i < 4*21; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
		if s := h.state(); s.Over || s.Interro != nil {
			break
		}
	}
	kb := h.state().Canon["kivi"][0].KnownBy
	if !contains(kb, "laine") && !contains(kb, "aaltonen") {
		t.Fatalf("gossip never spread: %v", kb)
	}
	// Everyone who heard it is tied to someone else who knew it: gossip travels by ties only.
	for _, who := range kb {
		if who == Attache || who == "kivi" {
			continue
		}
		linked := false
		for _, other := range kb {
			if other != who && other != Attache && contains(h.c.Char(other).Ties, who) {
				linked = true
			}
		}
		if !linked {
			t.Fatalf("%s heard it without a tie to anyone who knew", who)
		}
	}
}

// Play hundreds of random moves with offline replies and check the invariants after each:
// replay gives the same state, the view never sends null lists, and nothing hidden leaks.
func TestRandomPlayKeepsInvariants(t *testing.T) {
	for seed := int64(1); seed <= 6; seed++ {
		r := rand.New(rand.NewSource(seed))
		h := newHarness(t)
		ctx := context.Background()
		lines := []string{"Hello there.", "What's your name?", "Tell me a secret.", "Do you know Bill or the photographer?", "I'm a spy.", "Would you work for me?"}
		for step := 0; step < 250; step++ {
			s := h.state()
			if s.Over {
				break
			}
			var f func(*Tx) error
			switch {
			case s.Interro != nil && s.Interro.Active:
				f = func(tx *Tx) error { return tx.Answer(ctx, lines[r.Intn(len(lines))]) }
			case s.Interro != nil:
				f = func(tx *Tx) error { return tx.CloseInterrogation() }
			case s.Scene != nil && len(s.Scene.Present) > 0 && r.Intn(3) > 0:
				who := s.Scene.Present[r.Intn(len(s.Scene.Present))]
				line := lines[r.Intn(len(lines))]
				f = func(tx *Tx) error { return tx.Talk(ctx, who, line) }
			case s.Scene != nil:
				f = func(tx *Tx) error { return tx.Leave(ctx) }
			default:
				switch r.Intn(7) {
				case 0:
					f = func(tx *Tx) error { return tx.GoTo([]string{"office", "torni", "ekberg"}[r.Intn(3)]) }
				case 1:
					f = func(tx *Tx) error {
						return tx.AskAssistant(ctx, []string{"jazz party", "poker night", "lunch with Liisa"}[r.Intn(3)])
					}
				case 2:
					if p := proposed(s); p != nil {
						id := p.ID
						f = func(tx *Tx) error { return tx.Confirm(id) }
					}
				case 3:
					for _, p := range s.Plans {
						if p.Day == s.Day && p.Slot == s.Slot && (p.Status == "confirmed" || p.Status == "invited" || p.Status == "accepted") {
							id := p.ID
							f = func(tx *Tx) error { return tx.Attend(id) }
						}
					}
				case 4:
					f = func(tx *Tx) error {
						return tx.GoSomewhere(ctx, []string{"Kotiharju Sauna", "the market square", "the moon"}[r.Intn(3)])
					}
				case 5:
					f = func(tx *Tx) error { return tx.RSVP(fmt.Sprintf("c%d", 1+r.Intn(8)), r.Intn(2) == 0) }
				}
				if f == nil {
					f = func(tx *Tx) error { return tx.Wait() }
				}
			}
			tx, err := h.do(f)
			if _, isRule := err.(ErrRule); err != nil && !isRule {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			_ = tx
			// Invariants.
			s1, s2 := h.state(), h.state()
			v1, _ := json.Marshal(BuildView(h.c, s1, nil))
			v2, _ := json.Marshal(BuildView(h.c, s2, nil))
			if string(v1) != string(v2) {
				t.Fatalf("seed %d step %d: replay is not deterministic", seed, step)
			}
			for _, k := range []string{`"present":null`, `"people":null`, `"plans":null`, `"assistant":null`, `"lines":null`, `"encounters":null`, `"missed":null`} {
				if strings.Contains(string(v1), k) {
					t.Fatalf("seed %d step %d: view has %s", seed, step, k)
				}
			}
			secrets := []string{"Suojelupoliisi", "Cipher clerk"}
			for _, ch := range h.c.Characters {
				secrets = append(secrets, `"`+ch.ID+`"`, ch.ID+":") // ids as values, or in "char:fact" pairs
			}
			for _, secret := range secrets {
				if strings.Contains(string(v1), secret) {
					t.Fatalf("seed %d step %d: view leaks %s", seed, step, secret)
				}
			}
			if s1.Budget < 0 {
				t.Fatalf("seed %d step %d: budget went negative", seed, step)
			}
		}
	}
}

func TestHandlesAreUniqueAndOpaque(t *testing.T) {
	c := LoadContent()
	for seed := int64(1); seed < 50; seed++ {
		s := NewState(c)
		s.Seed = seed
		seen := map[string]string{}
		for _, ch := range c.Characters {
			h := Handle(s, ch.ID)
			if other, dup := seen[h]; dup {
				t.Fatalf("seed %d: %s and %s share handle %s", seed, ch.ID, other, h)
			}
			seen[h] = ch.ID
			if strings.Contains(h, ch.ID) || CharByHandle(c, s, h) != ch.ID {
				t.Fatalf("seed %d: bad handle %s for %s", seed, h, ch.ID)
			}
		}
	}
}

func TestRSVPOnlyForInvitationsStillAhead(t *testing.T) {
	h := newHarness(t)
	if _, err := h.do(func(tx *Tx) error { return tx.RSVP("p1", true) }); err == nil {
		t.Fatal("you can only RSVP to invitations")
	}
	c1 := *h.state().Plan("c1")
	for {
		s := h.state()
		if before(c1.Day, c1.Slot, s.Day, s.Slot) {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	if _, err := h.do(func(tx *Tx) error { return tx.RSVP("c1", true) }); err == nil {
		t.Fatal("an invitation that's over can't be accepted")
	}
}

func TestCanonRejectsEspionageAndCapsProposals(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Ha.", NewDetails: []newDetail{
		{About: "self", Text: "Collects stamps."}, {About: "self", Text: "Plays the accordion."}, {About: "self", Text: "Owns a sailboat."},
	}}}
	scene(h, "place", "torni", "Hotel Torni bar", "harmon")
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "harmon", "Hobbies?") })
	if n := len(h.state().Canon["harmon"]); n != 2 {
		t.Fatalf("at most two new details per line, got %d", n)
	}
}

// L13: the bartender, alone at the Torni, said Volkov and Bill were at the far end. They
// were somewhere else. A reply that puts someone in the room who isn't there is redone.
type ghostAI struct {
	calls   *int
	prompts *[]string
}

func (g ghostAI) Call(ctx context.Context, r Request) (json.RawMessage, error) {
	if r.Role != "npc" {
		return MockAI{}.Call(ctx, r)
	}
	*g.calls++
	*g.prompts = append(*g.prompts, r.Prompt)
	if *g.calls == 1 {
		return json.Marshal(npcReply{Reply: "Arkady's at the far end with his whisky, and Bill in the plaid jacket is making friends.", HereNow: []string{"Arkady", "Bill in the plaid jacket"}})
	}
	return json.Marshal(npcReply{Reply: "Quiet tonight. Just me and a few strangers.", HereNow: []string{}})
}

func TestNobodyIsImaginedIntoTheRoom(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	calls, prompts := 0, []string{}
	h.ai = ghostAI{&calls, &prompts}
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Who is here?") })
	if calls != 2 {
		t.Fatalf("the reply placing Volkov and Harmon in the bar should be redone once; calls = %d", calls)
	}
	if !strings.Contains(prompts[1], "Arkady Volkov and Bill Harmon were here. That's wrong") {
		t.Fatalf("the retry should say who isn't here; got:\n%s", prompts[1][len(prompts[1])-300:])
	}
	s := h.state()
	lines := s.Chars["salo"].Lines
	if got := lines[len(lines)-1].Text; strings.Contains(got, "Arkady") {
		t.Fatalf("the ghost line was saved: %q", got)
	}
}

type stubbornAI struct{}

func (stubbornAI) Call(ctx context.Context, r Request) (json.RawMessage, error) {
	if r.Role != "npc" {
		return MockAI{}.Call(ctx, r)
	}
	return json.Marshal(npcReply{Reply: "(He nods down the bar.) Arkady Volkov is at the far end. What'll it be?", HereNow: []string{"Arkady Volkov"}})
}

func TestAGhostThatWontLeaveIsCut(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	h.ai = stubbornAI{}
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Who is here?") })
	lines := h.state().Chars["salo"].Lines
	got := lines[len(lines)-1].Text
	if strings.Contains(got, "Arkady") || !strings.Contains(got, "What'll it be?") {
		t.Fatalf("sentences about the absent man should be cut, the rest kept: %q", got)
	}
}

func TestPeopleInTheRoomAreFine(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo", "volkov")
	h.ai = stubbornAI{}
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Who is here?") })
	lines := h.state().Chars["salo"].Lines
	if got := lines[len(lines)-1].Text; !strings.Contains(got, "Arkady Volkov is at the far end") {
		t.Fatalf("Volkov really is here; the line should stand: %q", got)
	}
}

// Characters know who comes to the places they're at themselves, and when, and nothing else.
func TestRegularsAreKnownWhereYouWork(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	p := promptAfter(h, "salo", "Who usually comes in?")
	if !strings.Contains(p, "WHO COMES TO YOUR PLACES") || !strings.Contains(p, "Bill Harmon, the loud American in the plaid jacket: Hotel Torni bar, weekdays in the evenings (often)") {
		t.Fatalf("the bartender should know Bill's evenings at the Torni; prompt:\n%s", p)
	}
	if strings.Contains(p, "Bill Harmon, the loud American in the plaid jacket: Your office") {
		t.Fatal("the bartender can't know where else Bill goes")
	}
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	p = promptAfter(h, "koski", "Who usually comes in?")
	if strings.Contains(p, "Torni") && strings.Contains(p, "WHO COMES TO YOUR PLACES") && strings.Contains(p[strings.Index(p, "WHO COMES TO YOUR PLACES"):], "Torni") {
		t.Fatal("the waitress knows the café crowd, not the bar's")
	}
	if !strings.Contains(p, "not here now") {
		t.Fatal("people she knows who aren't in the café should be marked as not here")
	}
}
