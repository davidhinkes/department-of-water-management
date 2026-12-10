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
			tx2 := h.must(func(tx *Tx) error {
				tx.mingle([]string{"harmon", "kivi", "rautio", "koski"}, "a gathering", tags)
				return nil
			})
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

// ---------- second playtest round (#10 to #19) ----------

type arrangeAI struct{ place, day, part, reply string }

func (a arrangeAI) Call(ctx context.Context, r Request) (json.RawMessage, error) {
	if r.Role != "npc" {
		return MockAI{}.Call(ctx, r)
	}
	var rep npcReply
	rep.Reply = a.reply
	if rep.Reply == "" {
		rep.Reply = "Coffee at Ekberg tomorrow morning, then. I'll be there."
	}
	rep.Arrange = &struct {
		Place string `json:"place"`
		Day   string `json:"day"`
		Part  string `json:"part"`
	}{a.place, a.day, a.part}
	return json.Marshal(rep)
}

// #10: Bill agreed to coffee at Ekberg and never came, because nothing recorded it.
func TestMeetingsAgreedInConversationAreKept(t *testing.T) {
	kept, tries := 0, 0
	for seed := int64(1); seed <= 25; seed++ {
		h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
		tx, _ := NewTx(h.c, nil, h.ai)
		tx.Start(seed, "Test")
		h.log = tx.Out
		scene(h, "place", "torni", "Hotel Torni bar", "harmon")
		tx, _ = NewTx(h.c, h.log, MockAI{})
		tomorrow := daysAhead(tx)[1]
		h.ai = arrangeAI{"Café Ekberg", tomorrow, "morning", ""}
		h.must(func(tx *Tx) error {
			return tx.Talk(context.Background(), "harmon", "Coffee at Ekberg tomorrow morning?")
		})
		var p *Plan
		for _, pl := range h.state().Plans {
			if pl.Place == "ekberg" {
				p = pl
			}
		}
		if p == nil || p.Status != "proposed" || !p.Answers["harmon"] || p.Day != h.state().Day+1 || p.Slot != 0 {
			t.Fatalf("the agreed coffee should be offered, with Bill committed: %+v", p)
		}
		h.must(func(tx *Tx) error { return tx.Confirm(p.ID) })
		p = h.state().Plan(p.ID)
		h.ai = MockAI{}
		waitFor(h, *p)
		h.must(func(tx *Tx) error { return tx.Attend(p.ID) })
		s := h.state()
		tries++
		if s.Scene == nil || s.Scene.Place != "ekberg" {
			t.Fatal("attending an agreed meeting goes to the place")
		}
		if hasStr(s.Scene.Present, "harmon") {
			kept++
			if s.Plan(p.ID).Status != "done" {
				t.Fatal("walking in at the time keeps the meeting")
			}
		} else if !hasStr(s.Plan(p.ID).Excused, "harmon") {
			t.Fatal("if he doesn't come, he sends apologies")
		}
	}
	if kept < tries*3/4 {
		t.Fatalf("an agreed meeting should nearly always be kept: %d of %d", kept, tries)
	}
}

func TestImpossibleMeetingsAreNotBooked(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "harmon")
	tx, _ := NewTx(h.c, h.log, MockAI{})
	for _, a := range []arrangeAI{
		{"Hotel Torni bar", daysAhead(tx)[1], "morning", "Tomorrow morning at the Torni."}, // closed in the morning
		{"The Kämp sauna", daysAhead(tx)[1], "evening", "Tomorrow evening at the Kämp."},   // no such place
		{"Café Ekberg", "Sun 2 Jan (yesterday)", "morning", "Yesterday morning, then."},
		{"Café Ekberg", daysAhead(tx)[1], "morning", "I'm not on the list for the reception, no."}, // #23: never agreed
	} {
		h.ai = a
		h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "harmon", "Let's meet.") })
	}
	for _, p := range h.state().Plans {
		if hasStr(p.Invitees, "harmon") {
			t.Fatalf("nothing impossible should be booked: %+v", p)
		}
	}
}

