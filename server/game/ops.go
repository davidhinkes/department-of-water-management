package game

import (
	"fmt"
	"strings"
)

// Operations: the station's dirty work, run by Peg's people while the attaché is elsewhere.
// "We're all spies, so there are no morals": Peg never refuses. The engine decides what
// happens (the odds, the suspicion, the effect on the world); Peg only writes the two
// possible reports in advance, and the dice pick one.

var opOdds = map[string]float64{"tail": 0.8, "dirt": 0.6, "smear": 0.6, "leverage": 0.55, "wet": 0.45, "other": 0.65}
var opMinCost = map[string]int{"small": 100, "medium": 400, "large": 1200}
var opStaff = map[string]int{"small": 1, "medium": 1, "large": 2}

func (t *Tx) checkOp(r *planReply, p Plan) (Plan, string) {
	p.Op = strings.ToLower(strings.TrimSpace(r.Op))
	if _, ok := opOdds[p.Op]; !ok {
		p.Op = "other"
	}
	if _, ok := opStaff[p.Size]; !ok {
		p.Size = "small"
	}
	if p.Op == "wet" && p.Size == "small" {
		p.Size = "medium"
	}
	p.Discreet, p.Illicit = true, true
	p.Tags = []string{"illicit"}
	p.IfSuccess, p.IfFailure = strings.TrimSpace(r.IfSuccess), strings.TrimSpace(r.IfFailure)
	if p.IfSuccess == "" {
		p.IfSuccess = "It went off without a hitch."
	}
	if p.IfFailure == "" {
		p.IfFailure = "It went wrong, and someone noticed."
	}
	if p.Title == "" {
		p.Title = "Operation"
	}
	if id := strings.TrimSpace(r.Target); id != "" {
		if real := CharByHandle(t.C, t.S, id); real != "" {
			id = real
		}
		c := t.S.Chars[id]
		if c == nil {
			return p, "Peg needs to know who: pick someone you've met or have a file on."
		}
		if c.Dead {
			return p, fmt.Sprintf("%s is already dead.", DisplayName(t.C, t.S, id))
		}
		if !c.Met && !c.KnownName {
			return p, "Peg needs to know who: pick someone you've met or have a file on."
		}
		p.Target = id
	}
	if p.Target == "" && p.Op != "other" {
		return p, "Peg needs a target for that."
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
	if need := opStaff[p.Size]; need > t.S.Staff {
		return p, fmt.Sprintf("Not enough people: that needs %d and you have %d. A good review would bring more.", need, t.S.Staff)
	}
	p.Cost = max(r.Cost, opMinCost[p.Size])
	if p.Cost > t.S.Budget {
		return p, fmt.Sprintf("That costs about $%d and you have $%d left.", p.Cost, t.S.Budget)
	}
	p.ID = fmt.Sprintf("p%d", len(t.S.Plans)+1)
	return p, ""
}

// runOp rolls an operation when its time comes, and applies what the engine allows.
func (t *Tx) runOp(p *Plan) {
	odds := opOdds[p.Op] + map[string]float64{"small": 0, "medium": 0.07, "large": 0.15}[p.Size]
	var target *Character
	if p.Target != "" {
		target = t.C.Char(p.Target)
		if t.S.Chars[p.Target].Dead {
			t.emit("OpResolved", OpResolved{Plan: p.ID, Success: false, Result: "Called off: the target was already dead."})
			return
		}
		if target.KGB || target.Supo {
			odds -= 0.2 // professionals notice
		}
	}
	op := p.Op
	if p.Target == "" {
		op = "other" // nothing to aim at
	}
	ok := t.roll("op "+p.ID, odds)
	who := ""
	if target != nil {
		who = DisplayName(t.C, t.S, p.Target)
	}
	report, effect := p.IfFailure, ""
	big := map[string]int{"small": 0, "medium": 1, "large": 2}[p.Size]
	if ok {
		report = p.IfSuccess
		t.emit("SuspicionChanged", SuspicionChanged{Delta: 2 + 2*big})
		switch op {
		case "dirt":
			effect = t.dirt(p.Target)
		case "leverage":
			t.emit("LeverageGained", CharFlag{Char: p.Target})
			effect = fmt.Sprintf("You have leverage on %s: a pressure pitch is now far likelier to work.", who)
		case "tail":
			t.emit("Tailed", CharFlag{Char: p.Target})
			effect = fmt.Sprintf("%s's habits are in the file.", who)
		case "smear":
			t.emit("SuspicionChanged", SuspicionChanged{Delta: -12})
			t.emit("DetailEstablished", DetailEstablished{About: p.Target, Text: "Rumor has it: " + p.IfSuccess, Source: "rumor", Told: true})
			t.spreadToTies(p.Target)
			effect = "Eyes in town are on someone other than you for a while."
		case "wet":
			t.kill(p.Target, p)
			effect = fmt.Sprintf("%s is dead.", who)
		default:
			if p.Target != "" {
				t.emit("DetailEstablished", DetailEstablished{About: p.Target, Text: p.IfSuccess, Source: "the station", Told: true})
			}
		}
	} else {
		delta := 8 + 5*big
		if op == "wet" {
			delta = 30
		}
		t.emit("SuspicionChanged", SuspicionChanged{Delta: delta, Report: fmt.Sprintf("Something ugly happened (%s), and the trail leads toward the American embassy.", strings.ToLower(p.Title))})
		if target != nil {
			// They know someone came after them.
			if t.S.Chars[p.Target].Trust > 0 {
				t.emit("TrustChanged", TrustChanged{Char: p.Target, Delta: -1})
			}
			t.emit("DetailEstablished", DetailEstablished{About: p.Target, Text: "Someone came after them recently: " + p.IfFailure, Source: p.Target})
			if target.KGB {
				t.emit("SuspicionChanged", SuspicionChanged{Delta: 10, Report: "The Soviets complain, through channels, about American provocations."})
			}
		}
		effect = "Expect questions."
	}
	result := strings.TrimSpace(report + " " + effect)
	t.emit("OpResolved", OpResolved{Plan: p.ID, Success: ok, Result: result})
	t.emit("AssistantSaid", AssistantSaid{Speaker: "peg", Text: fmt.Sprintf("Report on %s: %s", p.Title, result)})
	t.notice = append(t.notice, "Peg has a report on "+p.Title+".")
}

// dirt turns up something the target hasn't told the attaché: a fact from their file, then
// the truth behind a cover story.
func (t *Tx) dirt(id string) string {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	for _, f := range ch.Facts {
		if !hasStr(cs.Learned, f.ID) {
			t.emit("FactDisclosed", FactDisclosed{Char: id, Fact: f.ID})
			return "From their papers: " + f.Text
		}
	}
	// What they really are is the best dirt of all.
	for _, real := range []struct {
		yes  bool
		text string
	}{{ch.KGB, "Papers in their flat tie them to the KGB."}, {ch.Supo, "Papers at their home show they work for the Finnish Security Police."}} {
		if real.yes && !hasStr(t.S.DetailsKnownBy(id, Attache), real.text) {
			t.emit("DetailEstablished", DetailEstablished{About: id, Text: real.text, Source: "the station", Told: true})
			return real.text
		}
	}
	for _, s := range ch.Secrets {
		text := fmt.Sprintf("Their cover on %s (%q) doesn't hold up.", s.Topic, s.Claim)
		found := false
		for _, d := range t.S.DetailsKnownBy(id, Attache) {
			found = found || d == text
		}
		if !found {
			t.emit("DetailEstablished", DetailEstablished{About: id, Text: text, Source: "the station", Told: true})
			return text
		}
	}
	return "Nothing new turned up."
}

// kill takes a character out of the game for good. The town hears about it.
func (t *Tx) kill(id string, p *Plan) {
	ch := t.C.Char(id)
	t.emit("Died", Died{Char: id, Day: t.S.Day})
	t.emit("DetailEstablished", DetailEstablished{About: id, Text: fmt.Sprintf("%s died suddenly on %s.", ch.Name, DateLabel(t.C, p.Day)), Source: "the newspapers", Told: true})
	idx := len(t.S.Canon[id]) - 1
	for _, other := range t.charIDs() {
		if other != id {
			t.emit("DetailSpread", DetailSpread{About: id, Index: idx, To: other})
		}
	}
	delta := 15
	if ch.KGB {
		delta = 30
	}
	t.emit("SuspicionChanged", SuspicionChanged{Delta: delta, Report: fmt.Sprintf("%s's death looks less and less like an accident.", ch.Name)})
}

// spreadToTies passes the newest established detail about someone to the people tied to them.
func (t *Tx) spreadToTies(id string) {
	idx := len(t.S.Canon[id]) - 1
	for _, other := range t.C.Char(id).Ties {
		if t.C.Char(other) != nil {
			t.emit("DetailSpread", DetailSpread{About: id, Index: idx, To: other})
		}
	}
}
