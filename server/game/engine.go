package game

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// ErrRule is a player request the rules refuse. Its message is shown to the player.
type ErrRule struct{ Msg string }

func (e ErrRule) Error() string { return e.Msg }

func rule(format string, a ...any) error { return ErrRule{fmt.Sprintf(format, a...)} }

// Tx is one command in progress. It works on a private copy of the state, so a command that
// fails halfway (an AI error, a refused rule) leaves the game untouched.
type Tx struct {
	C      *Content
	S      *State
	AI     AI
	Out    []Event
	rolls  int
	notice []string
}

func NewTx(c *Content, events []Event, ai AI) (*Tx, error) {
	s, err := Replay(c, events)
	if err != nil {
		return nil, err
	}
	return &Tx{C: c, S: s, AI: ai}, nil
}

// Notices are short engine messages for the player about what just happened.
func (t *Tx) Notices() []string { return t.notice }

func (t *Tx) emit(typ string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	e := Event{Seq: t.S.Seq + 1, Type: typ, Day: t.S.Day, Slot: t.S.Slot, Data: b}
	if err := t.S.Apply(e); err != nil {
		panic(err)
	}
	t.Out = append(t.Out, e)
}

// rand is a deterministic draw in [0,1) from the game seed, the log position and the purpose.
func (t *Tx) rand(purpose string) float64 {
	t.rolls++
	h := fnv.New64a()
	fmt.Fprintf(h, "%d|%d|%d|%s", t.S.Seed, t.S.Seq, t.rolls, purpose)
	return float64(h.Sum64()>>11) / float64(1<<53)
}

// roll records a check and returns whether it succeeded.
func (t *Tx) roll(purpose string, odds float64) bool {
	odds = math.Max(0, math.Min(1, odds))
	r := t.rand(purpose)
	ok := r < odds
	t.emit("DiceRolled", DiceRolled{Purpose: purpose, Odds: round2(odds), Roll: round2(r), Success: ok})
	return ok
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func (t *Tx) live() error {
	if !t.S.Started {
		return rule("No game.")
	}
	if t.S.Over {
		return rule("Your tour is over.")
	}
	if t.S.Interro != nil {
		return rule("You're being questioned.")
	}
	return nil
}

// ---------- starting ----------

func (t *Tx) Start(seed int64, name string) {
	name = truncate(strings.TrimSpace(name), 40)
	if name == "" {
		name = "Attaché"
	}
	t.emit("GameStarted", GameStarted{Seed: seed, Name: name, Budget: t.C.Budget, Staff: t.C.Staff})
	t.emit("CableReceived", CableReceived{Text: "WELCOME TO HELSINKI. YOUR COVER: ATTACHE, U.S. DEPARTMENT OF WATER MANAGEMENT, STUDYING FINNISH WATER PRACTICE. STATION REQUIREMENTS FOLLOW. QUARTERLY REVIEW AT END OF MARCH. GOOD HUNTING."})
	for _, e := range t.C.Circuit {
		t.emit("PlanProposed", PlanProposed{Plan: Plan{ID: e.ID, Kind: "invitation", Title: e.Title, Day: e.Day, Slot: e.Slot, Venue: e.Venue, Tags: e.Tags, Host: e.Host, Assessment: e.Assessment, Status: "invited", Size: "large"}})
	}
	t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: "Morning. I'm Peg. The ceiling's leaking again, by the way. Very on brand for the Department of Water Management.\n\nHow this works: each day has a morning, afternoon, evening and night. Going somewhere takes that part of the day; talking while you're there is free. Tell me what to set up, a party, a lunch, anything, and I'll book it. Anyone you want followed, searched, leaned on or gone, my people handle that too. We're all spies here; nobody's keeping score on morals. Invitations from other people land on the calendar, and HQ's requirements are under HQ.\n\nSo. What do you want set up?"})
}

// ---------- time ----------

