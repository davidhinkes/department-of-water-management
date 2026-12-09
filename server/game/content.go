// Package game is the engine for Department of Water Management.
//
// The one rule: the engine owns the facts, the AI owns the words. Every change to a game
// is an Event appended to that game's log. State is a projection rebuilt by replaying the
// log. AI calls return structured proposals; the engine decides which become events.
package game

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

//go:embed content.json
var contentJSON []byte

type Place struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Fixed bool   `json:"fixed"`
	Desc  string `json:"desc"`
	// Address: where it is, one fixed line given to every character so it never moves (#19).
	Address string   `json:"address,omitempty"`
	Open    []int    `json:"open"`           // slots it's open; empty means always
	Tags    []string `json:"tags,omitempty"` // for places found in play: who might turn up
}

func (p *Place) OpenAt(slot int) bool { return len(p.Open) == 0 || hasInt(p.Open, slot) }

type RoutineEntry struct {
	Place string  `json:"place"`
	Slots []int   `json:"slots"`
	Days  []int   `json:"days"` // weekday: 0 = Monday
	P     float64 `json:"p"`
}

type Fact struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	MinTrust  int    `json:"min_trust"`
	AssetOnly bool   `json:"asset_only"`
}

type Secret struct {
	Topic string `json:"topic"`
	Claim string `json:"claim"`
}

type Character struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Descriptor   string         `json:"descriptor"`
	Known        bool           `json:"known"`
	Role         string         `json:"role"`
	File         []string       `json:"file"`
	Personality  string         `json:"personality"`
	Lever        string         `json:"lever"`
	Tags         []string       `json:"tags"`
	Informant    bool           `json:"informant"`
	KGB          bool           `json:"kgb"`
	Supo         bool           `json:"supo"`
	Routine      []RoutineEntry `json:"routine"`
	Ties         []string       `json:"ties"`
	Facts        []Fact         `json:"facts"`
	Secrets      []Secret       `json:"secrets"`
	OnlyAtEvents []string       `json:"only_at_events"`
	WaterExpert  bool           `json:"water_expert"`
	Look         map[string]any `json:"look"`    // how the client draws their portrait
	Knows        []Know         `json:"knows"`   // what they know or believe about others: asymmetric
	Aliases      []string       `json:"aliases"` // how people may refer to them (names, distinctive descriptions)
}

// Know is one character's knowledge of another: whether they know the name, and what they
// believe about them, which may be a cover story they've swallowed.
type Know struct {
	Who      string `json:"who"`
	Name     bool   `json:"name"`
	Believes string `json:"believes"`
}

// KnowsAbout returns what character a knows or believes about b, if anything.
func (ch *Character) KnowsAbout(b string) *Know {
	for i := range ch.Knows {
		if ch.Knows[i].Who == b {
			return &ch.Knows[i]
		}
	}
	return nil
}

// Circuit is an event someone else hosts: a reception, lecture or concert on the
// diplomatic calendar. Some are fronts for the KGB; HQ's assessment is all the player sees.
type Circuit struct {
	ID         string             `json:"id"`
	Title      string             `json:"title"`
	Host       string             `json:"host"`
	Day        int                `json:"day"`
	Slot       int                `json:"slot"`
	Venue      string             `json:"venue"`
	Tags       []string           `json:"tags"`
	Front      bool               `json:"front"`
	Soviet     bool               `json:"soviet"`
	Assessment string             `json:"assessment"`
	Regulars   map[string]float64 `json:"regulars"`
}

type Requirement struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Detail  string         `json:"detail"`
	Facts   map[string]int `json:"facts"`
	Debrief string         `json:"debrief"` // shown at the end if it went unreported
}

// Sign is a warning the player sees once suspicion passes a threshold.
type Sign struct {
	At   int    `json:"at"`
	Text string `json:"text"`
}

type Content struct {
	StartDate string `json:"start_date"`
	Weeks     int    `json:"weeks"`
	Budget    int    `json:"budget"`
	Staff     int    `json:"staff"`
	Assistant struct {
		Name string `json:"name"`
		Bio  string `json:"bio"`
	} `json:"assistant"`
	Places        []Place       `json:"places"`
	Requirements  []Requirement `json:"requirements"`
	Opportunities []Requirement `json:"opportunities"`
	Characters    []Character   `json:"characters"`
	Circuit       []Circuit     `json:"circuit"`
	Signs         []Sign        `json:"signs"`

	start     time.Time
	chars     map[string]*Character
	mentionRe map[string]*regexp.Regexp
	place     map[string]*Place
}

