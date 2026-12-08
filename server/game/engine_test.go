package game

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// fakeAI returns a fixed reply for one role and falls back to MockAI otherwise.
type fakeAI struct {
	role string
	out  any
}

func (f fakeAI) Call(ctx context.Context, r Request) (json.RawMessage, error) {
	if r.Role == f.role {
		return json.Marshal(f.out)
	}
	return MockAI{}.Call(ctx, r)
}

type harness struct {
	t   *testing.T
	c   *Content
	log []Event
	ai  AI
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, c: LoadContent(), ai: MockAI{}}
	tx, _ := NewTx(h.c, nil, h.ai)
	tx.Start(42, "Test")
	h.log = tx.Out
	return h
}

// do runs a command and commits its events, like the server does.
func (h *harness) do(f func(tx *Tx) error) (*Tx, error) {
	tx, err := NewTx(h.c, h.log, h.ai)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := f(tx); err != nil {
		return tx, err
	}
	h.log = append(h.log, tx.Out...)
	return tx, nil
}

func (h *harness) must(f func(tx *Tx) error) *Tx {
	h.t.Helper()
	tx, err := h.do(f)
	if err != nil {
		h.t.Fatal(err)
	}
	return tx
}

func (h *harness) state() *State {
	s, err := Replay(h.c, h.log)
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

func TestContentIsValid(t *testing.T) {
	c := LoadContent()
	if len(c.Characters) < 10 || len(c.Requirements) != 3 {
		t.Fatalf("content looks thin: %d characters", len(c.Characters))
	}
}

func TestReplayRebuildsTheSameState(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.GoTo("ekberg") })
	s1 := h.state()
	s2 := h.state()
	b1, _ := json.Marshal(BuildView(h.c, s1, nil))
	b2, _ := json.Marshal(BuildView(h.c, s2, nil))
	if string(b1) != string(b2) {
		t.Fatal("replay is not deterministic")
	}
}

func TestWhereaboutsAreFrozenOnceRolled(t *testing.T) {
	h := newHarness(t)
	// Settle the waitress's whereabouts by arriving, then check they never change.
	for i := 0; i < 12; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	h.must(func(tx *Tx) error { return tx.GoTo("ekberg") })
	s := h.state()
	k := whereKey("koski", s.Day, s.Slot)
	first, ok := s.Where[k]
	if !ok {
		t.Fatal("arriving should settle everyone's whereabouts")
	}
	// Rolling again for the same slot must return the recorded answer and emit nothing.
	tx, _ := NewTx(h.c, h.log, h.ai)
	if got := tx.whereabouts("koski", s.Day, s.Slot); got != first || len(tx.Out) != 0 {
		t.Fatalf("whereabouts changed: %q then %q", first, got)
	}
}

func TestCharactersCanOnlyRevealFactsTheyHaveEarned(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Volkov is the resident.", Facts: []string{"F_resident", "F_made_up"}, Trust: 1}}
	// Put Kuznetsov in a scene with us.
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"kuznetsov"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "kuznetsov", "Who runs the KGB here?") })
	s := h.state()
	if _, ok := s.Disclosed["F_resident"]; ok {
		t.Fatal("a stranger revealed a trust-4 fact")
	}
	if _, ok := s.Disclosed["F_made_up"]; ok {
		t.Fatal("an invented fact was accepted")
	}
}

func TestTrustRisesAtMostOncePerScene(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Ha!", Trust: 1}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"aaltonen"}}))
	for i := 0; i < 4; i++ {
		h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "aaltonen", "Lovely evening.") })
	}
	if got := h.state().Chars["aaltonen"].Trust; got != 1 {
		t.Fatalf("trust after one scene = %d, want 1", got)
	}
}