// advance moves the clock one slot and runs the background ticks at the turn of each day.
func (t *Tx) advance() {
	day, slot := t.S.Day, t.S.Slot+1
	if slot > 3 {
		day, slot = day+1, 0
	}
	// Anything due in the slot we're leaving is now in the past: bookings nobody attended
	// are missed, invitations declined, and proposals never confirmed lapse.
	for _, p := range t.S.Plans {
		if !before(p.Day, p.Slot, day, slot) {
			continue
		}
		if p.Kind == "operation" && p.Status == "confirmed" {
			t.runOp(p)
			continue
		}
		switch p.Status {
		case "confirmed", "accepted":
			t.emit("PlanStatus", PlanStatus{ID: p.ID, Status: "missed"})
		case "invited":
			t.emit("PlanStatus", PlanStatus{ID: p.ID, Status: "declined"})
		case "proposed":
			t.emit("PlanStatus", PlanStatus{ID: p.ID, Status: "lapsed"})
		}
	}
	t.emit("ClockAdvanced", ClockAdvanced{Day: day, Slot: slot})
	if slot == 0 {
		t.dailyTick()
	}
}

func (t *Tx) dailyTick() {
	if t.S.Day >= t.C.Days() {
		t.endTour()
		return
	}
	// Word of mouth: what people have heard spreads along their ties.
	ids := t.charIDs()
	for _, id := range ids {
		c := t.S.Chars[id]
		if c.Rumor == 0 {
			continue
		}
		for _, tie := range t.C.Char(id).Ties {
			tc := t.S.Chars[tie]
			if tc.Rumor >= c.Rumor {
				continue
			}
			if t.roll("rumor "+id+">"+tie, 0.25*float64(c.Rumor)) {
				t.emit("RumorHeard", RumorHeard{Char: tie, Level: c.Rumor})
				if t.C.Char(tie).Informant {
					t.emit("SuspicionChanged", SuspicionChanged{Delta: 6 * c.Rumor, Report: fmt.Sprintf("Talk around town, passed on by %s, that the American water attaché is not what he seems.", t.C.Char(tie).Name)})
				}
			}
		}
	}
	t.gossip()
	// Attention fades if you lie low.
	if t.S.Suspicion > 0 {
		t.emit("SuspicionChanged", SuspicionChanged{Delta: -2})
	}
	// Warning signs: each threshold the Security Police's interest passes shows once.
	for t.S.SignsSeen < len(t.C.Signs) && t.S.Suspicion >= t.C.Signs[t.S.SignsSeen].At {
		t.emit("SignSeen", SignSeen{Text: t.C.Signs[t.S.SignsSeen].Text})
	}
	// The Security Police may decide to have a word.
	odds := float64(t.S.Suspicion-25) / 160
	if odds > 0 && t.roll("detention", odds) {
		t.detain()
	}
}

func (t *Tx) charIDs() []string {
	ids := make([]string, 0, len(t.C.Characters))
	for _, c := range t.C.Characters {
		ids = append(ids, c.ID)
	}
	return ids
}

// Wait spends the current slot at your desk.
func (t *Tx) Wait() error {
	if err := t.live(); err != nil {
		return err
	}
	if t.S.Scene != nil {
		return rule("Leave first.")
	}
	t.advance()
	return nil
}

// ---------- whereabouts ----------

