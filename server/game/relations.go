package game

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Relationships between characters start from content (who knows whom, what they believe) and
// change in play: people meet at events, and established details spread by gossip along ties.
// Everything here is per pair and asymmetric: what A knows of B is not what B knows of A.

// Rel is what one character has learned about another during play.
type Rel struct {
	Name bool   `json:"name"`
	How  string `json:"how,omitempty"` // how they met, if they did
}

type (
	Acquainted struct {
		A, B string
		How  string
	}
	DetailSpread struct {
		About string `json:"about"`
		Index int    `json:"index"`
		To    string `json:"to"`
	}
)

func (s *State) rel(a, b string) *Rel {
	if s.Rels == nil {
		s.Rels = map[string]map[string]*Rel{}
	}
	if s.Rels[a] == nil {
		s.Rels[a] = map[string]*Rel{}
	}
	if s.Rels[a][b] == nil {
		s.Rels[a][b] = &Rel{}
	}
	return s.Rels[a][b]
}

// knows merges what a knew of b from the start with what a has learned since. Nil means a
// has never heard of b.
func (t *Tx) knows(a, b string) *Know {
	return Knows(t.C, t.S, a, b)
}

func Knows(c *Content, s *State, a, b string) *Know {
	if a == b {
		return nil
	}
	var k Know
	found := false
	if base := c.Char(a).KnowsAbout(b); base != nil {
		k, found = *base, true
	}
	if r := s.Rels[a][b]; r != nil {
		found = true
		k.Who = b
		k.Name = k.Name || r.Name
		if r.How != "" && k.Believes == "" {
			k.Believes = "You met them " + r.How + "."
		}
	}
	// A fixture somewhere knows the regulars there (#6): the bartender knows the reporter who
	// drinks at his bar on Thursdays, by name. But when the cast data says how they know
	// someone, that wins (#22): the waitress knows Halme only as the gray overcoat.
	if place, ok := RegularAt(c, a, b); ok {
		if !found {
			k.Believes = "A regular at " + place + "; you know them from serving them."
			k.Name = true
		}
		found = true
		k.Who = b
	}
	if len(s.DetailsKnownBy(b, a)) > 0 && !found {
		found = true
		k.Who = b
		k.Believes = "You've only heard about them."
	}
	if !found {
		return nil
	}
	return &k
}

// knownPeople is everyone a has some knowledge of, in a stable order.
func (t *Tx) knownPeople(a string) []string {
	var out []string
	for _, ch := range t.C.Characters {
		if ch.ID != a && t.knows(a, ch.ID) != nil {
			out = append(out, ch.ID)
		}
	}
	return out
}

// mingle: at an event, people who didn't know each other may get talking. Each such pair
// learns the other's name.
func (t *Tx) mingle(present []string, where string, tags []string) {
	// At an official reception people are introduced as a matter of course (#8).
	odds := 0.3
	if hasStr(tags, "official") || hasStr(tags, "diplomatic") {
		odds = 0.7
	}
	sorted := append([]string{}, present...)
	sort.Strings(sorted)
	for i, a := range sorted {
		for _, b := range sorted[i+1:] {
			ka, kb := t.knows(a, b), t.knows(b, a)
			if ka != nil && ka.Name && kb != nil && kb.Name {
				continue
			}
			if t.roll("mingle "+a+"+"+b, odds) {
				t.emit("Acquainted", Acquainted{A: a, B: b, How: "at " + where})
			}
		}
	}
}

// gossip: each night, details people know about someone may pass along their ties.
func (t *Tx) gossip() {
	for _, ch := range t.C.Characters {
		about := ch.ID
		for i, d := range t.S.Canon[about] {
			for _, knower := range append([]string{}, d.KnownBy...) {
				if knower == Attache || t.C.Char(knower) == nil || t.S.Chars[knower].Dead {
					continue
				}
				for _, tie := range t.C.Char(knower).Ties {
					if tie == about || contains(t.S.Canon[about][i].KnownBy, tie) {
						continue
					}
					if t.roll("gossip "+about+"/"+knower+">"+tie, 0.12) {
						t.emit("DetailSpread", DetailSpread{About: about, Index: i, To: tie})
					}
				}
			}
		}
	}
}