func TestPlansAreCheckedAgainstTheRules(t *testing.T) {
	h := newHarness(t)
	tx, _ := NewTx(h.c, h.log, h.ai)
	if _, why := tx.checkPlan(&planReply{Kind: "event", Title: "Gala", Day: 2, Slot: 2, Size: "large"}); !strings.Contains(why, "staff") {
		t.Fatalf("a large event with one staff should be refused, got %q", why)
	}
	if _, why := tx.checkPlan(&planReply{Kind: "event", Title: "Past", Day: 0, Slot: 0, Size: "small"}); why == "" {
		t.Fatal("a plan for now should be refused")
	}
	if _, why := tx.checkPlan(&planReply{Kind: "event", Title: "Rich", Day: 3, Slot: 2, Size: "small", Cost: 99999}); !strings.Contains(why, "costs") {
		t.Fatalf("an unaffordable plan should be refused, got %q", why)
	}
	if _, why := tx.checkPlan(&planReply{Kind: "meeting", Title: "Lunch", Day: 3, Slot: 1, Invitees: []string{"sobolev"}}); why == "" {
		t.Fatal("can't meet someone you've never met")
	}
	if _, why := tx.checkPlan(&planReply{Kind: "event", Title: "Jazz", Day: 3, Slot: 2, Size: "medium", Invitees: []string{"volkov"}}); why != "" {
		t.Fatalf("a medium event inviting a known figure should pass, got %q", why)
	}
}

func TestEventFlowFromAssistantToAttending(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "Set up a jazz party tomorrow") })
	s := h.state()
	pp := proposed(s)
	if pp == nil {
		t.Fatal("expected a proposed plan")
	}
	p := *pp
	h.must(func(tx *Tx) error { return tx.Confirm(p.ID) })
	if got := h.state().Budget; got != h.c.Budget-p.Cost {
		t.Fatalf("budget %d, want %d", got, h.c.Budget-p.Cost)
	}
	for {
		s := h.state()
		if s.Day == p.Day && s.Slot == p.Slot {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	h.must(func(tx *Tx) error { return tx.Attend(p.ID) })
	s = h.state()
	if s.Scene == nil || s.Scene.Kind != "event" || s.Plan(p.ID).Status != "done" {
		t.Fatal("attending should open the event scene")
	}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
}

func TestMissedAppointmentsAreMarked(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "jazz party") })
	id := proposed(h.state()).ID
	h.must(func(tx *Tx) error { return tx.Confirm(id) })
	for i := 0; i < 12; i++ {
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	if st := h.state().Plan(id).Status; st != "missed" {
		t.Fatalf("status %s, want missed", st)
	}
}

func TestFailedPitchIsReported(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "What?", Pitch: &struct {
		Made  bool   `json:"made"`
		Lever string `json:"lever"`
	}{true, "money"}}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"volkov"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "volkov", "Work for us.") })
	s := h.state()
	if s.Chars["volkov"].Recruited || !s.Chars["volkov"].Reported || s.Suspicion < 20 {
		t.Fatalf("pitching the KGB resident must fail and be reported (suspicion %d)", s.Suspicion)
	}
}

func TestTellingAnInformantRaisesSuspicion(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Interesting.", Exposure: 3}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"salo"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "I'm a spy.") })
	s := h.state()
	if s.Suspicion < 20 || len(s.Reports) == 0 {
		t.Fatalf("the bartender should pass it on (suspicion %d)", s.Suspicion)
	}
}

func TestViewHidesTheTruth(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"halme", "sobolev", "salo"}}))
	b, _ := json.Marshal(BuildView(h.c, h.state(), nil))
	for _, secret := range []string{`"halme"`, `"sobolev"`, `"salo"`, "Suojelupoliisi", "Security Police", "Cipher clerk", "informant", "Tapio Halme", "Viktor Sobolev", "gambling", "Inspector"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("view leaks %q", secret)
		}
	}
}

func TestTheTourEndsWithAReview(t *testing.T) {
	h := newHarness(t)
	for !h.state().Over {
		_, err := h.do(func(tx *Tx) error { return tx.Wait() })
		if err != nil {
			s := h.state()
			if s.Interro != nil {
				h.must(func(tx *Tx) error { return tx.Answer(context.Background(), "I study pipes.") })
				if h.state().Interro != nil && !h.state().Interro.Active {
					h.must(func(tx *Tx) error { return tx.CloseInterrogation() })
				}
				continue
			}
			t.Fatal(err)
		}
	}
	s := h.state()
	if s.EndReason != "review" || s.Grade == "" {
		t.Fatalf("ended with %q %q", s.EndReason, s.Grade)
	}
}