// LoadContent parses and validates the world. It panics on bad content: a broken world
// should never reach a player.
func LoadContent() *Content {
	c, err := ParseContent(contentJSON)
	if err != nil {
		panic(err)
	}
	return c
}

func ParseContent(b []byte) (*Content, error) {
	var c Content
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	t, err := time.Parse("2006-01-02", c.StartDate)
	if err != nil {
		return nil, err
	}
	c.start = t
	c.chars = map[string]*Character{}
	c.mentionRe = map[string]*regexp.Regexp{}
	c.place = map[string]*Place{}
	for i := range c.Places {
		c.place[c.Places[i].ID] = &c.Places[i]
	}
	facts := map[string]bool{}
	for i := range c.Characters {
		ch := &c.Characters[i]
		if c.chars[ch.ID] != nil {
			return nil, fmt.Errorf("duplicate character %s", ch.ID)
		}
		c.chars[ch.ID] = ch
		c.mentionRe[ch.ID] = mentionPattern(ch)
		for _, f := range ch.Facts {
			facts[f.ID] = true
		}
		for _, r := range ch.Routine {
			pl := c.place[r.Place]
			if pl == nil {
				return nil, fmt.Errorf("%s: routine names unknown place %s", ch.ID, r.Place)
			}
			for _, sl := range r.Slots {
				if !pl.OpenAt(sl) {
					return nil, fmt.Errorf("%s: routine puts them at %s while it's closed", ch.ID, r.Place)
				}
			}
		}
	}
	for _, ch := range c.Characters {
		for _, k := range ch.Knows {
			if c.chars[k.Who] == nil || k.Who == ch.ID {
				return nil, fmt.Errorf("%s: knows about unknown character %s", ch.ID, k.Who)
			}
		}
		for _, t := range ch.Ties {
			if c.chars[t] == nil {
				return nil, fmt.Errorf("%s: tie to unknown character %s", ch.ID, t)
			}
		}
	}
	for _, e := range c.Circuit {
		for id := range e.Regulars {
			if c.chars[id] == nil {
				return nil, fmt.Errorf("%s: regular %s is unknown", e.ID, id)
			}
		}
		if e.Day < 0 || e.Day >= c.Weeks*7 || e.Slot < 0 || e.Slot > 3 {
			return nil, fmt.Errorf("%s: outside the tour", e.ID)
		}
	}
	for _, rs := range [][]Requirement{c.Requirements, c.Opportunities} {
		for _, r := range rs {
			for f := range r.Facts {
				if !facts[f] {
					return nil, fmt.Errorf("%s: fact %s is held by nobody", r.ID, f)
				}
			}
		}
	}
	return &c, nil
}

func (c *Content) Char(id string) *Character { return c.chars[id] }

func (c *Content) CircuitEvent(id string) *Circuit {
	for i := range c.Circuit {
		if c.Circuit[i].ID == id {
			return &c.Circuit[i]
		}
	}
	return nil
}
func (c *Content) Place(id string) *Place { return c.place[id] }
func (c *Content) Days() int              { return c.Weeks * 7 }

// Date is the calendar date of a game day.
func (c *Content) Date(day int) time.Time { return c.start.AddDate(0, 0, day) }

// FactValue is what a fact is worth toward HQ's requirements and hidden opportunities.
func (c *Content) FactValue(id string) (int, string) {
	for _, rs := range [][]Requirement{c.Requirements, c.Opportunities} {
		for _, r := range rs {
			if v, ok := r.Facts[id]; ok {
				return v, r.ID
			}
		}
	}
	return 0, ""
}

// FactText is a fact's wording as a given character tells it. Two people can hold the same
// fact (it scores once) but know it in different words.
func (c *Content) FactText(char, id string) string {
	if ch := c.Char(char); ch != nil {
		for _, f := range ch.Facts {
			if f.ID == id {
				return f.Text
			}
		}
	}
	return ""
}

var SlotNames = []string{"morning", "afternoon", "evening", "night"}