// mentions finds cast members the attaché refers to in a line: by name, surname, first name
// or a distinctive description (content aliases). Matches are whole words, case-insensitive.
func (t *Tx) mentions(text, speaker string) []string {
	var out []string
	for _, ch := range t.C.Characters {
		if ch.ID != speaker && t.C.mentionRe[ch.ID] != nil && t.C.mentionRe[ch.ID].MatchString(text) {
			out = append(out, ch.ID)
		}
	}
	return out
}

// mentionPattern matches a character's name and aliases as whole words. Capitalized terms
// (names) must match case; descriptions ("photographer") match any case. This keeps "pay the
// bill" from meaning Bill Harmon.
func mentionPattern(ch *Character) *regexp.Regexp {
	var alts []string
	for _, term := range append([]string{ch.Name}, ch.Aliases...) {
		term = strings.TrimSpace(term)
		if len(term) < 4 {
			continue
		}
		q := regexp.QuoteMeta(term)
		if term[0] >= 'A' && term[0] <= 'Z' {
			alts = append(alts, q)
		} else {
			alts = append(alts, "(?i:"+q+")")
		}
	}
	if len(alts) == 0 {
		return nil
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(alts, "|") + `)\b`)
}

// seenLately lists where a has personally seen b recently: the times they were in the same
// place (from the frozen whereabouts).
func (t *Tx) seenLately(a, b string, days int) []string {
	var out []string
	for d := t.S.Day; d >= 0 && d > t.S.Day-days; d-- {
		for sl := 3; sl >= 0; sl-- {
			if d == t.S.Day && sl > t.S.Slot {
				continue
			}
			pa, pb := t.S.Where[whereKey(a, d, sl)], t.S.Where[whereKey(b, d, sl)]
			if pa != "" && pa == pb {
				out = append(out, fmt.Sprintf("%s, at %s", t.When(d, sl), placeName(t, pa)))
			}
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// askedAbout tells a character what they know about absent people the attaché just
// mentioned, or that they've never heard of them.
func askedAbout(t *Tx, speaker string) string {
	cs := t.S.Chars[speaker]
	if len(cs.Lines) == 0 {
		return ""
	}
	last := cs.Lines[len(cs.Lines)-1]
	if last.Speaker != "you" {
		return ""
	}
	var b strings.Builder
	for _, who := range t.mentions(last.Text, speaker) {
		if t.S.Scene != nil && hasStr(t.S.Scene.Present, who) {
			continue // in the room: covered by the roster
		}
		label := DisplayName(t.C, t.S, who) // how the attaché knows them
		k := t.knows(speaker, who)
		if k == nil {
			fmt.Fprintf(&b, "- The attaché mentioned %q. You have never heard of this person and know nothing about them.\n", label)
			continue
		}
		ch := t.C.Char(who)
		name := ch.Descriptor
		if k.Name {
			name = ch.Name + ", " + ch.Descriptor
		}
		fmt.Fprintf(&b, "- The attaché mentioned %s. What you know or believe: %s", name, k.Believes)
		if ds := t.S.DetailsKnownBy(who, speaker); len(ds) > 0 {
			b.WriteString(" " + strings.Join(ds, " "))
		}
		if seen := t.seenLately(speaker, who, 7); len(seen) > 0 {
			b.WriteString(" You saw them recently: " + strings.Join(seen, "; ") + ".")
		} else {
			b.WriteString(" You haven't seen them lately; you don't know where they are.")
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "\nPEOPLE THE ATTACHÉ JUST ASKED ABOUT (they are not here; answer only from what you know, or lie and record it as a claim):\n" + b.String()
}

// RegularAt says whether a is a fixture at some place (routine odds 50% or more; not the
// attaché's office) where b's routine overlaps a's in both days and parts of the day. It
// returns the place's name.
func RegularAt(c *Content, a, b string) (string, bool) {
	ca, cb := c.Char(a), c.Char(b)
	if ca == nil || cb == nil || a == b {
		return "", false
	}
	for _, mine := range ca.Routine {
		if mine.P < 0.5 || mine.Place == "office" {
			continue
		}
		for _, e := range cb.Routine {
			if e.Place == mine.Place && len(overlap(e.Slots, mine.Slots)) > 0 && len(overlap(e.Days, mine.Days)) > 0 {
				name := e.Place
				if p := c.Place(e.Place); p != nil {
					name = p.Name
				}
				return name, true
			}
		}
	}
	return "", false
}