// whereabouts settles where a character is in a slot. Once rolled, it never changes.
func (t *Tx) whereabouts(id string, day, slot int) string {
	k := whereKey(id, day, slot)
	if p, ok := t.S.Where[k]; ok {
		return p
	}
	if cs := t.S.Chars[id]; cs != nil && cs.Dead {
		return "" // gone for good
	}
	ch := t.C.Char(id)
	// A meeting agreed face to face comes first (#10): they're there unless held up, and
	// then they send apologies.
	for _, p := range t.S.Plans {
		if p.Place == "" || p.Day != day || p.Slot != slot || !hasStr(p.Invitees, id) || (p.Status != "confirmed" && p.Status != "done") || !p.Answers[id] {
			continue
		}
		if t.roll("keeps "+p.ID+" "+id, 0.92) {
			t.emit("WhereaboutsRolled", WhereaboutsRolled{Char: id, Day: day, Slot: slot, Place: p.Place})
			return p.Place
		}
		t.emit("PlanExcused", PlanExcused{Plan: p.ID, Char: id})
		t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: fmt.Sprintf("Message for you: %s was held up and can't make %s. Apologies, no reason given.", DisplayName(t.C, t.S, id), p.Title)})
		break
	}
	place := ""
	wd := day % 7
	r := t.rand("where " + id)
	acc := 0.0
	for _, e := range ch.Routine {
		if !hasInt(e.Slots, slot) || !hasInt(e.Days, wd) {
			continue
		}
		acc += e.P
		if r < acc {
			place = e.Place
			break
		}
	}
	t.emit("WhereaboutsRolled", WhereaboutsRolled{Char: id, Day: day, Slot: slot, Place: place})
	return place
}

// before reports whether (d1, s1) comes strictly before (d2, s2).
func before(d1, s1, d2, s2 int) bool { return d1 < d2 || (d1 == d2 && s1 < s2) }

// truncate cuts s to at most n bytes without splitting a character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func hasInt(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// GoTo takes you to one of the fixed places for the current slot.
func (t *Tx) GoTo(placeID string) error {
	if err := t.live(); err != nil {
		return err
	}
	if t.S.Scene != nil {
		return rule("Leave first.")
	}
	p := t.place(placeID)
	if p == nil {
		return rule("No such place.")
	}
	if !p.OpenAt(t.S.Slot) {
		return rule("%s is closed in the %s.", p.Name, SlotNames[t.S.Slot])
	}
	var present []string
	for _, id := range t.charIDs() {
		// Places found in play are in nobody's routine; regulars whose interests match may
		// turn up there instead of wherever they'd otherwise be.
		if !p.Fixed {
			if _, settled := t.S.Where[whereKey(id, t.S.Day, t.S.Slot)]; !settled {
				if odds := foundOdds(t.C.Char(id), p); odds > 0 && t.roll("found "+id, odds) {
					t.emit("WhereaboutsRolled", WhereaboutsRolled{Char: id, Day: t.S.Day, Slot: t.S.Slot, Place: placeID})
				}
			}
		}
		if t.whereabouts(id, t.S.Day, t.S.Slot) == placeID {
			present = append(present, id)
		}
	}
	t.emit("SceneEntered", SceneEntered{Kind: "place", Place: placeID, Name: p.Name, Desc: p.Desc, Present: present})
	// Walking in at the time of a meeting agreed for this place keeps it (#10).
	for _, pl := range t.S.Plans {
		if pl.Place == placeID && pl.Day == t.S.Day && pl.Slot == t.S.Slot && pl.Status == "confirmed" {
			var came []string
			for _, id := range pl.Invitees {
				if hasStr(present, id) {
					came = append(came, id)
				}
			}
			t.emit("PlanStatus", PlanStatus{ID: pl.ID, Status: "done", Attendees: came})
		}
	}
	return nil
}

