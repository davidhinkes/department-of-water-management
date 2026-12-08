package game

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
)

// View is everything the player may see. It is built only from what the attaché knows:
// never hidden traits, true whereabouts, informants or the Security Police's file.
type View struct {
	Name      string         `json:"name"`
	Day       int            `json:"day"`
	Slot      int            `json:"slot"`
	When      string         `json:"when"`
	Date      string         `json:"date"`
	Week      int            `json:"week"`
	Weeks     int            `json:"weeks"`
	Budget    int            `json:"budget"`
	Staff     int            `json:"staff"`
	Places    []PlaceView    `json:"places"`
	Scene     *SceneView     `json:"scene,omitempty"`
	Assistant []Line         `json:"assistant"`
	Plans     []PlanView     `json:"plans"`
	People    []PersonView   `json:"people"`
	Cables    []CableView    `json:"cables"`
	Reqs      []ReqView      `json:"requirements"`
	Interro   *Interrogation `json:"interrogation,omitempty"`
	Over      bool           `json:"over"`
	End       *EndView       `json:"end,omitempty"`
	Notices   []string       `json:"notices,omitempty"`
	Watched   bool           `json:"watched"`
	Start     string         `json:"start"` // first day of the tour, for date labels
	Review    string         `json:"review"`
	DaysLeft  int            `json:"days_left"`
	Questions int            `json:"questions"` // answers an interrogation takes
	Briefing  *Briefing      `json:"briefing,omitempty"`
	Sign      string         `json:"sign,omitempty"` // the latest warning sign
}

type PlaceView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Open  bool   `json:"open"`
	Hours string `json:"hours"`
}

type SceneView struct {
	Kind    string      `json:"kind"`
	Name    string      `json:"name"`
	Desc    string      `json:"desc"`
	Present []PersonRef `json:"present"`
}

type PersonRef struct {
	ID    string         `json:"id"`
	Label string         `json:"label"`
	Look  map[string]any `json:"look"`
}

type PlanView struct {
	Plan
	When          string   `json:"when"`
	Now           bool     `json:"now"`
	AttendeeNames []string `json:"attendee_names,omitempty"`
	TalkedNames   []string `json:"talked_names,omitempty"`
	LearnedTexts  []string `json:"learned_texts,omitempty"`
}

type PersonView struct {
	ID         string         `json:"id"`
	Label      string         `json:"label"`
	Look       map[string]any `json:"look"`
	Name       string         `json:"name,omitempty"`
	Descriptor string         `json:"descriptor"`
	Role       string         `json:"role,omitempty"`
	File       []string       `json:"file,omitempty"`
	Learned    []string       `json:"learned,omitempty"`
	Notes      []string       `json:"notes,omitempty"`
	Asset      bool           `json:"asset"`
	Mood       string         `json:"mood,omitempty"` // how they seem to feel about you
	Met        bool           `json:"met"`
	Lines      []Line         `json:"lines"`
}

type CableView struct {
	When string `json:"when"`
	Text string `json:"text"`
}

type ReqView struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Got    int    `json:"got"`
	Of     int    `json:"of"`
}

type EndView struct {
	Reason string   `json:"reason"`
	Grade  string   `json:"grade"`
	Score  int      `json:"score"`
	Lines  []string `json:"lines"`
	Missed []string `json:"missed"` // what you could have found
}

// Briefing is the morning summary: today's bookings and invitations, new cables, warning signs.
type Briefing struct {
	Day    int      `json:"day"`
	Date   string   `json:"date"`
	Today  []string `json:"today"`
	Cables []string `json:"cables"`
	Signs  []string `json:"signs"`
}

// Handle is the id the client sees for a character. Internal ids are surnames, which would
// give away who a stranger is, so the client gets an opaque per-game handle instead.
func Handle(s *State, id string) string {
	h := fnv.New32a()
	fmt.Fprintf(h, "%d|%s", s.Seed, id)
	return fmt.Sprintf("x%08x", h.Sum32())
}

// CharByHandle maps a client handle back to a character id.
func CharByHandle(c *Content, s *State, handle string) string {
	for _, ch := range c.Characters {
		if Handle(s, ch.ID) == handle {
			return ch.ID
		}
	}
	return ""
}