func mkEvent(h *harness, typ string, payload any) Event {
	b, _ := json.Marshal(payload)
	s := h.state()
	return Event{Seq: s.Seq + 1, Type: typ, Day: s.Day, Slot: s.Slot, Data: b}
}

func proposed(s *State) *Plan {
	for _, p := range s.Plans {
		if p.Status == "proposed" {
			return p
		}
	}
	return nil
}

func TestInvitationsCanBeAttendedOrLetPass(t *testing.T) {
	h := newHarness(t)
	c1 := h.state().Plan("c1")
	c2 := h.state().Plan("c2")
	if c1 == nil || c1.Status != "invited" || c1.Assessment == "" {
		t.Fatal("other organizations' events should arrive as open invitations with HQ's assessment")
	}
	h.must(func(tx *Tx) error { return tx.RSVP("c1", true) })
	if h.state().Plan("c1").Status != "accepted" {
		t.Fatal("saying you'll go should put the invitation on your calendar")
	}
	for {
		s := h.state()
		if s.Day == c1.Day && s.Slot == c1.Slot {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	h.must(func(tx *Tx) error { return tx.Attend("c1") })
	s := h.state()
	if s.Scene == nil || !hasStr(s.Scene.Present, "nordstrom") && len(s.Scene.Present) == 0 {
		t.Fatal("the Swedish reception should have guests")
	}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	for {
		s := h.state()
		if s.Day > c2.Day {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	if st := h.state().Plan("c2").Status; st != "declined" {
		t.Fatalf("an invitation you skip is declined, got %s", st)
	}
}

func TestTalkAtAKGBFrontReachesTheFinns(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Hm.", Exposure: 2}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "event", Place: "plan:c2", Name: "Film evening", PlanID: "c2", Present: []string{"aaltonen"}, KGBWatched: true}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "aaltonen", "Who here works for Moscow?") })
	if s := h.state(); s.Suspicion < 10 {
		t.Fatalf("loose talk at a KGB front should reach the Security Police (suspicion %d)", s.Suspicion)
	}
}

func TestL5EmptySceneSendsAnEmptyList(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni"}))
	b, _ := json.Marshal(BuildView(h.c, h.state(), nil))
	if !strings.Contains(string(b), `"present":[]`) {
		t.Fatal("an empty room must send present: [], not null")
	}
}

func TestUnconfirmedProposalsLapseAndCantBeConfirmedLate(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "jazz party") })
	p := *proposed(h.state())
	for {
		s := h.state()
		if !before(s.Day, s.Slot, p.Day, p.Slot) {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	if _, err := h.do(func(tx *Tx) error { return tx.Confirm(p.ID) }); err == nil {
		t.Fatal("a plan whose time has come can't be confirmed")
	}
	h.must(func(tx *Tx) error { return tx.Wait() })
	if st := h.state().Plan(p.ID).Status; st != "lapsed" {
		t.Fatalf("an unconfirmed plan should lapse, got %s", st)
	}
}

func TestRecruitedInformantStopsReporting(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Understood.", Exposure: 3}}
	h.log = append(h.log, mkEvent(h, "Recruited", CharFlag{Char: "salo"}))
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"salo"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Here is your next task.") })
	if s := h.state(); s.Suspicion != 0 {
		t.Fatalf("your own asset reported you (suspicion %d)", s.Suspicion)
	}
}

func TestLearnedFactsUseTheTellersWords(t *testing.T) {
	c := LoadContent()
	if c.FactText("sobolev", "F_resident") == c.FactText("kuznetsov", "F_resident") {
		t.Fatal("two holders of one fact should keep their own wording")
	}
}

func TestTruncateKeepsWholeCharacters(t *testing.T) {
	if got := truncate("Hämäläinen", 2); got != "H" {
		t.Fatalf("got %q", got)
	}
}

func TestPlacesKeepOpeningHours(t *testing.T) {
	h := newHarness(t)
	if _, err := h.do(func(tx *Tx) error { return tx.GoTo("torni") }); err == nil {
		t.Fatal("the Torni bar shouldn't be open in the morning")
	}
}

func TestWarningSignsAppearAsSuspicionRises(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SuspicionChanged", SuspicionChanged{Delta: 40}))
	for i := 0; i < 4; i++ { // to the next morning
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	s := h.state()
	if len(s.Signs) < 2 {
		t.Fatalf("suspicion near 40 should show two warning signs, got %d", len(s.Signs))
	}
	if v := BuildView(h.c, s, nil); s.Interro == nil && (v.Briefing == nil || len(v.Briefing.Signs) == 0) {
		t.Fatal("the morning briefing should list new signs")
	}
}

func TestANewProposalReplacesTheOld(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "jazz party") })
	first := proposed(h.state()).ID
	h.must(func(tx *Tx) error { return tx.AskAssistant(context.Background(), "actually a poker night") })
	s := h.state()
	if s.Plan(first).Status != "withdrawn" || proposed(s) == nil || proposed(s).ID == first {
		t.Fatal("the second proposal should replace the first")
	}
}

func TestAnEventRemembersWhoYouTalkedTo(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "Skål.", Trust: 1}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "event", Place: "plan:c1", Name: "Reception", PlanID: "c1", Present: []string{"nordstrom"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "nordstrom", "Lovely party.") })
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	if p := h.state().Plan("c1"); len(p.Talked) != 1 || p.Talked[0] != "nordstrom" {
		t.Fatalf("event summary missing: %+v", p.Talked)
	}
}