// Attend goes to an event or meeting your assistant set up for this slot.
func (t *Tx) Attend(planID string) error {
	if err := t.live(); err != nil {
		return err
	}
	if t.S.Scene != nil {
		return rule("Leave first.")
	}
	p := t.S.Plan(planID)
	if p == nil || (p.Status != "confirmed" && p.Status != "invited" && p.Status != "accepted") {
		return rule("Nothing like that is booked.")
	}
	if p.Day != t.S.Day || p.Slot != t.S.Slot {
		return rule("That's booked for %s.", t.When(p.Day, p.Slot))
	}
	if p.Place != "" {
		return t.GoTo(p.Place) // a meeting at a real place: just go there (#10)
	}
	var present []string
	kind := "event"
	if p.Kind == "meeting" {
		kind = "meeting"
		for _, id := range p.Invitees {
			c := t.S.Chars[id]
			if c == nil || c.Dead {
				continue
			}
			odds := 0.45 + 0.12*float64(c.Trust)
			// Someone who told you to your face they'll come nearly always does (#3).
			if coming, ok := p.Answers[id]; ok {
				odds = map[bool]float64{true: 0.92, false: 0}[coming]
			}
			if _, settled := t.S.Where[whereKey(id, p.Day, p.Slot)]; !settled {
				if t.roll("accept "+id, odds) {
					t.emit("WhereaboutsRolled", WhereaboutsRolled{Char: id, Day: p.Day, Slot: p.Slot, Place: "plan:" + p.ID})
				} else {
					t.whereabouts(id, p.Day, p.Slot)
				}
			}
			if t.S.Where[whereKey(id, p.Day, p.Slot)] == "plan:"+p.ID {
				present = append(present, id)
			}
		}

	} else {
		for i := range t.C.Characters {
			ch := &t.C.Characters[i]
			if _, settled := t.S.Where[whereKey(ch.ID, p.Day, p.Slot)]; settled {
				if t.S.Where[whereKey(ch.ID, p.Day, p.Slot)] == "plan:"+p.ID {
					present = append(present, ch.ID)
				}
				continue
			}
			odds := t.attendOdds(ch, p)
			if t.S.Chars[ch.ID].Dead {
				odds = 0
			}
			if odds > 0 && t.roll("attend "+ch.ID, odds) {
				t.emit("WhereaboutsRolled", WhereaboutsRolled{Char: ch.ID, Day: p.Day, Slot: p.Slot, Place: "plan:" + p.ID})
				present = append(present, ch.ID)
			}
		}
	}
	t.emit("PlanStatus", PlanStatus{ID: p.ID, Status: "done", Attendees: present})
	// An invitee who doesn't come to a meeting sends word, unless they already told you (#3).
	if kind == "meeting" {
		for _, id := range p.Invitees {
			if hasStr(present, id) || t.C.Char(id) == nil || t.S.Chars[id].Dead {
				continue
			}
			if coming, ok := p.Answers[id]; ok && !coming {
				continue
			}
			t.emit("PlanExcused", PlanExcused{Plan: p.ID, Char: id})
			t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: fmt.Sprintf("Message for you: %s was held up and can't make %s. Apologies, no reason given. I'd take it with a grain of salt.", DisplayName(t.C, t.S, id), p.Title)})
			t.notice = append(t.notice, fmt.Sprintf("%s sent apologies; Peg has the message.", DisplayName(t.C, t.S, id)))
		}
	}
	if kind == "event" {
		t.mingle(present, p.Title, p.Tags)
	}
	desc := p.Venue
	if len(present) == 0 {
		desc += " Nobody has turned up."
	}
	watched := false
	if ce := t.C.CircuitEvent(p.ID); ce != nil {
		watched = ce.Front || ce.Soviet
	}
	t.emit("SceneEntered", SceneEntered{Kind: kind, Place: "plan:" + p.ID, Name: p.Title, Desc: desc, PlanID: p.ID, Present: present, KGBWatched: watched})
	return nil
}

