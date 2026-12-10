package game

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Talk says something to a character in the current scene.
func (t *Tx) Talk(ctx context.Context, id, text string) error {
	if err := t.live(); err != nil {
		return err
	}
	sc := t.S.Scene
	if sc == nil || !hasStr(sc.Present, id) {
		return rule("They aren't here.")
	}
	text = truncate(strings.TrimSpace(text), 1200)
	if text == "" {
		return rule("Say something.")
	}
	t.emit("LineSpoken", LineSpoken{Char: id, Speaker: "you", Text: text})

	r, err := t.callNPC(ctx, id, "")
	if err != nil {
		return err
	}
	// A recruitment pitch: the engine decides, then the character reacts to the outcome.
	if r.Pitch != nil && r.Pitch.Made && !t.S.Chars[id].Recruited {
		return t.pitch(ctx, id, r.Pitch.Lever)
	}
	t.applyReply(ctx, id, r)
	return nil
}

// arrange turns a meeting a character agreed to in conversation into a confirmed plan on
// the attaché's calendar, with the character committed to it (#10). The engine checks the
// place is real and open then, and the time is ahead; otherwise nothing is booked.
func (t *Tx) arrange(id, reply, placeName, dayLabel, part string) {
	var place *Place
	for _, p := range allPlaces(t) {
		if strings.EqualFold(p.Name, strings.TrimSpace(placeName)) {
			place = p
		}
	}
	day := -1
	for i, l := range daysAhead(t) {
		if strings.EqualFold(strings.TrimSpace(dayLabel), l) || strings.HasPrefix(l, strings.TrimSpace(dayLabel)+" ") {
			day = t.S.Day + i
		}
	}
	slot := -1
	for i, n := range SlotNames {
		if strings.EqualFold(n, strings.TrimSpace(part)) {
			slot = i
		}
	}
	if place == nil || day < 0 || slot < 0 || !place.OpenAt(slot) || !before(t.S.Day, t.S.Slot, day, slot) {
		return
	}
	// The reply itself has to name the time (#23): an arrangement filled in from a habit or
	// an old plan, in a reply about something else, books nothing.
	low := strings.ToLower(reply)
	when := []string{strings.ToLower(t.C.Date(day).Weekday().String()), strings.ToLower(SlotNames[slot])}
	switch day - t.S.Day {
	case 0:
		when = append(when, "today", "tonight", "this ")
	case 1:
		when = append(when, "tomorrow")
	}
	named := false
	for _, w := range when {
		named = named || strings.Contains(low, w)
	}
	if !named {
		return
	}
	for _, p := range t.S.Plans {
		if p.Day == day && p.Slot == slot && hasStr(p.Invitees, id) && (p.Status == "confirmed" || p.Status == "proposed") {
			return // already on the calendar
		}
	}
	pl := Plan{
		ID: fmt.Sprintf("p%d", len(t.S.Plans)+1), Kind: "meeting",
		Title: "Meeting with " + DisplayName(t.C, t.S, id) + " at " + place.Name,
		Day:   day, Slot: slot, Venue: place.Name, Place: place.ID,
		Invitees: []string{id}, Size: "small", Status: "proposed", Tags: []string{},
	}
	// Offered, not booked (#23): it goes on the calendar only when the attaché confirms.
	t.emit("PlanProposed", PlanProposed{Plan: pl})
	t.emit("PlanAnswered", PlanAnswered{Plan: pl.ID, Char: id, Coming: true})
}

// callNPC asks for a character's reply. If the reply places someone in the room who isn't
// there, it's recorded (GhostFlagged) so it can be counted; the root causes are fixed in the
// prompt (L13), so this is an alarm, not a retry.
func (t *Tx) callNPC(ctx context.Context, id, pitchOutcome string) (npcReply, error) {
	var r npcReply
	out, err := t.AI.Call(ctx, npcRequest(t, id, pitchOutcome))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return r, fmt.Errorf("npc reply: %w", err)
	}
	if ghosts := t.ghosts(id, r); len(ghosts) > 0 {
		t.emit("GhostFlagged", GhostFlagged{Char: id, Ghosts: ghosts, Draft: truncate(r.Reply, 600)})
	}
	return r, nil
}