func BuildView(c *Content, s *State, notices []string) View {
	v := View{Name: s.Name, Day: s.Day, Slot: s.Slot, When: When(c, s.Day, s.Slot), Week: s.Day/7 + 1, Weeks: c.Weeks,
		Budget: s.Budget, Staff: s.Staff, Assistant: s.Assistant, Over: s.Over, Notices: notices, Watched: s.Watched}
	d := c.Date(s.Day)
	v.Date = d.Format("Monday 2 January 2006")
	v.Start = c.StartDate
	v.Review = DateLabel(c, c.Days()-1)
	v.DaysLeft = c.Days() - s.Day
	v.Questions = interroQuestions
	for _, p := range c.Places {
		if p.Fixed {
			v.Places = append(v.Places, PlaceView{ID: p.ID, Name: p.Name, Open: p.OpenAt(s.Slot), Hours: hours(&p)})
		}
	}
	if sc := s.Scene; sc != nil {
		sv := &SceneView{Kind: sc.Kind, Name: sc.Name, Desc: sc.Desc, Present: []PersonRef{}} // never null (L5)
		for _, id := range sc.Present {
			sv.Present = append(sv.Present, PersonRef{ID: Handle(s, id), Label: DisplayName(c, s, id), Look: c.Char(id).Look})
		}
		v.Scene = sv
	}
	for _, p := range s.Plans {
		if p.Status == "cancelled" || p.Status == "declined" {
			continue
		}
		pv := PlanView{Plan: *p, When: When(c, p.Day, p.Slot), Now: p.Day == s.Day && p.Slot == s.Slot}
		pv.Invitees, pv.Attendees = nil, nil
		for _, a := range p.Invitees {
			pv.Invitees = append(pv.Invitees, Handle(s, a))
		}
		for _, a := range p.Attendees {
			pv.AttendeeNames = append(pv.AttendeeNames, DisplayName(c, s, a))
		}
		for _, a := range p.Talked {
			pv.TalkedNames = append(pv.TalkedNames, DisplayName(c, s, a))
		}
		for _, cf := range p.Learned {
			if who, f, ok := strings.Cut(cf, ":"); ok {
				pv.LearnedTexts = append(pv.LearnedTexts, c.FactText(who, f))
			}
		}
		v.Plans = append(v.Plans, pv)
	}
	for _, ch := range c.Characters {
		cs := s.Chars[ch.ID]
		if !cs.Met && !ch.Known {
			continue
		}
		pv := PersonView{ID: Handle(s, ch.ID), Look: ch.Look, Label: DisplayName(c, s, ch.ID), Descriptor: ch.Descriptor, Asset: cs.Recruited, Met: cs.Met, Notes: cs.Notes, Lines: cs.Lines}
		if cs.KnownName {
			pv.Name = ch.Name
		}
		if cs.Met {
			pv.Mood = moodWord(cs)
		}
		if ch.Known {
			pv.Role, pv.File = ch.Role, ch.File
		}
		for _, f := range cs.Learned {
			pv.Learned = append(pv.Learned, c.FactText(ch.ID, f))
		}
		if pv.Lines == nil {
			pv.Lines = []Line{}
		}
		v.People = append(v.People, pv)
	}
	sort.SliceStable(v.People, func(i, j int) bool { return v.People[i].Met && !v.People[j].Met })
	for i := len(s.Cables) - 1; i >= 0; i-- {
		cb := s.Cables[i]
		v.Cables = append(v.Cables, CableView{When: DateLabel(c, cb.Day), Text: cb.Text})
	}
	for _, r := range c.Requirements {
		rv := ReqView{ID: r.ID, Title: r.Title, Detail: r.Detail}
		for f, val := range r.Facts {
			rv.Of += val
			if _, ok := s.Disclosed[f]; ok {
				rv.Got += val
			}
		}
		v.Reqs = append(v.Reqs, rv)
	}
	if s.Interro != nil {
		in := *s.Interro
		v.Interro = &in
	}
	if s.Over {
		_, lines := Score(c, s)
		v.End = &EndView{Reason: s.EndReason, Grade: s.Grade, Score: s.Score, Lines: lines, Missed: missed(c, s)}
	} else if s.Interro == nil {
		v.Briefing = briefing(c, s)
	}
	if n := len(s.Signs); n > 0 {
		v.Sign = s.Signs[n-1].Text
	}
	if v.Assistant == nil {
		v.Assistant = []Line{}
	}
	if v.Plans == nil {
		v.Plans = []PlanView{}
	}
	if v.People == nil {
		v.People = []PersonView{}
	}
	return v
}

func hours(p *Place) string {
	if len(p.Open) == 0 || len(p.Open) == 4 {
		return "always open"
	}
	var names []string
	for _, sl := range p.Open {
		names = append(names, SlotNames[sl])
	}
	return "open " + strings.Join(names, ", ")
}

func moodWord(cs *CharState) string {
	switch {
	case cs.Recruited:
		return "working for you"
	case cs.Reported:
		return "wary of you"
	}
	return []string{"guarded", "polite", "friendly", "trusts you", "confides in you", "devoted"}[clamp(cs.Trust, 0, 5)]
}

// briefing sums up the start of the current day. It only exists in the morning.
func briefing(c *Content, s *State) *Briefing {
	if s.Slot != 0 {
		return nil
	}
	b := &Briefing{Day: s.Day, Date: DateLabel(c, s.Day), Today: []string{}, Cables: []string{}, Signs: []string{}}
	for _, p := range s.Plans {
		if p.Day == s.Day && (p.Status == "confirmed" || p.Status == "invited") {
			what := "your " + p.Kind
			if p.Kind == "invitation" {
				what = "invitation from " + p.Host
			}
			b.Today = append(b.Today, fmt.Sprintf("%s, %s: %s", SlotNames[p.Slot], what, p.Title))
		}
	}
	for _, cb := range s.Cables {
		if cb.Day == s.Day && s.Day > 0 {
			b.Cables = append(b.Cables, cb.Text)
		}
	}
	for _, sg := range s.Signs {
		if sg.Day == s.Day {
			b.Signs = append(b.Signs, sg.Text)
		}
	}
	return b
}

// missed lists what HQ wanted, or would have loved, that you never reported.
func missed(c *Content, s *State) []string {
	out := []string{}
	for _, rs := range [][]Requirement{c.Requirements, c.Opportunities} {
		for _, r := range rs {
			got := false
			for f := range r.Facts {
				if _, ok := s.Disclosed[f]; ok {
					got = true
				}
			}
			if !got {
				out = append(out, strings.TrimSuffix(r.Title, ".")+": "+r.Debrief)
			}
		}
	}
	return out
}