// attendOdds is how likely a character is to turn up at an event you host.
func (t *Tx) attendOdds(ch *Character, p *Plan) float64 {
	c := t.S.Chars[ch.ID]
	match := 0
	for _, tag := range p.Tags {
		if hasStr(ch.Tags, tag) {
			match++
		}
	}
	if p.Illicit && hasStr(ch.Tags, "illicit") {
		match++
	}
	if len(ch.OnlyAtEvents) > 0 {
		ok := false
		for _, tag := range ch.OnlyAtEvents {
			if hasStr(p.Tags, tag) || (tag == "illicit" && p.Illicit) {
				ok = true
			}
		}
		if !ok {
			return 0
		}
	}
	odds := 0.0
	if ce := t.C.CircuitEvent(p.ID); ce != nil && p.Kind == "invitation" {
		if r, ok := ce.Regulars[ch.ID]; ok {
			return r
		}
		if len(ch.OnlyAtEvents) > 0 || match == 0 {
			return 0
		}
		return 0.1 * float64(match)
	}
	if hasStr(p.Invitees, ch.ID) {
		odds = 0.45 + 0.1*float64(c.Trust)
		if coming, ok := p.Answers[ch.ID]; ok {
			if !coming {
				return 0
			}
			odds = math.Max(odds, 0.85)
		}
	} else if match > 0 && (!p.Discreet || hasStr(ch.Tags, "illicit") || hasStr(ch.Tags, "poker")) {
		odds = 0.15 + 0.15*float64(match)
	}
	if ch.Supo && (p.Illicit || p.Discreet) {
		odds = math.Max(odds, 0.2+float64(t.S.Suspicion)/100)
	}
	switch p.Size {
	case "small":
		odds *= 0.7
	case "large":
		odds *= 1.3
	}
	// People who were told you're a spy keep their distance, unless they're the police.
	if c.Reported && !ch.Supo {
		odds *= 0.3
	}
	return math.Min(odds, 0.95)
}

func hasStr(xs []string, x string) bool { return contains(xs, x) }

// Leave ends the scene and moves on to the next slot.
func (t *Tx) Leave(ctx context.Context) error {
	if err := t.live(); err != nil {
		return err
	}
	if t.S.Scene == nil {
		return rule("You're at your desk.")
	}
	talked := []string{}
	for id := range t.S.Scene.Talked {
		talked = append(talked, id)
	}
	sort.Strings(talked)
	for _, id := range talked {
		t.summarize(ctx, id)
	}
	if sc := t.S.Scene; sc.PlanID != "" {
		t.emit("SceneSummary", SceneSummary{PlanID: sc.PlanID, Talked: talked, Learned: append([]string{}, sc.Learned...)})
	}
	t.emit("SceneLeft", struct{}{})
	t.advance()
	return nil
}

// ---------- assistant ----------

// AskAssistant sends a message to Peg. She may propose a plan; the engine checks it.
func (t *Tx) AskAssistant(ctx context.Context, text string) error {
	if err := t.live(); err != nil {
		return err
	}
	text = truncate(strings.TrimSpace(text), 1200)
	if text == "" {
		return rule("Say something.")
	}
	t.emit("AssistantSaid", AssistantSaid{Speaker: "you", Text: text})
	out, err := t.AI.Call(ctx, assistantRequest(t))
	if err != nil {
		return err
	}
	var r assistantReply
	if err := json.Unmarshal(out, &r); err != nil {
		return fmt.Errorf("assistant reply: %w", err)
	}
	reply := strings.TrimSpace(r.Reply)
	if r.Plan != nil {
		pl, why := t.checkPlan(r.Plan)
		if why != "" {
			reply += "\n\n(" + why + ")"
		} else {
			// A new proposal replaces any unconfirmed one ("make it Friday instead").
			for _, q := range t.S.Plans {
				if q.Status == "proposed" && q.Place == "" { // Peg's own, not meetings offered in person
					t.emit("PlanStatus", PlanStatus{ID: q.ID, Status: "withdrawn"})
				}
			}
			t.emit("PlanProposed", PlanProposed{Plan: pl})
		}
	}
	if reply == "" {
		reply = "Right."
	}
	t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: reply})
	return nil
}

var sizeStaff = map[string]int{"small": 0, "medium": 1, "large": 2}
var sizeCost = map[string]int{"small": 150, "medium": 500, "large": 1400}