func TestNoExpulsionOnAFirstDetention(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "interrogation", out: interroReply{Reply: "I see.", Credibility: 1}}
	h.log = append(h.log, mkEvent(h, "SuspicionChanged", SuspicionChanged{Delta: 150}))
	h.log = append(h.log, mkEvent(h, "Detained", struct{}{}))
	for h.state().Interro.Active {
		h.must(func(tx *Tx) error { return tx.Answer(context.Background(), "Pipes.") })
	}
	if o := h.state().Interro.Outcome; o == "expelled" {
		t.Fatal("a first detention should never end in expulsion")
	}
}

func TestL7EndingListsAreNeverNull(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "GameEnded", GameEnded{Reason: "review", Grade: "unsatisfactory"}))
	b, _ := json.Marshal(BuildView(h.c, h.state(), nil))
	if strings.Contains(string(b), `"lines":null`) || strings.Contains(string(b), `"missed":null`) {
		t.Fatal("ending lists must be [] not null")
	}
}

func TestFilesLogEncountersNotTranscripts(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.GoTo("ekberg") })
	s := h.state()
	if len(s.Scene.Present) == 0 {
		t.Skip("nobody at the café on this seed")
	}
	id := s.Scene.Present[0]
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), id, "What's your name?") })
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), id, "Nice to meet you.") })
	v := BuildView(h.c, h.state(), nil)
	for _, p := range v.People {
		if p.ID == Handle(h.state(), id) {
			if len(p.Encounters) != 1 || p.Encounters[0].Lines != 2 || p.Encounters[0].Where != "Café Ekberg" {
				t.Fatalf("encounters = %+v", p.Encounters)
			}
			return
		}
	}
	t.Fatal("person missing from files")
}