// #11: characters know their own habits.
func TestCharactersKnowTheirOwnHabits(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "kuznetsov")
	p := promptAfter(h, "kuznetsov", "Where can I find you?")
	if !strings.Contains(p, "YOUR HABITS") || !strings.Contains(p[strings.Index(p, "YOUR HABITS"):], "Hotel Torni bar") {
		t.Fatalf("Kuznetsov should know he's at the Torni on weekends; prompt:\n%s", p)
	}
}

// #12: no invented whereabouts; real sightings; dates the model doesn't have to count.
func TestWhereaboutsAreTrueOrUnknown(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 9; i++ { // into the second week, so there's a past week to have seen
		h.must(func(tx *Tx) error { return tx.Wait() })
		if h.state().Scene != nil {
			h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		}
	}
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	tx, _ := NewTx(h.c, h.log, MockAI{})
	r := npcRequest(tx, "koski", "")
	if !strings.Contains(r.System, "WHERE PEOPLE ARE") || !strings.Contains(r.System, "say you don't know") {
		t.Fatal("characters should say they don't know rather than invent whereabouts")
	}
	if !strings.Contains(r.Prompt, "DAYS AHEAD: ") || !strings.Contains(r.Prompt, "(tomorrow)") {
		t.Fatal("the days ahead should be labelled")
	}
	i := strings.Index(r.Prompt, "WHO COMES TO YOUR PLACES")
	if i < 0 || !strings.Contains(r.Prompt[i:], "seen there ") || !strings.Contains(r.Prompt[i:], " days ago)") {
		t.Fatalf("the waitress should have real, dated sightings; prompt:\n%s", r.Prompt[i:])
	}
}

// #13: a regular in the room is still a regular.
func TestARegularInTheRoomIsStillARegular(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo", "kuznetsov")
	p := promptAfter(h, "salo", "Is the young one with the glasses a regular?")
	if !strings.Contains(p, "Dmitri Kuznetsov, ") || !strings.Contains(p, "(here now): Hotel Torni bar") {
		t.Fatalf("Kuznetsov is a regular and is here; prompt:\n%s", p)
	}
}

// #17: a mildly pointed question gets no aside.
func TestMildQuestionsGetNoAside(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	h.ai = fakeAI{"npc", npcReply{Reply: "That's Mr. Halme. He comes in most mornings.", Exposure: 1}}
	h.must(func(tx *Tx) error {
		return tx.Talk(context.Background(), "koski", "Who's the man in the gray overcoat?")
	})
	if l := h.state().Chars["koski"].Lines; l[len(l)-1].Speaker == "aside" {
		t.Fatalf("asking about the regulars shouldn't read as dangerous: %q", l[len(l)-1].Text)
	}
}

// #18: only people who've been to the office know about its ceiling.
func TestTheLeakingCeilingIsPegsJoke(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	tx, _ := NewTx(h.c, h.log, MockAI{})
	if r := npcRequest(tx, "salo", ""); strings.Contains(r.System+r.Prompt, "ceiling") {
		t.Fatal("the bartender has never seen the attaché's office")
	}
}

// #19: places stay where they are.
func TestPlacesHaveFixedAddresses(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "salo")
	if p := promptAfter(h, "salo", "Where's Ekberg?"); !strings.Contains(p, "- Café Ekberg: Bulevardi 9") {
		t.Fatal("every character should get Ekberg's address")
	}
}

// ---------- operations: "we're all spies, so there are no morals" ----------