// checkPlan turns the assistant's proposal into a plan the rules allow, or says why not.
func (t *Tx) checkPlan(r *planReply) (Plan, string) {
	p := Plan{Kind: r.Kind, Title: strings.TrimSpace(r.Title), Day: r.Day, Slot: r.Slot, Venue: strings.TrimSpace(r.Venue), Size: r.Size, Discreet: r.Discreet, Illicit: r.Illicit, Status: "proposed"}
	if p.Kind == "operation" {
		return t.checkOp(r, p)
	}
	if p.Kind != "meeting" {
		p.Kind = "event"
	}
	if p.Title == "" {
		p.Title = "Untitled"
	}
	if _, ok := sizeStaff[p.Size]; !ok {
		p.Size = "medium"
	}
	if p.Kind == "meeting" {
		p.Size = "small"
	}
	for _, tag := range r.Tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag != "" && len(p.Tags) < 6 {
			p.Tags = append(p.Tags, tag)
		}
	}
	for _, id := range r.Invitees {
		if real := CharByHandle(t.C, t.S, id); real != "" {
			id = real
		}
		c := t.S.Chars[id]
		if c == nil {
			continue
		}
		if c.Dead {
			return p, fmt.Sprintf("%s is dead.", DisplayName(t.C, t.S, id))
		}
		if !c.Met && !c.KnownName {
			return p, "Peg can only invite people you've met or have a file on."
		}
		if !c.KnownName && p.Kind == "meeting" {
			return p, "Peg needs a name to set up a meeting. You only know them by sight."
		}
		p.Invitees = append(p.Invitees, id)
	}
	if p.Kind == "meeting" && len(p.Invitees) == 0 {
		return p, "A meeting needs someone to meet."
	}
	if !before(t.S.Day, t.S.Slot, p.Day, p.Slot) {
		return p, "That time has already passed, or it's now. Pick a later slot."
	}
	if p.Day >= t.C.Days() {
		return p, "That's after your quarterly review."
	}
	if p.Slot < 0 || p.Slot > 3 {
		return p, "Pick morning, afternoon, evening or night."
	}
	for _, q := range t.S.Plans {
		if q.Status == "confirmed" && q.Kind != "invitation" && q.Day == p.Day && q.Slot == p.Slot {
			return p, fmt.Sprintf("You already have %q then.", q.Title)
		}
	}
	need := sizeStaff[p.Size]
	if p.Illicit {
		need++
	}
	if need > t.S.Staff {
		return p, fmt.Sprintf("Not enough staff: that needs %d people and you have %d. A good review would bring more.", need, t.S.Staff)
	}
	p.Cost = r.Cost
	if min := sizeCost[p.Size]; p.Kind == "event" && p.Cost < min {
		p.Cost = min
	}
	if p.Kind == "meeting" && p.Cost < 40 {
		p.Cost = 40
	}
	if p.Cost > t.S.Budget {
		return p, fmt.Sprintf("That costs about $%d and you have $%d left.", p.Cost, t.S.Budget)
	}
	p.ID = fmt.Sprintf("p%d", len(t.S.Plans)+1)
	return p, ""
}

// Confirm books a proposed plan and pays for it.
func (t *Tx) Confirm(id string) error {
	if err := t.live(); err != nil {
		return err
	}
	p := t.S.Plan(id)
	if p == nil || p.Status != "proposed" {
		return rule("Nothing to confirm.")
	}
	if !before(t.S.Day, t.S.Slot, p.Day, p.Slot) {
		return rule("That time has come and gone. Ask Peg for another slot.")
	}
	if p.Cost > t.S.Budget {
		return rule("Not enough money left.")
	}
	t.emit("PlanStatus", PlanStatus{ID: id, Status: "confirmed"})
	t.emit("BudgetChanged", BudgetChanged{Delta: -p.Cost, Reason: p.Title})
	if p.Kind == "operation" {
		// The risk comes when it runs, not when it's paid for.
		t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: fmt.Sprintf("Done. My people are on it: %s, %s. $%d, in cash, from a drawer that doesn't exist.", p.Title, t.When(p.Day, p.Slot), p.Cost)})
		return nil
	}
	switch {
	case p.Illicit:
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 12, Report: fmt.Sprintf("The American water attaché is organizing something off the books: %s.", p.Title)})
	case p.Discreet:
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 4})
	}
	if p.Place != "" {
		t.notice = append(t.notice, fmt.Sprintf("On your calendar: %s, %s.", p.Title, t.When(p.Day, p.Slot)))
		return nil // agreed face to face; nothing for Peg to book
	}
	t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: fmt.Sprintf("Booked: %s, %s. $%d out of the budget.", p.Title, t.When(p.Day, p.Slot), p.Cost)})
	return nil
}