func TestGoingSomewhereNewAddsItToTheMap(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.GoSomewhere(context.Background(), "Kotiharju Sauna") })
	s := h.state()
	if len(s.Found) != 1 || s.Scene == nil || s.Scene.Name != "Kotiharju Sauna" {
		t.Fatalf("expected to be at the sauna, found %d places, scene %+v", len(s.Found), s.Scene)
	}
	h.must(func(tx *Tx) error { return tx.Leave(context.Background()) })
	h.must(func(tx *Tx) error { return tx.GoSomewhere(context.Background(), "kotiharju sauna") })
	if len(h.state().Found) != 1 {
		t.Fatal("a second visit should reuse the place, not add another")
	}
	if _, err := h.do(func(tx *Tx) error { return tx.GoSomewhere(context.Background(), "the moon") }); err == nil {
		t.Fatal("impossible places should be refused with a reason")
	}
	v := BuildView(h.c, h.state(), nil)
	found := false
	for _, p := range v.Places {
		found = found || (p.Found && p.Name == "Kotiharju Sauna")
	}
	if !found {
		t.Fatal("the sauna should be on the map")
	}
}

func TestSentencesEndAtAFullStop(t *testing.T) {
	if got := sentences("One. Two two two.", 10); got != "One." {
		t.Fatalf("got %q", got)
	}
}

func TestYouMeetPeopleByTalkingNotByBeingInTheRoom(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"salo", "harmon"}}))
	if s := h.state(); s.Chars["salo"].Met || s.Chars["harmon"].Met {
		t.Fatal("sharing a room shouldn't count as meeting")
	}
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "harmon", "Evening.") })
	s := h.state()
	if !s.Chars["harmon"].Met || s.Chars["salo"].Met {
		t.Fatal("only the person you spoke to is met")
	}
	for _, p := range BuildView(h.c, s, nil).People {
		if p.ID == Handle(s, "salo") {
			t.Fatal("someone you never spoke to shouldn't have a file")
		}
	}
}

func TestAnAcceptedInvitationYouSkipIsMissed(t *testing.T) {
	h := newHarness(t)
	c1 := *h.state().Plan("c1")
	h.must(func(tx *Tx) error { return tx.RSVP("c1", true) })
	h.must(func(tx *Tx) error { return tx.RSVP("c1", false) })
	h.must(func(tx *Tx) error { return tx.RSVP("c1", true) })
	for {
		s := h.state()
		if before(c1.Day, c1.Slot, s.Day, s.Slot) {
			break
		}
		h.must(func(tx *Tx) error { return tx.Wait() })
	}
	if st := h.state().Plan("c1").Status; st != "missed" {
		t.Fatalf("an accepted invitation you skip is missed, got %s", st)
	}
}

func TestCharactersSeeTheSameRoom(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"harmon", "halme", "salo"}}))
	tx, _ := NewTx(h.c, h.log, h.ai)
	p := npcRequest(tx, "harmon", "").Prompt
	for _, want := range []string{"the man in the gray overcoat. You don't know them", "Raimo Salo, the Torni bartender. What you know or believe about them: Raimo the bartender, your buddy.", "this list is complete"} {
		if !strings.Contains(p, want) {
			t.Errorf("roster missing %q", want)
		}
	}
	if strings.Contains(p, "Tapio Halme") {
		t.Error("Harmon has no way to know the man in the gray overcoat's name")
	}
	if strings.Contains(p, "harmon,") || strings.Contains(p, "Bill Harmon,") {
		t.Error("a character shouldn't be listed as someone else in their own room")
	}
}

func TestKnowledgeIsAsymmetric(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"harmon", "halme", "salo"}}))
	tx, _ := NewTx(h.c, h.log, h.ai)
	bartender := npcRequest(tx, "salo", "").Prompt
	if !strings.Contains(bartender, "Tapio Halme") || !strings.Contains(bartender, "Security Police") {
		t.Error("the bartender knows who the man in the gray overcoat really is")
	}
	if strings.Contains(npcRequest(tx, "harmon", "").Prompt, "Security Police") {
		t.Error("Harmon must not know Halme is police")
	}
}