// ghosts are people a reply places in the room who aren't there.
func (t *Tx) ghosts(id string, r npcReply) []string {
	sc := t.S.Scene
	if sc == nil {
		return nil
	}
	var out []string
	for _, ref := range r.HereNow {
		for _, who := range t.refersTo(ref, id) {
			if !hasStr(sc.Present, who) && !hasStr(out, who) {
				out = append(out, who)
			}
		}
	}
	return out
}

// refersTo finds the characters a name or description points to, whether or not the speaker
// knows them: someone imagined into the room is still someone.
func (t *Tx) refersTo(ref, speaker string) []string {
	out := t.mentions(ref, speaker)
	low := strings.ToLower(ref)
	for _, ch := range t.C.Characters {
		if ch.ID != speaker && !hasStr(out, ch.ID) && strings.Contains(low, strings.ToLower(strings.TrimPrefix(ch.Descriptor, "the "))) {
			out = append(out, ch.ID)
		}
	}
	return out
}

// applyReply turns a character's structured reply into events. Anything the engine didn't
// authorize (facts they don't hold or haven't earned, oversized trust swings) is dropped.
func (t *Tx) applyReply(ctx context.Context, id string, r npcReply) {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	reply := strings.TrimSpace(r.Reply)
	if !cs.KnownName && !r.ToldName {
		reply = unname(reply, ch)
	}
	if reply == "" {
		reply = "..."
	}
	t.emit("LineSpoken", LineSpoken{Char: id, Speaker: "them", Text: reply})
	if r.ToldName && !cs.KnownName {
		t.emit("NameLearned", CharFlag{Char: id})
		t.notice = append(t.notice, fmt.Sprintf("You now know them as %s.", ch.Name))
	}
	allowed := map[string]bool{}
	for _, f := range authorizedFacts(t, id) {
		allowed[f.ID] = true
	}
	for _, f := range r.Facts {
		if allowed[f] && !hasStr(cs.Learned, f) {
			t.emit("FactDisclosed", FactDisclosed{Char: id, Fact: f})
			if v, req := t.C.FactValue(f); v > 0 {
				t.notice = append(t.notice, fmt.Sprintf("Reportable intelligence (%s).", req))
			} else {
				t.notice = append(t.notice, "Noted in their file.")
			}
		}
	}
	t.establish(ctx, id, r.NewDetails)
	if r.Introduce != nil {
		t.introduce(id, r.Introduce.Who)
	}
	for _, c := range r.Claims {
		if strings.TrimSpace(c.Text) != "" && len(cs.Claims) < 40 {
			t.emit("ClaimMade", ClaimMade{Char: id, Claim: Claim{Topic: c.Topic, Text: c.Text, True: c.True}})
		}
	}
	// A meeting fixed face to face becomes a real appointment (#10).
	if r.Arrange != nil {
		t.arrange(id, r.Reply, r.Arrange.Place, r.Arrange.Day, r.Arrange.Part)
	}
	// What they said about coming to the attaché's plans becomes a commitment (#3).
	codes := upcomingFor(t, id)
	for _, a := range r.Appointments {
		for _, pc := range codes {
			if strings.EqualFold(strings.TrimSpace(a.Plan), pc.code) {
				if prev, ok := pc.plan.Answers[id]; !ok || prev != a.Coming {
					t.emit("PlanAnswered", PlanAnswered{Plan: pc.plan.ID, Char: id, Coming: a.Coming})
				}
			}
		}
	}
	// Trust moves at most one step either way per line, and rises at most one step per scene.
	d := clamp(r.Trust, -1, 1)
	if d > 0 && t.S.Scene != nil && t.S.Scene.Gained[id] >= 1 {
		d = 0
	}
	if d != 0 {
		t.emit("TrustChanged", TrustChanged{Char: id, Delta: d})
	}
	t.expose(id, clamp(r.Exposure, 0, 3))
	if s := clamp(r.CoverSlip, 0, 2); s > 0 {
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 3 * s, Report: fmt.Sprintf("The American 'water attaché' seemed to know nothing about water when %s asked him.", ch.Name)})
	}
	if a := aside(t, id, d, clamp(r.Exposure, 0, 3), clamp(r.CoverSlip, 0, 2)); a != "" {
		t.emit("LineSpoken", LineSpoken{Char: id, Speaker: "aside", Text: a})
	}
}