func (t *Tx) Cancel(id string) error {
	if err := t.live(); err != nil {
		return err
	}
	p := t.S.Plan(id)
	if p == nil || (p.Status != "proposed" && p.Status != "confirmed") {
		return rule("Nothing to cancel.")
	}
	if p.Status == "confirmed" {
		refund := p.Cost / 2
		t.emit("BudgetChanged", BudgetChanged{Delta: refund, Reason: "cancelled " + p.Title})
	}
	t.emit("PlanStatus", PlanStatus{ID: id, Status: "cancelled"})
	return nil
}

// When formats a slot for people: "Tuesday 4 January, evening".
func (t *Tx) When(day, slot int) string { return When(t.C, day, slot) }

func When(c *Content, day, slot int) string {
	return DateLabel(c, day) + ", " + SlotNames[slot]
}

// DateLabel formats a game day: "Tuesday 4 January".
func DateLabel(c *Content, day int) string {
	d := c.Date(day)
	return fmt.Sprintf("%s %d %s", d.Weekday(), d.Day(), d.Month())
}

// ---------- notes ----------

func (t *Tx) Note(id, text string) error {
	if !t.S.Started || t.S.Chars[id] == nil {
		return rule("No such file.")
	}
	text = truncate(strings.TrimSpace(text), 600)
	if text == "" {
		return rule("Empty note.")
	}
	t.emit("NoteAdded", NoteAdded{Char: id, Text: text})
	return nil
}

// ---------- the end ----------

// endTour runs the quarterly review.
func (t *Tx) endTour() {
	score, _ := Score(t.C, t.S)
	grade := "unsatisfactory"
	switch {
	case score >= 90:
		grade = "outstanding"
	case score >= 45:
		grade = "satisfactory"
	}
	reason := map[string]string{
		"outstanding":    "Langley is delighted. More money and more people are on the way for next quarter.",
		"satisfactory":   "HQ is satisfied. Keep going; next quarter they'll expect more.",
		"unsatisfactory": "HQ is unhappy. This is a formal warning: another quarter like this and you're recalled to Washington.",
	}[grade]
	t.emit("CableReceived", CableReceived{Text: "QUARTERLY REVIEW: " + strings.ToUpper(grade) + ". " + strings.ToUpper(reason)})
	t.emit("GameEnded", GameEnded{Reason: "review", Score: score, Grade: grade})
}

// Score counts what HQ values: intelligence against its lists, assets recruited, losses.
func Score(c *Content, s *State) (int, []string) {
	total := 0
	lines := []string{} // never null in the view (L7)
	for f := range s.Disclosed {
		if v, req := c.FactValue(f); v > 0 {
			total += v
			lines = append(lines, fmt.Sprintf("%s: +%d", req, v))
		}
	}
	for _, ch := range c.Characters {
		cs := s.Chars[ch.ID]
		if cs.Recruited {
			total += 15
			lines = append(lines, fmt.Sprintf("asset %s: +15", ch.Name))
		}
		if cs.Reported {
			total -= 10
			lines = append(lines, fmt.Sprintf("blown pitch to %s: -10", ch.Name))
		}
	}
	sort.Strings(lines)
	return total, lines
}