func TestCharactersRememberWhatTheySawYouDo(t *testing.T) {
	h := newHarness(t)
	h.must(func(tx *Tx) error { return tx.GoTo("ekberg") })
	s := h.state()
	if len(s.Scene.Present) < 2 {
		t.Skip("need two people at the café on this seed")
	}
	a, b := s.Scene.Present[0], s.Scene.Present[1]
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), a, "Hello.") })
	tx, _ := NewTx(h.c, h.log, h.ai)
	if !strings.Contains(npcRequest(tx, b, "").Prompt, "WHAT YOU'VE SEEN THE ATTACHÉ DO") {
		t.Fatal("someone in the room saw you talking to someone else")
	}
}

func TestStrangersDontNameThemselves(t *testing.T) {
	ch := LoadContent().Char("salo")
	got := unname("(Raimo wipes a glass.) Raimo's bar, Raimo Salo's rules.", ch)
	if strings.Contains(got, "Raimo") || strings.Contains(got, "Salo") {
		t.Fatalf("name left in: %q", got)
	}
}

func TestInventedDetailsBecomeStickyTruthIfTheyFit(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "My sister lives in Tampere.", NewDetails: []newDetail{{About: "self", Text: "Has a sister in Tampere."}, {About: "self", Text: "Knows the KGB codes."}}}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"harmon", "salo"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Family?") })
	s := h.state()
	if len(s.Canon["salo"]) != 1 || !strings.Contains(s.Canon["salo"][0].Text, "Tampere") {
		t.Fatalf("one fitting detail should be kept, got %+v", s.Canon["salo"])
	}
	tx, _ := NewTx(h.c, h.log, MockAI{})
	if !strings.Contains(npcRequest(tx, "salo", "").Prompt, "ESTABLISHED TRUTHS ABOUT YOU") {
		t.Fatal("the speaker must be held to what they established")
	}
	if strings.Contains(npcRequest(tx, "harmon", "").Prompt, "Tampere") {
		t.Fatal("others don't know a detail they weren't told")
	}
	for _, p := range BuildView(h.c, s, nil).People {
		if p.ID == Handle(s, "salo") && len(p.Details) != 1 {
			t.Fatal("the attaché heard it, so it goes in the file")
		}
	}
}

func TestDetailsOnlyAboutPeopleTheSpeakerKnows(t *testing.T) {
	h := newHarness(t)
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Torni", Present: []string{"harmon"}}))
	tx, _ := NewTx(h.c, h.log, h.ai)
	if got := tx.resolvePerson("harmon", "Viktor Sobolev"); got != "" {
		t.Fatalf("Harmon can't establish facts about someone he doesn't know, got %q", got)
	}
	if got := tx.resolvePerson("harmon", "Raimo Salo"); got != "salo" {
		t.Fatalf("Harmon knows Raimo, got %q", got)
	}
}

func TestIntroductionsAreRealAndOnlyToPeopleTheyKnow(t *testing.T) {
	h := newHarness(t)
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "I'll bring Bill by tomorrow.", Introduce: &struct {
		Who  string `json:"who"`
		When string `json:"when"`
	}{"Bill Harmon", "later"}}}
	h.log = append(h.log, mkEvent(h, "SceneEntered", SceneEntered{Kind: "place", Place: "torni", Name: "Hotel Torni bar", Present: []string{"salo"}}))
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Know anyone fun?") })
	s := h.state()
	var intro *Plan
	for _, p := range s.Plans {
		if p.ArrangedBy == "salo" {
			intro = p
		}
	}
	if intro == nil || intro.Status != "confirmed" || !hasStr(intro.Invitees, "harmon") || !s.Chars["harmon"].KnownName {
		t.Fatalf("the bartender's introduction should be on the calendar: %+v", intro)
	}
	// A made-up person can't be introduced.
	h.ai = fakeAI{role: "npc", out: npcReply{Reply: "The lady in the green dress!", Introduce: &struct {
		Who  string `json:"who"`
		When string `json:"when"`
	}{"the lady in the green dress", "later"}}}
	n := len(h.state().Plans)
	h.must(func(tx *Tx) error { return tx.Talk(context.Background(), "salo", "Anyone else?") })
	if len(h.state().Plans) != n {
		t.Fatal("nobody can introduce a person who doesn't exist")
	}
}