// bookOp asks Peg (offline) for an operation, confirms it, and lets it run.
func bookOp(t *testing.T, seed int64, ask string) (*harness, *Plan) {
	h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
	tx, _ := NewTx(h.c, nil, h.ai)
	tx.Start(seed, "Test")
	h.log = tx.Out
	// Peg can only target people the attaché knows: meet them first.
	scene(h, "place", "torni", "Hotel Torni bar", "volkov", "harmon", "laine")
	for _, id := range []string{"volkov", "harmon", "laine"} {
		h.log = append(h.log, mkEvent(h, "NameLearned", CharFlag{Char: id}))
	}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), ask) })
	pp := proposed(h.state())
	if pp == nil || pp.Kind != "operation" {
		t.Fatalf("Peg should propose an operation for %q, got %+v", ask, pp)
	}
	p := *pp
	h.must(func(tx *Tx) error { return tx.Confirm(p.ID) })
	for {
		s := h.state()
		if q := s.Plan(p.ID); q.Status == "done" {
			return h, q
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
		if h.state().Scene != nil {
			h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		}
	}
}

func TestPegNeverRefuses(t *testing.T) {
	h := newHarness(t)
	tx, _ := NewTx(h.c, h.log, MockAI{})
	sys := assistantRequest(tx).System
	for _, want := range []string{"there are no morals", "you never refuse", "operations"} {
		if !strings.Contains(strings.ToLower(sys), want) {
			t.Errorf("Peg's prompt should say %q", want)
		}
	}
	if strings.Contains(sys, "logistics only") {
		t.Error("Peg is a fixer now, not logistics only")
	}
}

func TestTakingSomeoneOutIsForGood(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		h, p := bookOp(t, seed, "take out harmon")
		s := h.state()
		if !strings.Contains(p.Result, "Clean job") {
			if s.Chars["harmon"].Dead {
				t.Fatal("a failed hit leaves him alive")
			}
			continue
		}
		if !s.Chars["harmon"].Dead {
			t.Fatal("a successful hit kills him")
		}
		// He's gone: nowhere to be found, ever again, and the town knows.
		for d := s.Day; d < s.Day+14; d++ {
			for sl := 0; sl < 4; sl++ {
				tx, _ := NewTx(h.c, h.log, MockAI{})
				if tx.whereabouts("harmon", d, sl) != "" {
					t.Fatal("the dead don't turn up anywhere")
				}
			}
		}
		if !strings.Contains(strings.Join(s.DetailsKnownBy("harmon", "salo"), " "), "died suddenly") {
			t.Fatal("the bartender should hear Bill died")
		}
		tx, _ := NewTx(h.c, h.log, MockAI{})
		if r, _ := tx.checkPlan(&planReply{Kind: "meeting", Title: "Lunch", Day: s.Day + 1, Slot: 1, Invitees: []string{Handle(s, "harmon")}, Size: "small"}); r.ID != "" {
			t.Fatal("you can't have lunch with a dead man")
		}
		v := BuildView(h.c, s, nil)
		for _, pv := range v.People {
			if pv.ID == Handle(s, "harmon") && !pv.Dead {
				t.Fatal("his file should say he's dead")
			}
		}
		if s.Suspicion < 15 {
			t.Fatalf("a killing draws heat: suspicion %d", s.Suspicion)
		}
		return
	}
	t.Fatal("no seed succeeded")
}

func TestLeverageMakesPressureWork(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		h, _ := bookOp(t, seed, "get leverage on laine")
		if h.state().Chars["laine"].Leverage {
			v := BuildView(h.c, h.state(), nil)
			for _, pv := range v.People {
				if pv.ID == Handle(h.state(), "laine") && !pv.Leverage {
					t.Fatal("the file should show the leverage")
				}
			}
			return
		}
	}
	t.Fatal("no seed succeeded")
}

func TestTailRevealsHabitsAndDirtRevealsSecrets(t *testing.T) {
	gotTail, gotDirt := false, false
	for seed := int64(1); seed <= 30 && !(gotTail && gotDirt); seed++ {
		if h, _ := bookOp(t, seed, "tail volkov"); h.state().Chars["volkov"].Tailed {
			for _, pv := range BuildView(h.c, h.state(), nil).People {
				if pv.ID == Handle(h.state(), "volkov") && len(pv.Habits) > 0 {
					gotTail = true
				}
			}
		}
		if h, _ := bookOp(t, seed, "dig up dirt on laine"); len(h.state().Chars["laine"].Learned) > 0 {
			gotDirt = true
		}
		if h, _ := bookOp(t, seed, "dig up dirt on volkov"); strings.Contains(strings.Join(h.state().DetailsKnownBy("volkov", Attache), " "), "KGB") && !gotDirt {
			t.Log("dirt on Volkov turned up the KGB")
		}
	}
	if !gotTail || !gotDirt {
		t.Fatalf("tail habits %v, dirt %v", gotTail, gotDirt)
	}
}