// aside is a short in-world note after a line that mattered (#7), so the player can learn
// which lines land and which are dangerous, without seeing any numbers. The engine writes it
// from what it scored, so it can't contradict the game.
func aside(t *Tx, id string, trust, exposure, slip int) string {
	ch := t.C.Char(id)
	he := "He"
	if g, _ := ch.Look["gender"].(string); g == "f" {
		he = "She"
	}
	var out []string
	switch exposure {
	case 3:
		out = append(out, "That was a great deal to say out loud. "+he+" will remember it, and may repeat it.")
	case 2:
		out = append(out, he+" went still for a moment and studied you.")
	}
	// exposure 1 ("oddly pointed questions") gets no aside: asking a waitress about her
	// regulars shouldn't read as dangerous, or the hint stops meaning anything (#17).
	switch slip {
	case 2:
		out = append(out, "Your cover story felt thin just then.")
	case 1:
		out = append(out, "You sounded vague about water.")
	}
	switch {
	case trust > 0:
		out = append(out, he+" seems to be warming to you.")
	case trust < 0:
		out = append(out, he+" cooled noticeably.")
	}
	return strings.Join(out, " ")
}

// expose handles the attaché saying too much. Informants pass it to the Security Police at
// once; anyone else may spread it by word of mouth.
func (t *Tx) expose(id string, level int) {
	if level == 0 {
		return
	}
	ch, cs := t.C.Char(id), t.S.Chars[id]
	// An informant you've recruited reports to you now, not to the police.
	if ch.Informant && !cs.Recruited {
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 8 * level, Report: fmt.Sprintf("%s reports the American water attaché said things a water engineer has no business saying.", ch.Name)})
	}
	// At a KGB front or a Soviet function, the KGB notes everything, and feeds the useful
	// parts to the Finns to make trouble for an American.
	if t.S.Scene != nil && t.S.Scene.KGBWatched {
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 5 * level, Report: fmt.Sprintf("Soviet contacts let it be known that at %s the American water attaché was asking about matters far from water.", t.S.Scene.Name)})
	}
	if level > cs.Rumor && !cs.Recruited {
		t.emit("RumorHeard", RumorHeard{Char: id, Level: level})
	}
}

// pitch resolves a recruitment attempt.
func (t *Tx) pitch(ctx context.Context, id, lever string) error {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	odds := []float64{0.02, 0.06, 0.15, 0.35, 0.6, 0.8}[cs.Trust]
	lever = strings.ToLower(lever)
	if lever != "" && lever == ch.Lever {
		odds += 0.2
	}
	// Compromising material from an operation makes pressure work on almost anyone.
	if cs.Leverage && (lever == "pressure" || lever == "blackmail") {
		odds = max(odds, 0.75)
	}
	if ch.KGB || ch.Supo || ch.Lever == "none" {
		odds = 0
	}
	ok := t.roll("pitch "+id, odds)
	outcome := "REFUSE. They are alarmed or offended and turn the attaché down; they may well report this."
	if ok {
		outcome = "ACCEPT. They agree, nervously or eagerly as fits them, to help the attaché secretly from now on."
	}
	r, err := t.callNPC(ctx, id, outcome)
	if err != nil {
		return err
	}
	r.Pitch = nil
	if ok {
		t.emit("Recruited", CharFlag{Char: id})
		t.notice = append(t.notice, fmt.Sprintf("%s is now your asset.", displayName(t, id)))
		r.Exposure = 0
		if r.Trust < 0 {
			r.Trust = 0
		}
	} else {
		r.Trust = -1
		if r.Exposure < 3 {
			r.Exposure = 3
		}
		t.notice = append(t.notice, "The pitch failed.")
	}
	t.applyReply(ctx, id, r)
	if !ok {
		t.emit("Reported", CharFlag{Char: id})
		if !ch.Informant {
			t.emit("SuspicionChanged", SuspicionChanged{Delta: 15, Report: fmt.Sprintf("%s says the American water attaché tried to recruit them.", ch.Name)})
		}
		if ch.KGB {
			t.emit("SuspicionChanged", SuspicionChanged{Delta: 10, Report: "A Soviet official complains, through channels, that the American water attaché is a spy."})
		}
	}
	return nil
}

// summarize folds older lines of a conversation into a short memory, so context stays small.
func (t *Tx) summarize(ctx context.Context, id string) {
	cs := t.S.Chars[id]
	if len(cs.Lines)-cs.SummaryUpto < 16 {
		return
	}
	upto := len(cs.Lines) - 6
	out, err := t.AI.Call(ctx, summaryRequest(t, id, upto))
	if err != nil {
		return // a missing summary only costs context; never block leaving a scene
	}
	var r struct {
		Summary string `json:"summary"`
	}
	if json.Unmarshal(out, &r) == nil && strings.TrimSpace(r.Summary) != "" {
		t.emit("SummaryWritten", SummaryWritten{Char: id, Text: strings.TrimSpace(r.Summary), Upto: upto})
	}
}

