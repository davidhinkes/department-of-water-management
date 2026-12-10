package game

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// MockAI answers every role with simple, well-formed replies. It lets the game run without
// an API key and drives the engine tests. It never stands in for real model behavior.
type MockAI struct{}

var (
	factIDRe    = regexp.MustCompile(`- (F_[a-z_]+): `)
	nowDayRe    = regexp.MustCompile(`NOW: day (\d+)`)
	daysAheadRe = regexp.MustCompile(`; ([A-Z][a-z]{2} \d+ [A-Z][a-z]{2} \(tomorrow\))`)
	opRe        = regexp.MustCompile(`(tail|dig up dirt on|get leverage on|smear|take out) (.+)`)
	proposedRe  = regexp.MustCompile(`(?m)^(\d+)\. (.+)$`)
)

func lastLine(prompt, prefix string) string {
	lines := strings.Split(prompt, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], prefix) {
			return strings.TrimPrefix(lines[i], prefix)
		}
	}
	return ""
}

func (MockAI) Call(_ context.Context, r Request) (json.RawMessage, error) {
	var out any
	switch r.Role {
	case "npc":
		said := strings.ToLower(lastLine(r.Prompt, "Attaché: "))
		reply := npcReply{Reply: "(offline) They nod politely and talk about the weather.", Trust: 1, Facts: []string{}, Claims: []Claim{}}
		if strings.Contains(said, "name") {
			reply.ToldName = true
			reply.Reply = "(offline) They tell you their name."
		}
		if strings.Contains(said, "secret") || strings.Contains(said, "tell me") {
			if m := factIDRe.FindAllStringSubmatch(r.Prompt, -1); len(m) > 0 {
				reply.Facts = []string{m[0][1]}
				reply.Reply = "(offline) They lower their voice and tell you something."
			}
		}
		if strings.Contains(said, "meet") && strings.Contains(said, "tomorrow") {
			if m := daysAheadRe.FindStringSubmatch(r.Prompt); m != nil {
				reply.Reply = "(offline) Café Ekberg, tomorrow morning. I'll be there."
				reply.Arrange = &struct {
					Place string `json:"place"`
					Day   string `json:"day"`
					Part  string `json:"part"`
				}{"Café Ekberg", m[1], "morning"}
			}
		}
		if strings.Contains(said, "spy") {
			reply.Exposure = 3
		}
		if strings.Contains(said, "work for") || strings.Contains(said, "work with") {
			reply.Pitch = &struct {
				Made  bool   `json:"made"`
				Lever string `json:"lever"`
			}{true, "money"}
		}
		if strings.Contains(r.Prompt, "The outcome is decided") {
			reply.Pitch = nil
			reply.Reply = "(offline) They answer your proposal."
		}
		out = reply
	case "assistant":
		said := strings.ToLower(lastLine(r.Prompt, "Attaché: "))
		day := 0
		if m := nowDayRe.FindStringSubmatch(r.Prompt); m != nil {
			day, _ = strconv.Atoi(m[1])
		}
		rep := assistantReply{Reply: "(offline) What would you like me to set up, and when?"}
		switch {
		case strings.Contains(said, "poker"):
			rep.Reply = "(offline) A card game it is. Confirm and I'll book it."
			rep.Plan = &planReply{Kind: "event", Title: "Poker night", Day: day + 1, Slot: 3, Venue: "A back room above a garage in Kallio.", Size: "small", Discreet: true, Illicit: true, Tags: []string{"poker", "illicit"}, Cost: 200}
		case strings.Contains(said, "party") || strings.Contains(said, "jazz"):
			rep.Reply = "(offline) A jazz evening. Confirm and I'll book it."
			rep.Plan = &planReply{Kind: "event", Title: "Jazz evening", Day: day + 1, Slot: 2, Venue: "The embassy's reception room, a trio from Stockholm.", Size: "medium", Tags: []string{"jazz", "diplomatic"}, Cost: 600}
		case opRe.MatchString(said):
			m := opRe.FindStringSubmatch(said)
			op := map[string]string{"tail": "tail", "dig up dirt on": "dirt", "get leverage on": "leverage", "smear": "smear", "take out": "wet"}[m[1]]
			rep.Reply = "(offline) Consider it handled. Confirm and my people start."
			rep.Plan = &planReply{Kind: "operation", Op: op, Target: handleFor(r.Prompt, strings.TrimSpace(m[2])), Title: "Operation " + strings.ToUpper(op[:1]) + op[1:], Day: day + 1, Slot: 3, Venue: "(offline) Quietly, at night.", Size: "medium", Cost: 600, IfSuccess: "(offline) Clean job.", IfFailure: "(offline) A neighbour saw a car."}
		case strings.Contains(said, "lunch with "):
			who := strings.TrimSpace(strings.SplitN(said, "lunch with ", 2)[1])
			rep.Reply = "(offline) Lunch it is. Confirm and I'll book it."
			rep.Plan = &planReply{Kind: "meeting", Title: "Lunch", Day: day + 1, Slot: 1, Venue: "Restaurant Savoy.", Invitees: []string{handleFor(r.Prompt, who)}, Size: "small", Tags: []string{"dinner"}, Cost: 60}
		}
		out = rep
	case "place":
		said := strings.TrimSpace(strings.SplitN(r.Prompt, "go to ", 2)[1])
		said = strings.Trim(said, `"`)
		if strings.Contains(strings.ToLower(said), "moon") {
			out = placeReply{Exists: false, Reason: "(offline) Not in 1977."}
		} else {
			out = placeReply{Exists: true, Name: said, Desc: "(offline) Steam, birch whisks and old men arguing about hockey.", Open: []int{0, 1, 2}, Tags: []string{"sauna"}}
		}
	case "canon":
		// Accept every proposed detail except anything about the KGB.
		var ds []map[string]any
		for _, m := range proposedRe.FindAllStringSubmatch(r.Prompt, -1) {
			i, _ := strconv.Atoi(m[1])
			ds = append(ds, map[string]any{"index": i, "accept": !strings.Contains(m[2], "KGB"), "text": m[2]})
		}
		out = map[string]any{"decisions": ds}
	case "interrogation":
		out = interroReply{Reply: "(offline) And why would a water engineer need to know that?", Credibility: 3}
	case "summary":
		out = map[string]string{"summary": "(offline) We talked a few times."}
	default:
		out = map[string]string{}
	}
	return json.Marshal(out)
}

// handleFor finds the id the assistant prompt lists for a name.
func handleFor(prompt, who string) string {
	for _, l := range strings.Split(prompt, "\n") {
		if i := strings.Index(l, ": "); i > 0 && strings.Contains(strings.ToLower(l[i:]), strings.Fields(who)[0]) {
			return l[:i]
		}
	}
	return who
}