func TestFailedOperationsBackfire(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		h, p := bookOp(t, seed, "smear volkov")
		if strings.Contains(p.Result, "A neighbour saw") {
			if h.state().Suspicion < 13 {
				t.Fatalf("a failed operation should draw real heat, got %d", h.state().Suspicion)
			}
			return
		}
	}
	t.Fatal("no seed failed")
}

// ---------- third round (#20 to #22) ----------

// #22: the waitress knows Halme only as the gray overcoat; being a regular doesn't give her his name.
func TestRegularsKnownBySightKeepTheirNamesSecret(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	p := promptAfter(h, "koski", "Who's the man in the gray overcoat?")
	i := strings.Index(p, "WHO COMES TO YOUR PLACES")
	if i < 0 || strings.Contains(p, "Tapio Halme") || strings.Contains(p, "Halme") {
		t.Fatalf("Koski doesn't know Halme's name; prompt:\n%s", p[max(i, 0):])
	}
	if !strings.Contains(p[i:], "the man in the gray overcoat") {
		t.Fatal("she still knows him by sight")
	}
}

// #21: a fixture who was off doesn't know who came in, and a meeting held at the place counts.
func TestAFixtureOffShiftDoesNotDenySightings(t *testing.T) {
	for seed := int64(1); seed <= 60; seed++ {
		h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
		tx, _ := NewTx(h.c, nil, h.ai)
		tx.Start(seed, "Test")
		h.log = tx.Out
		s := h.state()
		// A drink with Halme at the Torni, booked through Peg, the next evening.
		p := Plan{ID: "drinks1", Kind: "meeting", Title: "Drinks with Tapio Halme", Day: s.Day + 1, Slot: 2, Venue: "The Hotel Torni bar, a corner table.", Invitees: []string{"halme"}, Status: "confirmed"}
		h.log = append(h.log, mkEvent(h, "PlanProposed", PlanProposed{Plan: p}), mkEvent(h, "PlanAnswered", PlanAnswered{Plan: p.ID, Char: "halme", Coming: true}))
		waitFor(h, p)
		h.must(func(tx *Tx) error { return tx.Attend(p.ID) })
		if !hasStr(h.state().Plan(p.ID).Attendees, "halme") {
			continue
		}
		h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		for h.state().Slot != 2 {
			h.must(func(tx *Tx) error { return tx.Wait() })
		}
		scene(h, "place", "torni", "Hotel Torni bar", "salo")
		pr := promptAfter(h, "salo", "I had a drink with Halme here last night.")
		tx2, _ := NewTx(h.c, h.log, MockAI{})
		ago := tx2.Ago(p.Day, p.Slot)
		on := strings.Contains(pr, "- "+ago+": Hotel Torni bar")
		off := strings.Contains(pr, "- "+ago+": off, not at Hotel Torni bar")
		if on == off {
			t.Fatalf("seed %d: Salo must know whether he was on that evening:\n%s", seed, pr)
		}
		if on && !strings.Contains(pr, "seen there "+ago) {
			t.Fatalf("seed %d: Salo was on and Halme was at the Torni; he saw him:\n%s", seed, pr)
		}
		if off && strings.Contains(pr, "seen there "+ago) {
			t.Fatalf("seed %d: Salo was off; he saw nothing:\n%s", seed, pr)
		}
		return
	}
	t.Fatal("Halme never came")
}