// ---------- detention and interrogation ----------

func (t *Tx) detain() {
	t.emit("Detained", struct{}{})
	t.emit("InterroLine", InterroLine{Speaker: "narrator", Text: "Two men in raincoats are waiting by your car. They are polite and firm. Twenty minutes later you are in a bare room on Ratakatu, headquarters of the Security Police. A man comes in, sits down, and folds his hands."})
	t.emit("InterroLine", InterroLine{Speaker: "Inspector", Text: "Thank you for coming. This is only a conversation. Tell me, what exactly does the Department of Water Management do in Helsinki?"})
}

const interroQuestions = 4

// Answer replies to the Security Police.
func (t *Tx) Answer(ctx context.Context, text string) error {
	if t.S.Interro == nil || !t.S.Interro.Active {
		return rule("Nobody is asking you anything.")
	}
	text = truncate(strings.TrimSpace(text), 1200)
	if text == "" {
		return rule("Silence won't help.")
	}
	t.emit("InterroLine", InterroLine{Speaker: "you", Text: text})
	final := t.S.Interro.Answers >= interroQuestions
	out, err := t.AI.Call(ctx, interroRequest(t, final))
	if err != nil {
		return err
	}
	var r interroReply
	if err := json.Unmarshal(out, &r); err != nil {
		return fmt.Errorf("interrogation reply: %w", err)
	}
	if !final {
		t.emit("InterroLine", InterroLine{Speaker: "Inspector", Text: strings.TrimSpace(r.Reply)})
		return nil
	}
	cred := clamp(r.Credibility, 1, 5)
	// How it ends depends on how well you held up and how much they already have.
	odds := 0.25 + 0.15*float64(cred) - float64(t.S.Suspicion)/200
	free := t.roll("interrogation", odds)
	outcome := "released"
	switch {
	case free:
		outcome = "released"
	case t.S.Detentions >= 2 && t.S.Suspicion >= 60 && cred <= 2:
		// Finland doesn't expel a diplomat after one conversation; a second bad one is different.
		outcome = "expelled"
	default:
		outcome = "watched"
	}
	closing := strings.TrimSpace(r.Reply)
	t.emit("InterroLine", InterroLine{Speaker: "Inspector", Text: closing})
	t.emit("InterroEnded", InterroEnded{Outcome: outcome})
	switch outcome {
	case "released":
		t.emit("SuspicionChanged", SuspicionChanged{Delta: -20})
		t.emit("InterroLine", InterroLine{Speaker: "narrator", Text: "They drive you back with apologies for the misunderstanding."})
	case "watched":
		t.emit("SuspicionChanged", SuspicionChanged{Delta: -8})
		t.emit("InterroLine", InterroLine{Speaker: "narrator", Text: "They let you go. On the way home, the same gray Saab stays three cars behind you."})
	case "expelled":
		t.emit("InterroLine", InterroLine{Speaker: "narrator", Text: "Two days later the Foreign Ministry declares you persona non grata. Your diplomatic passport spares you a cell. Your assets have no such protection."})
		score, _ := Score(t.C, t.S)
		t.emit("CableReceived", CableReceived{Text: "YOU HAVE BEEN DECLARED PERSONA NON GRATA. RETURN TO WASHINGTON IMMEDIATELY."})
		t.emit("GameEnded", GameEnded{Reason: "expelled", Score: score, Grade: "expelled"})
	}
	return nil
}

// CloseInterrogation returns you to your desk once you've read how it ended.
func (t *Tx) CloseInterrogation() error {
	if t.S.Interro == nil || t.S.Interro.Active {
		return rule("Not yet.")
	}
	t.emit("InterroClosed", struct{}{})
	return nil
}

func displayName(t *Tx, id string) string { return DisplayName(t.C, t.S, id) }

func DisplayName(c *Content, s *State, id string) string {
	ch := c.Char(id)
	if s.Chars[id].KnownName {
		return ch.Name
	}
	return ch.Descriptor
}