// place finds a fixed place or one the player found in play.
func (t *Tx) place(id string) *Place {
	if p := t.C.Place(id); p != nil {
		if p.Fixed {
			return p
		}
		return nil
	}
	for _, p := range t.S.Found {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func foundOdds(ch *Character, p *Place) float64 {
	match := 0
	for _, tag := range p.Tags {
		if hasStr(ch.Tags, tag) || hasStr(ch.OnlyAtEvents, tag) {
			match++
		}
	}
	if match == 0 {
		return 0
	}
	return math.Min(0.1*float64(match), 0.3)
}

const maxFound = 30

// GoSomewhere takes the attaché to a place they name: a sauna, a market, a church, anywhere
// plausible in Helsinki in 1977. The first visit asks the AI what the place is like, then the
// engine records it as a place on the player's map.
func (t *Tx) GoSomewhere(ctx context.Context, text string) error {
	if err := t.live(); err != nil {
		return err
	}
	if t.S.Scene != nil {
		return rule("Leave first.")
	}
	text = truncate(strings.TrimSpace(text), 200)
	if text == "" {
		return rule("Where to?")
	}
	for _, p := range append(append([]*Place{}, placesPtr(t.C)...), t.S.Found...) {
		if (p.Fixed || strings.HasPrefix(p.ID, "x")) && strings.EqualFold(p.Name, text) {
			return t.GoTo(p.ID)
		}
	}
	if len(t.S.Found) >= maxFound {
		return rule("Your map is full. Pick somewhere you've been.")
	}
	out, err := t.AI.Call(ctx, placeRequest(t, text))
	if err != nil {
		return err
	}
	var r placeReply
	if err := json.Unmarshal(out, &r); err != nil {
		return fmt.Errorf("place reply: %w", err)
	}
	if !r.Exists || strings.TrimSpace(r.Name) == "" {
		why := strings.TrimSpace(r.Reason)
		if why == "" {
			why = "You can't find any such place in Helsinki."
		}
		return ErrRule{why}
	}
	for _, p := range t.S.Found {
		if strings.EqualFold(p.Name, r.Name) {
			return t.GoTo(p.ID)
		}
	}
	var open []int
	for _, sl := range r.Open {
		if sl >= 0 && sl <= 3 && !hasInt(open, sl) {
			open = append(open, sl)
		}
	}
	var tags []string
	for _, tag := range r.Tags {
		if tag = strings.ToLower(strings.TrimSpace(tag)); tag != "" && len(tags) < 6 {
			tags = append(tags, tag)
		}
	}
	p := Place{ID: fmt.Sprintf("x%d", len(t.S.Found)+1), Name: truncate(strings.TrimSpace(r.Name), 60), Desc: sentences(strings.TrimSpace(r.Desc), 500), Open: open, Tags: tags}
	t.emit("PlaceFound", PlaceFound{Place: p})
	if !p.OpenAt(t.S.Slot) {
		t.notice = append(t.notice, fmt.Sprintf("%s is on your map now, but it's closed in the %s.", p.Name, SlotNames[t.S.Slot]))
		return nil
	}
	return t.GoTo(p.ID)
}

// sentences trims text to at most n bytes, ending at the last full sentence that fits.
func sentences(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := truncate(s, n)
	if i := strings.LastIndexAny(cut, ".!?"); i > 0 {
		return cut[:i+1]
	}
	return cut
}

func placesPtr(c *Content) []*Place {
	out := make([]*Place, len(c.Places))
	for i := range c.Places {
		out[i] = &c.Places[i]
	}
	return out
}

// RSVP puts an invitation on your calendar (going=true) or takes it off again. Your calendar
// holds only what you've committed to; open invitations live in their own list.
func (t *Tx) RSVP(id string, going bool) error {
	if err := t.live(); err != nil {
		return err
	}
	p := t.S.Plan(id)
	if p == nil || p.Kind != "invitation" {
		return rule("No such invitation.")
	}
	if !before(t.S.Day, t.S.Slot, p.Day, p.Slot) && !(p.Day == t.S.Day && p.Slot == t.S.Slot) {
		return rule("That's over.")
	}
	switch {
	case going && p.Status == "invited":
		t.emit("PlanStatus", PlanStatus{ID: id, Status: "accepted"})
	case !going && p.Status == "accepted":
		t.emit("PlanStatus", PlanStatus{ID: id, Status: "invited"})
	default:
		return rule("Nothing to change.")
	}
	return nil
}