// #20: no week of absence before the game began.
func TestNoInventedHistoryOnDayOne(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	if p := promptAfter(h, "koski", "Seen Laine lately?"); strings.Contains(p, "in the past week") {
		t.Fatal("on the first morning there's no past week to speak of")
	}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	for i := 0; i < 6; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
		if h.state().Scene != nil {
			h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		}
	}
	scene(h, "place", "ekberg", "Café Ekberg", "koski")
	if p := promptAfter(h, "koski", "Seen Laine lately?"); strings.Contains(p, "in the past week") {
		t.Fatal("two days in, absences date from the start of the game, not a week back")
	}
}

// ---------- fourth round (#23 to #27) ----------

// #23: a meeting offered in conversation waits for the attaché's confirmation, and Peg
// proposing something else doesn't withdraw it.
func TestMeetingsOfferedInConversationWaitForConfirmation(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "harmon")
	tx, _ := NewTx(h.c, h.log, MockAI{})
	h.ai = arrangeAI{"Café Ekberg", daysAhead(tx)[1], "morning", ""}
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "harmon", "Coffee tomorrow?") })
	var offered *Plan
	for _, p := range h.state().Plans {
		if p.Place == "ekberg" {
			offered = p
		}
	}
	if offered == nil || offered.Status != "proposed" {
		t.Fatalf("the meeting should be offered, not booked: %+v", offered)
	}
	h.ai = MockAI{}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "jazz party") })
	if st := h.state().Plan(offered.ID).Status; st != "proposed" {
		t.Fatalf("Peg's new proposal shouldn't withdraw Bill's offer: %s", st)
	}
	h.must(func(tx *Tx) error { return tx.Confirm(offered.ID) })
	if st := h.state().Plan(offered.ID).Status; st != "confirmed" {
		t.Fatal("confirming books it")
	}
}

// #24, #25: Peg remembers the past week and knows only the habits the station has learned.
func TestPegRemembersTheWeekAndDoesNotGuessHabits(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		h, _ := bookOp(t, seed, "tail volkov")
		s := h.state()
		tx, _ := NewTx(h.c, h.log, MockAI{})
		r := assistantRequest(tx)
		if !strings.Contains(r.System, "say you don't know") || !strings.Contains(r.Prompt, "THE PAST WEEK (what actually happened)") {
			t.Fatalf("Peg should remember the week and not guess habits:\n%s", r.Prompt)
		}
		if !strings.Contains(r.Prompt, "Operation Tail") {
			t.Fatal("the tail should be in the past week")
		}
		if s.Chars["volkov"].Tailed {
			if !strings.Contains(r.Prompt, "HABITS YOU KNOW (from your people's tails):\n- Arkady Volkov: Hotel Torni bar") {
				t.Fatalf("Peg should know what the tail found:\n%s", r.Prompt)
			}
			return
		}
	}
	t.Fatal("no tail succeeded")
}

// #26: a character with no regular place knows only who they actually saw.
func TestEveryoneKnowsOnlyWhoTheyActuallySaw(t *testing.T) {
	h := newHarness(t)
	scene(h, "place", "torni", "Hotel Torni bar", "kuznetsov")
	p := promptAfter(h, "kuznetsov", "When did you last see Elsa Nordström?")
	if !strings.Contains(p, "WHO YOU'VE SEEN LATELY") || !strings.Contains(p, "say you don't know") {
		t.Fatalf("Kuznetsov needs a true list or a plain 'you don't know':\n%s", p)
	}
}

// #27: a regular sitting in the room isn't "not seen since the holiday".
func TestARegularHereNowIsNotUnseen(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 20; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
		if h.state().Scene != nil {
			h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
		}
	}
	scene(h, "place", "ekberg", "Café Ekberg", "koski", "kuznetsov")
	p := promptAfter(h, "koski", "Is the Russian gentleman a regular?")
	for _, l := range strings.Split(p, "\n") {
		if strings.Contains(l, "(here now)") && strings.Contains(l, "not seen there") {
			t.Fatalf("contradiction: %s", l)
		}
	}
}