// unname takes a character's own name out of their reply until the attaché has learned it
// (L2): models write "(Raimo wipes a glass)" even when told not to.
func unname(reply string, ch *Character) string {
	subj, poss := "he", "his"
	if g, _ := ch.Look["gender"].(string); g == "f" {
		subj, poss = "she", "her"
	}
	Subj := strings.ToUpper(subj[:1]) + subj[1:]
	for _, n := range append([]string{ch.Name}, strings.Fields(ch.Name)...) {
		if len(n) < 3 {
			continue
		}
		q := regexp.QuoteMeta(n)
		reply = regexp.MustCompile(`\b`+q+`'s\b`).ReplaceAllString(reply, poss)
		// Sentence or stage-direction start: capitalized pronoun; anywhere else: lower case.
		reply = regexp.MustCompile(`(^|[.!?(]\s*)`+q+`\b`).ReplaceAllString(reply, "${1}"+Subj)
		reply = regexp.MustCompile(`\b`+q+`\b`).ReplaceAllString(reply, subj)
	}
	return reply
}

const maxCanon = 30

// establish turns details a character just invented into permanent truth, if the canon keeper
// agrees they fit. The speaker and the attaché (who heard it) know them; nobody else does.
func (t *Tx) establish(ctx context.Context, speaker string, nd []newDetail) {
	byAbout := map[string][]string{}
	for i, d := range nd {
		if i >= 2 {
			break
		}
		text := truncate(strings.TrimSpace(d.Text), 240)
		about := t.resolvePerson(speaker, d.About)
		if text == "" || about == "" || len(t.S.Canon[about]) >= maxCanon {
			continue
		}
		byAbout[about] = append(byAbout[about], text)
	}
	abouts := make([]string, 0, len(byAbout))
	for a := range byAbout {
		abouts = append(abouts, a)
	}
	sort.Strings(abouts)
	for _, about := range abouts {
		proposed := byAbout[about]
		out, err := t.AI.Call(ctx, canonRequest(t, about, proposed))
		if err != nil {
			continue // an unchecked detail simply isn't kept
		}
		var r canonReply
		if json.Unmarshal(out, &r) != nil {
			continue
		}
		for _, d := range r.Decisions {
			if !d.Accept || d.Index < 0 || d.Index >= len(proposed) {
				continue
			}
			text := truncate(strings.TrimSpace(d.Text), 240)
			if text == "" {
				text = proposed[d.Index]
			}
			t.emit("DetailEstablished", DetailEstablished{About: about, Text: text, Source: speaker, Told: true})
		}
	}
}

// resolvePerson maps how a speaker referred to someone ("self", a name, a descriptor) to a
// character, but only someone the speaker can see or knows about.
func (t *Tx) resolvePerson(speaker, ref string) string {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if ref == "" || ref == "self" || ref == "me" || ref == "myself" {
		return speaker
	}
	for _, ch := range t.C.Characters {
		if ch.ID == speaker {
			continue
		}
		visible := t.S.Scene != nil && hasStr(t.S.Scene.Present, ch.ID)
		if !visible && t.knows(speaker, ch.ID) == nil {
			continue
		}
		name := strings.ToLower(ch.Name)
		if strings.Contains(ref, name) || strings.Contains(name, ref) && len(ref) > 3 || strings.Contains(ref, strings.ToLower(ch.Descriptor)) {
			return ch.ID
		}
	}
	return ""
}

// introduce makes a character's offer to introduce the attaché real. The room is fixed when
// the attaché walks in, so introductions happen only between people who are in it, and only
// if the speaker actually knows the other person's name.
func (t *Tx) introduce(speaker, ref string) {
	who := t.resolvePerson(speaker, ref)
	k := t.knows(speaker, who)
	if who == "" || who == speaker || k == nil || !k.Name || t.S.Scene == nil || !hasStr(t.S.Scene.Present, who) {
		return
	}
	if !t.S.Chars[who].KnownName {
		t.emit("NameLearned", CharFlag{Char: who})
	}
	if t.S.Chars[who].IntroducedBy == "" {
		t.emit("Introduced", struct{ Char, By string }{who, speaker})
		t.notice = append(t.notice, fmt.Sprintf("%s introduces you to %s.", displayName(t, speaker), t.C.Char(who).Name))
	}
}

// busy reports whether the attaché already has something booked then.
func (t *Tx) busy(day, slot int) bool {
	for _, p := range t.S.Plans {
		if p.Day == day && p.Slot == slot && (p.Status == "confirmed" || p.Status == "accepted") {
			return true
		}
	}
	return false
}
