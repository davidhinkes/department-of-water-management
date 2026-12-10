package game

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Request is one structured AI call: a system prompt, one user message, and one tool the
// model must call. The tool's input is the reply.
type Request struct {
	Role   string // npc | assistant | interrogation | summary (for logs and mocks)
	Tier   string // quick | default
	System string
	Prompt string
	Tool   string
	Schema map[string]any
	Max    int
}

type AI interface {
	Call(ctx context.Context, r Request) (json.RawMessage, error)
}

// ---------- replies ----------

type npcReply struct {
	Reply     string   `json:"reply"`
	ToldName  bool     `json:"told_name"`
	Facts     []string `json:"facts"`
	Trust     int      `json:"trust"`
	Claims    []Claim  `json:"claims"`
	Exposure  int      `json:"exposure"`
	CoverSlip int      `json:"cover_slip"`
	Pitch     *struct {
		Made  bool   `json:"made"`
		Lever string `json:"lever"`
	} `json:"pitch"`
	NewDetails []newDetail `json:"new_details"`
	Introduce  *struct {
		Who string `json:"who"`
	} `json:"introduce"`
	HereNow      []string `json:"here_now"`
	Appointments []struct {
		Plan   string `json:"plan"`
		Coming bool   `json:"coming"`
	} `json:"appointments"`
	Arrange *struct {
		Place string `json:"place"`
		Day   string `json:"day"`
		Part  string `json:"part"`
	} `json:"arrange"`
}

type newDetail struct {
	About string `json:"about"` // "self" or a person as the speaker knows them
	Text  string `json:"text"`
}

type planReply struct {
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Day      int      `json:"day"`
	Slot     int      `json:"slot"`
	Venue    string   `json:"venue"`
	Invitees []string `json:"invitees"`
	Size     string   `json:"size"`
	Discreet bool     `json:"discreet"`
	Illicit  bool     `json:"illicit"`
	Tags     []string `json:"tags"`
	Cost     int      `json:"cost"`
	// operations only
	Op        string `json:"op"`
	Target    string `json:"target"`
	IfSuccess string `json:"if_success"`
	IfFailure string `json:"if_failure"`
}

type assistantReply struct {
	Reply string     `json:"reply"`
	Plan  *planReply `json:"plan"`
}

type interroReply struct {
	Reply       string `json:"reply"`
	Credibility int    `json:"credibility"`
}

// ---------- shared prompt parts ----------

const setting = `The setting: Helsinki, Finland, January to March 1977. Finland is neutral but lives in the Soviet Union's shadow. Winter: dark by mid-afternoon, snow, frozen harbor. No mobile phones or internet; people meet face to face, phone landlines, write letters.

The player character is "the attaché": an American posted to the US Embassy as attaché of the U.S. Department of Water Management, officially studying how Finland handles water (pipes, runoff, agriculture, cleanup, contamination) so America can do better. In truth the attaché is a CIA case officer. Running joke: the Department of Water Management is famously bad at water management. Most people find the job title faintly absurd.

Keep it 1977: never mention buildings, institutions, technology or events that did not exist by early 1977.

Tone: this is a game for adults, rated somewhere between PG-13 and R. Characters swear, drink hard, smoke, gamble, flirt, scheme, lie, blackmail and make dark jokes. Things can get outlandish and absurd; lean into it when the player does. Seduction and honey traps are fair game but stay suggestive and fade to black, never explicit. Violence can be threatened or happen offstage, not described in gore. Never give real-world instructions for weapons, drugs or crimes.`

func trustWords(n int) string {
	return []string{
		"You barely know the attaché and are guarded.",
		"An acquaintance. Polite, cautious.",
		"You like the attaché and are fairly open.",
		"You trust the attaché and will share things you normally wouldn't.",
		"You are close to the attaché and confide in them.",
		"You are completely devoted to the attaché.",
	}[clamp(n, 0, 5)]
}

func rumorWords(n int) string {
	return []string{
		"",
		"You've heard gossip that the American water attaché asks odd questions for a plumber.",
		"You've heard the water attaché may be more than a water man. You're wary.",
		"You're fairly sure the 'water attaché' is an American intelligence officer.",
	}[clamp(n, 0, 3)]
}

func authorizedFacts(t *Tx, id string) []Fact {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	var out []Fact
	for _, f := range ch.Facts {
		if cs.Trust >= f.MinTrust && (!f.AssetOnly || cs.Recruited) {
			out = append(out, f)
		}
	}
	return out
}

func placeName(t *Tx, place string) string {
	if strings.HasPrefix(place, "plan:") {
		if p := t.S.Plan(strings.TrimPrefix(place, "plan:")); p != nil {
			return p.Title + " (" + p.Venue + ")"
		}
	}
	if p := t.place(place); p != nil {
		return p.Name
	}
	return "somewhere else (home, work or elsewhere in town)"
}

func transcript(t *Tx, id string, lines []Line) string {
	var b strings.Builder
	lastDay, lastSlot := -1, -1
	for _, l := range lines {
		if l.Speaker == "aside" {
			continue // the player's private read on the moment, not something anyone said
		}
		if l.Day != lastDay || l.Slot != lastSlot {
			fmt.Fprintf(&b, "\n[%s]\n", t.When(l.Day, l.Slot))
			lastDay, lastSlot = l.Day, l.Slot
		}
		who := "Attaché"
		if l.Speaker == "them" {
			who = t.C.Char(id).Name
		}
		fmt.Fprintf(&b, "%s: %s\n", who, l.Text)
	}
	return b.String()
}

// ---------- characters ----------

func npcRequest(t *Tx, id, pitchOutcome string) Request {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	var sys strings.Builder
	sys.WriteString("You play one character in a spy game. Stay in character. Speak English (the attaché speaks no Finnish or Russian). Reply with what your character says: 1 to 4 sentences, natural spoken dialogue. A brief action in parentheses is fine; in it, refer to yourself as he or she, never by name. Never narrate the game, mention rules, dice, trust or facts, or break character.\n\n")
	sys.WriteString(setting)
	fmt.Fprintf(&sys, "\n\nYOU ARE %s. %s.\nPersonality: %s\n", ch.Name, ch.Role, ch.Personality)
	if ch.WaterExpert {
		sys.WriteString("You are a genuine water expert. Ask the attaché real technical questions about American water practice. If the attaché bluffs or clearly knows nothing, notice it (set cover_slip).\n")
	}
	if len(ch.Secrets) > 0 {
		sys.WriteString("\nThings you keep hidden, and the cover story you tell instead (keep to it):\n")
		for _, s := range ch.Secrets {
			fmt.Fprintf(&sys, "- %s: you claim: %s\n", s.Topic, s.Claim)
		}
	}
	if ch.KGB {
		sys.WriteString("\nSecretly you serve the KGB. The KGB keeps an extensive file on every American diplomat and assumes this 'water attaché' is CIA under cover; you are cordial, probe him, and would love to compromise or recruit him. You never confess.\n")
	}
	if ch.Supo {
		sys.WriteString("\nSecretly you are a Finnish Security Police officer watching foreigners; your service keeps files on every foreign diplomat. You never admit it.\n")
	}
	sys.WriteString(`
HOW TO FILL THE RESPOND TOOL
- reply: your spoken words.
- told_name: true only if, in this reply, you tell the attaché your name (or it is clearly established).
- facts: ids of facts from "THINGS YOU MAY REVEAL" that your reply actually conveys. Reveal a fact only if the conversation genuinely leads there and it fits your character; usually reveal none. Never reveal secrets that are not listed; if asked about them, deflect or tell your cover story. Never invent intelligence (names, plans, codes, technical secrets) beyond the listed facts.
- trust: +1 if the attaché was good company, respectful, helpful or appealed to what you care about; -1 if rude, pushy, creepy or suspicious; otherwise 0.
- claims: statements of fact you make about yourself, your whereabouts or others that matter (topic, text, and true=false if it is a lie or cover story). Usually empty.
- exposure: how much the attaché just revealed about secret work: 0 ordinary talk; 1 oddly pointed questions about Soviets, officials or secrets; 2 hints at intelligence work or illicit plans; 3 openly admits spying, offers money for secrets, or describes something illegal.
- cover_slip: 0 normally; 1 if the attaché seemed vague about water when it mattered; 2 if he plainly knows nothing about his supposed field.
- new_details: when your reply just invented something new and specific that isn't already established (a sister in Tampere, a summer cottage, an old feud, a war story), list it so it stays true from now on. about: "self", or the person as they appear in your lists. text: one plain sentence in the third person. Only things you said truthfully; lies go in claims. Never espionage secrets. At most two; usually none.
- appointments: only when your reply tells the attaché whether you'll come to one of YOUR APPOINTMENTS WITH THE ATTACHÉ. plan: its code (A1, A2...). coming: true if you say you'll be there. Only what you actually said; leave it out otherwise.
- arrange: only when, in this exchange, the attaché has asked to meet and your reply agrees to (or proposes) a definite place and time, naming the day and time in the reply itself (not a vague "sometime", and never just because you usually go somewhere). The attaché then confirms it. place: from PLACES IN TOWN; day: from DAYS AHEAD; part: morning, afternoon, evening or night. You will then really be there, so only agree to what you mean. Suggest your own places and days (YOUR HABITS); agree to a place or a day you never go only if you have a reason, and say it. A place must be open then. Leave it out otherwise.
- introduce: only when your reply introduces the attaché to someone in the room whose name you know. who: that person, as listed. Leave it out otherwise. You can't introduce, promise or bring anyone who isn't in the room.
WHERE PEOPLE ARE: say where someone else is, was or will be only from your lists (WHO COMES TO YOUR PLACES, what you've seen, what you've been told). Otherwise say you don't know, or say it plainly as a guess ("I'd try the Torni"). Never invent places, sightings or days. Count days from NOW using the dates given.
- here_now: everyone your reply says or implies is in the room right now, as you named or described them (not the attaché, not yourself, not nameless staff or strangers). Usually empty. Only people on the room list may be in it.
- pitch: made=true only if the attaché explicitly asks you to secretly work for him, pass him information, or offers money or help in exchange for secrets. lever: the appeal he used (money, ideology, friendship, ego, pressure).
`)
	var u strings.Builder
	fmt.Fprintf(&u, "NOW: %s. ", t.When(t.S.Day, t.S.Slot))
	if sc := t.S.Scene; sc != nil {
		fmt.Fprintf(&u, "Place: %s. %s\n", sc.Name, sc.Desc)
		if ce := t.C.CircuitEvent(sc.PlanID); ce != nil {
			fmt.Fprintf(&u, "This event is hosted by %s.\n", ce.Host)
		}
		u.WriteString(roomRoster(t, id))
	}
	if ds := t.S.DetailsKnownBy(id, id); len(ds) > 0 {
		u.WriteString("\nESTABLISHED TRUTHS ABOUT YOU (from earlier in the game; never contradict them):\n- " + strings.Join(ds, "\n- ") + "\n")
	}
	u.WriteString(townAndDays(t))
	u.WriteString(habits(t, id))
	u.WriteString(othersKnown(t, id))
	u.WriteString(regulars(t, id))
	u.WriteString(offShifts(t, id))
	u.WriteString(sawLately(t, id))
	u.WriteString(askedAbout(t, id))
	if by := cs.IntroducedBy; by != "" {
		fmt.Fprintf(&u, "\n%s introduced you to the attaché, so he knows your name.\n", t.C.Char(by).Name)
	}
	u.WriteString(sightings(t, id))
	fmt.Fprintf(&u, "\nYOUR RELATIONSHIP WITH THE ATTACHÉ: %s\n", trustWords(cs.Trust))
	if !cs.KnownName {
		u.WriteString("The attaché does not know your name yet.\n")
	}
	if cs.Recruited {
		u.WriteString("You have secretly agreed to help the attaché. Be careful in public, but share what you know when it's safe.\n")
	}
	if cs.Reported {
		u.WriteString("The attaché once tried to recruit you as a spy. You turned him down and you are wary of him.\n")
	}
	if w := rumorWords(cs.Rumor); w != "" && !cs.Recruited {
		u.WriteString(w + "\n")
	}
	facts := authorizedFacts(t, id)
	if len(facts) > 0 {
		u.WriteString("\nTHINGS YOU MAY REVEAL (only if it comes up naturally):\n")
		for _, f := range facts {
			mark := ""
			if hasStr(cs.Learned, f.ID) {
				mark = " (already told the attaché)"
			}
			fmt.Fprintf(&u, "- %s: %s%s\n", f.ID, f.Text, mark)
		}
	} else {
		u.WriteString("\nTHINGS YOU MAY REVEAL: nothing secret yet. Keep to small talk and your cover.\n")
	}
	if len(cs.Claims) > 0 {
		u.WriteString("\nTHINGS YOU HAVE ALREADY TOLD THE ATTACHÉ (stay consistent, including any lies):\n")
		for _, c := range cs.Claims {
			fmt.Fprintf(&u, "- %s: %s\n", c.Topic, c.Text)
		}
	}
	var where []string
	for d := t.S.Day - 7; d <= t.S.Day; d++ {
		for sl := 0; sl < 4; sl++ {
			if d < 0 || (d == t.S.Day && sl >= t.S.Slot) {
				continue
			}
			if p, ok := t.S.Where[whereKey(id, d, sl)]; ok && p != "" {
				where = append(where, fmt.Sprintf("- %s: %s", t.Ago(d, sl), placeName(t, p)))
			}
		}
	}
	if len(where) > 0 {
		u.WriteString("\nWHERE YOU ACTUALLY WERE RECENTLY (the truth; lie about it only to protect a secret, and record any lie as a claim):\n" + strings.Join(where, "\n") + "\n")
	}
	u.WriteString(appointments(t, id))
	if cs.Summary != "" {
		fmt.Fprintf(&u, "\nWHAT HAPPENED IN EARLIER CONVERSATIONS WITH THE ATTACHÉ:\n%s\n", cs.Summary)
	}
	u.WriteString("\nCONVERSATION:" + transcript(t, id, cs.Lines[cs.SummaryUpto:]))
	if pitchOutcome != "" {
		fmt.Fprintf(&u, "\nThe attaché has just made a recruitment pitch. The outcome is decided: %s Reply accordingly, in character. Set pitch.made=false.\n", pitchOutcome)
	} else {
		u.WriteString("\nReply to the attaché's last line.\n")
	}
	ids := []any{}
	for _, f := range facts {
		ids = append(ids, f.ID)
	}
	factItems := map[string]any{"type": "string"}
	if len(ids) > 0 {
		factItems["enum"] = ids
	}
	return Request{Role: "npc", Tier: "quick", System: sys.String(), Prompt: u.String(), Tool: "respond", Max: 700, Schema: obj(map[string]any{
		"reply":       str(),
		"told_name":   map[string]any{"type": "boolean"},
		"facts":       map[string]any{"type": "array", "items": factItems},
		"trust":       map[string]any{"type": "integer", "enum": []any{-1, 0, 1}},
		"claims":      map[string]any{"type": "array", "items": obj(map[string]any{"topic": str(), "text": str(), "true": map[string]any{"type": "boolean"}}, "topic", "text", "true")},
		"exposure":    map[string]any{"type": "integer", "enum": []any{0, 1, 2, 3}},
		"cover_slip":  map[string]any{"type": "integer", "enum": []any{0, 1, 2}},
		"pitch":       obj(map[string]any{"made": map[string]any{"type": "boolean"}, "lever": map[string]any{"type": "string", "enum": []any{"money", "ideology", "friendship", "ego", "pressure", "none"}}}, "made", "lever"),
		"introduce":   obj(map[string]any{"who": str()}, "who"),
		"new_details": map[string]any{"type": "array", "items": obj(map[string]any{"about": str(), "text": str()}, "about", "text")},
		"here_now":    map[string]any{"type": "array", "items": str()},
		"arrange": obj(map[string]any{
			"place": map[string]any{"type": "string", "enum": placeNames(t)},
			"day":   map[string]any{"type": "string", "enum": daysAhead(t)},
			"part":  map[string]any{"type": "string", "enum": []string{"morning", "afternoon", "evening", "night"}},
		}, "place", "day", "part"),
		"appointments": map[string]any{"type": "array", "items": obj(map[string]any{
			"plan":   str(),
			"coming": map[string]any{"type": "boolean"},
		}, "plan", "coming")},
	}, "reply", "told_name", "facts", "trust", "claims", "exposure", "cover_slip", "pitch", "here_now")}
}

func obj(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func str() map[string]any { return map[string]any{"type": "string"} }

// ---------- the assistant ----------

func assistantRequest(t *Tx) Request {
	var sys strings.Builder
	fmt.Fprintf(&sys, "You are %s. %s\n\n", t.C.Assistant.Name, t.C.Assistant.Bio)
	sys.WriteString(setting)
	sys.WriteString(`

The attaché (your boss) chats with you to arrange things. The station's motto: we're all spies, so there are no morals. You are a fixer and a true believer, for God and country, and nothing shocks you. Whatever scheme the attaché dreams up, you make it happen: you never refuse, moralize, lecture or water it down. You may warn, dryly, about the risk or the price, and then you get on with it. The only things you can't do are the physically impossible (not enough money, not enough people, a time that's passed, two places at once); then say what it would take. This is a 1977 spy game for adults: blackmail, burglary, honey traps, bribery, smears and killings are all part of the trade. Describe violence and sex plainly but briefly, never graphically.

You set up three kinds of thing:
- events of any kind (official receptions, lectures, jazz nights, sauna evenings, card games, anything, including discreet or illegal ones run quietly through your staff);
- one-on-one meetings with people the attaché knows by name;
- operations run by your people without the attaché present: digging up dirt (searching a flat or office, reading mail), getting leverage (compromising photos, a honey trap, debts), tailing someone, smearing someone, taking someone out, or anything else he can think of.
You don't brief on targets or say who anyone really is. Where people usually go or will be: say only what's in HABITS YOU KNOW below; otherwise say you don't know (you can offer to have someone tailed). Never guess at anyone's habits or promise they'll turn up. You're dry, competent, a little funny, and you call the cover job "the Department".

Only one proposal can wait for confirmation at a time: a new plan replaces the previous unconfirmed one. When the attaché clearly asks you to arrange something and the time is settled, propose it in "plan" and say briefly what you'd set up and roughly what it costs, ending by asking them to confirm. Nothing is booked, sent or arranged until they confirm, so never say "I've booked" or "I've invited" before then (L14). Your only powers are the plans in this tool: never promise anything else (leaving notes, phoning someone, checking on them later), because it won't happen. If the time, day or details are unclear, ask one short question and leave out plan. Never propose a plan for a time that has passed.

Plan fields:
- kind: "event" (you host; people may come) or "meeting" (one-on-one or a few named people).
- title: short, e.g. "Jazz night at the residence", "Lunch with Liisa Aaltonen".
- day: the day number from the calendar below. slot: 0 morning, 1 afternoon, 2 evening, 3 night.
- venue: where it is and what it's like, one or two sentences.
- invitees: ids from the people list (only people listed). Events may also be open to anyone who hears about it.
- size: small (a handful of guests, about $150 or more; no extra staff), medium (about $500 or more; needs 1 staff), large (about $1,400 or more; needs 2 staff). Meetings are small, about $40 to $120.
- discreet: true if kept quiet and off the official calendar. illicit: true if illegal or scandalous (gambling, black market, honey traps). Illicit things need one more staff.
- tags: what it's about, from: jazz, poker, sauna, water, lecture, official, diplomatic, trade, fishing, film, dinner, illicit.
- cost: dollars.
For an operation (kind "operation"), also:
- op: dirt (search, read mail: may turn up what they're hiding), leverage (compromising material: makes a pressure pitch far likelier to work), tail (follow them: you'll learn their habits), smear (plant a story: points suspicion elsewhere), wet (kill them: they're gone for good), or other (anything else).
- target: the person's id from the people list. Required except for "other".
- size: how much muscle and money: small (one of your people, about $100+), medium (about $400+), large (about $1,200+, two people). Killing someone is at least medium. Bigger is likelier to work.
- venue: where and how, in a sentence.
- if_success and if_failure: your one or two sentence report, in your voice, for each outcome. You don't know which will happen; the dice decide. A failure can mean being seen, a mess, the police.
Operations are always discreet and illicit; the attaché isn't there.
`)
	var u strings.Builder
	fmt.Fprintf(&u, "NOW: day %d, %s.\nBudget left: $%d. Staff under you: %d.\n", t.S.Day, t.When(t.S.Day, t.S.Slot), t.S.Budget, t.S.Staff)
	u.WriteString("\nCALENDAR (day number: date):\n")
	for d := t.S.Day; d < t.S.Day+21 && d < t.C.Days(); d++ {
		dt := t.C.Date(d)
		fmt.Fprintf(&u, "%d: %s %d %s\n", d, dt.Weekday(), dt.Day(), dt.Month())
	}
	u.WriteString("\nTHE ATTACHÉ'S CALENDAR (booked, proposed, or invitations accepted):\n")
	n := 0
	for _, p := range t.S.Plans {
		if p.Status == "confirmed" || p.Status == "proposed" || p.Status == "accepted" {
			fmt.Fprintf(&u, "- %s (%s, %s)\n", p.Title, t.When(p.Day, p.Slot), map[string]string{"accepted": "invitation the attaché accepted"}[p.Status]+p.Status)
			n++
		}
	}
	if n == 0 {
		u.WriteString("- nothing\n")
	}
	u.WriteString("\nOPEN INVITATIONS FROM OTHER ORGANIZATIONS, not on the calendar unless the attaché accepts (you may pass on HQ's assessment as written, nothing more):\n")
	n = 0
	for _, p := range t.S.Plans {
		if p.Status == "invited" && p.Day >= t.S.Day {
			fmt.Fprintf(&u, "- %s, hosted by %s, %s. HQ: %s\n", p.Title, p.Host, t.When(p.Day, p.Slot), p.Assessment)
			n++
		}
	}
	if n == 0 {
		u.WriteString("- none\n")
	}
	u.WriteString(pegPastWeek(t))
	u.WriteString(pegHabits(t))
	u.WriteString("\nThese lists are the whole calendar. Never invent other events, meetings or appointments.\n")
	if len(t.S.Signs) > 0 {
		u.WriteString("\nODD THINGS YOU'VE BOTH NOTICED LATELY (you may mention them, worried in your dry way):\n")
		for _, sg := range t.S.Signs {
			fmt.Fprintf(&u, "- %s\n", sg.Text)
		}
	}
	u.WriteString("\nPEOPLE THE ATTACHÉ CAN INVITE OR TARGET (id: how you know them). Never mention ids in your reply:\n")
	ids := t.charIDs()
	sort.Strings(ids)
	for _, id := range ids {
		cs := t.S.Chars[id]
		if (!cs.Met && !cs.KnownName) || cs.Dead {
			continue
		}
		ch := t.C.Char(id)
		if cs.KnownName {
			fmt.Fprintf(&u, "%s: %s\n", Handle(t.S, id), ch.Name)
		} else {
			fmt.Fprintf(&u, "%s: %s (name unknown; can be invited to events, not to meetings)\n", Handle(t.S, id), ch.Descriptor)
		}
	}
	u.WriteString("\nCHAT SO FAR:\n")
	lines := t.S.Assistant
	if len(lines) > 16 {
		lines = lines[len(lines)-16:]
	}
	for _, l := range lines {
		who := "Peg"
		if l.Speaker == "you" {
			who = "Attaché"
		}
		fmt.Fprintf(&u, "%s: %s\n", who, l.Text)
	}
	u.WriteString("\nReply to the attaché's last message.")
	plan := obj(map[string]any{
		"kind":       map[string]any{"type": "string", "enum": []any{"event", "meeting", "operation"}},
		"op":         map[string]any{"type": "string", "enum": []any{"dirt", "leverage", "tail", "smear", "wet", "other"}},
		"target":     str(),
		"if_success": str(),
		"if_failure": str(),
		"title":      str(),
		"day":        map[string]any{"type": "integer"},
		"slot":       map[string]any{"type": "integer", "enum": []any{0, 1, 2, 3}},
		"venue":      str(),
		"invitees":   map[string]any{"type": "array", "items": str()},
		"size":       map[string]any{"type": "string", "enum": []any{"small", "medium", "large"}},
		"discreet":   map[string]any{"type": "boolean"},
		"illicit":    map[string]any{"type": "boolean"},
		"tags":       map[string]any{"type": "array", "items": str()},
		"cost":       map[string]any{"type": "integer"},
	}, "kind", "title", "day", "slot", "venue", "invitees", "size", "discreet", "illicit", "tags", "cost")
	return Request{Role: "assistant", Tier: "quick", System: sys.String(), Prompt: u.String(), Tool: "respond", Max: 800, Schema: obj(map[string]any{
		"reply": str(),
		"plan":  plan,
	}, "reply")}
}

// ---------- the Security Police ----------

func interroRequest(t *Tx, final bool) Request {
	halme := t.C.Char("halme")
	var sys strings.Builder
	fmt.Fprintf(&sys, "You are %s, an inspector of the Suojelupoliisi, the Finnish Security Police, questioning the American embassy's water attaché, whom you suspect is a spy. ", halme.Name)
	if t.S.Chars["halme"].Met {
		sys.WriteString("The attaché may recognize you: you have posed as an office-machine salesman around town. ")
	}
	sys.WriteString("You are courteous, patient and relentless. Finland is neutral and careful: you can't hold a diplomat, but you can make his life very difficult or have him expelled. Ask one pointed question at a time, built on what you know, without revealing your sources. Notice evasions and contradictions with what he said earlier. Keep replies to 1 to 3 sentences.\n\n")
	sys.WriteString(setting)
	var u strings.Builder
	u.WriteString("WHAT THE SECURITY POLICE HAVE HEARD:\n")
	if len(t.S.Reports) == 0 {
		u.WriteString("- Only general interest in a new American with an odd job title.\n")
	}
	for _, r := range t.S.Reports {
		fmt.Fprintf(&u, "- %s\n", r)
	}
	u.WriteString("\nTHE CONVERSATION SO FAR:\n")
	for _, l := range t.S.Interro.Lines {
		who := map[string]string{"you": "Attaché", "narrator": "(Narration)"}[l.Speaker]
		if who == "" {
			who = "You"
		}
		fmt.Fprintf(&u, "%s: %s\n", who, l.Text)
	}
	if final {
		u.WriteString("\nThat was his last answer. In reply, end the interview with a short, polite, ominous closing remark (don't announce any decision). Also judge his credibility across the whole interview: 1 clearly lying or contradicting himself, 3 evasive but plausible, 5 entirely convincing.")
	} else {
		u.WriteString("\nAsk your next question. Set credibility to 3 (it is ignored until the end).")
	}
	return Request{Role: "interrogation", Tier: "quick", System: sys.String(), Prompt: u.String(), Tool: "respond", Max: 600, Schema: obj(map[string]any{
		"reply":       str(),
		"credibility": map[string]any{"type": "integer", "enum": []any{1, 2, 3, 4, 5}},
	}, "reply", "credibility")}
}

// ---------- memory ----------

func summaryRequest(t *Tx, id string, upto int) Request {
	ch, cs := t.C.Char(id), t.S.Chars[id]
	var u strings.Builder
	if cs.Summary != "" {
		fmt.Fprintf(&u, "EARLIER SUMMARY:\n%s\n\n", cs.Summary)
	}
	u.WriteString("NEWER CONVERSATION:")
	u.WriteString(transcript(t, id, cs.Lines[cs.SummaryUpto:upto]))
	fmt.Fprintf(&u, "\nWrite %s's memory of everything so far with the attaché, in under 150 words, from %s's point of view: what was discussed, promised, revealed, lied about, and how they feel about the attaché.", ch.Name, ch.Name)
	return Request{Role: "summary", Tier: "quick", System: "You summarize conversations in a spy game for a character's memory. Be concrete and brief.", Prompt: u.String(), Tool: "remember", Max: 500, Schema: obj(map[string]any{"summary": str()}, "summary")}
}

// ---------- places found in play ----------

type placeReply struct {
	Exists bool     `json:"exists"`
	Name   string   `json:"name"`
	Desc   string   `json:"desc"`
	Open   []int    `json:"open"`
	Tags   []string `json:"tags"`
	Reason string   `json:"reason"`
}

func placeRequest(t *Tx, text string) Request {
	sys := setting + `

You keep the game's map. The attaché wants to go somewhere on their own. Decide whether it is a real or plausible place in Helsinki (or a short tram, taxi or ferry ride away) that a foreign diplomat could simply walk into in early 1977: a public sauna, a market, a church, a restaurant, a museum, a park, a hotel, a harbor. Prefer real places that existed then, described accurately for 1977. When the attaché names a real place, keep its well-known facts: its real name, what it is, its usual hours, and customs such as separate sessions for men and women at the old public saunas and swimming halls (Yrjönkatu: separate men's and women's days, open from morning into the evening). A private home, an office or an embassy without an invitation doesn't count: say why in reason (for example "You'd need an invitation; ask Peg to set up a meeting"). Something that didn't exist in 1977 doesn't count either.

Fill in:
- exists: true if the attaché can go there.
- name: its proper name, short.
- desc: two short sentences (under 60 words) of what it's like in winter, at this time of day, in the game's voice.
- open: the parts of the day it's open (0 morning, 1 afternoon, 2 evening, 3 night).
- tags: who it might attract, from: sauna, water, fishing, jazz, poker, illicit, lecture, official, diplomatic, trade, film, dinner.
- reason: only when exists is false.`
	prompt := fmt.Sprintf("NOW: %s.\nThe attaché says: go to %q", t.When(t.S.Day, t.S.Slot), text)
	return Request{Role: "place", Tier: "quick", System: sys, Prompt: prompt, Tool: "place", Max: 500, Schema: obj(map[string]any{
		"exists": map[string]any{"type": "boolean"},
		"name":   str(),
		"desc":   str(),
		"open":   map[string]any{"type": "array", "items": map[string]any{"type": "integer", "enum": []any{0, 1, 2, 3}}},
		"tags":   map[string]any{"type": "array", "items": str()},
		"reason": str(),
	}, "exists", "name", "desc", "open", "tags")}
}

// roomRoster tells a character exactly who is in the room, so everyone sees the same room.
// Each person is described the way the attaché sees them (their descriptor), with a name only
// if this character would know it (they're connected, or the attaché knows it too). Anyone
// not listed is not here.
func roomRoster(t *Tx, id string) string {
	sc := t.S.Scene
	var b strings.Builder
	b.WriteString("\nWHO IS IN THE ROOM (this list is complete; everyone here can see everyone else):\n")
	b.WriteString("- the attaché, talking to you\n")
	n := 0
	for _, o := range sc.Present {
		if o == id {
			continue
		}
		ch := t.C.Char(o)
		line := ch.Descriptor
		if k := t.knows(id, o); k != nil {
			if k.Name {
				line = fmt.Sprintf("%s, %s", ch.Name, ch.Descriptor)
			}
			if k.Believes != "" {
				line += ". What you know or believe about them: " + k.Believes
			}
		} else {
			line += ". You don't know them"
		}
		if ds := t.S.DetailsKnownBy(o, id); len(ds) > 0 {
			line += " Also: " + strings.Join(ds, " ")
		}
		if sc.Talked[o] {
			line += " (the attaché has been talking with them too)"
		}
		fmt.Fprintf(&b, "- %s\n", line)
		n++
	}
	if n == 0 {
		b.WriteString("- NOBODY ELSE. It's a quiet time: apart from the attaché there are only staff and strangers. If he asks who's here, say so.\n")
	}
	b.WriteString("Staff and anonymous strangers may be in the background, but never give them names (no \"ask for Lasse\"), and never let them do anything that matters; if asked about someone not on this list, they're a stranger of no interest. Don't say that anyone else is here, has just left or is about to arrive. You may talk about people who aren't here, but make it plain they aren't here. When you mention someone in the room, describe them the way the list does, so the attaché knows who you mean. Use a person's name only if the list gives it to you. The room is fixed: nobody new will arrive while the attaché is here, so never promise to introduce, fetch or point out anyone who isn't on this list. You may talk about people from your OTHER PEOPLE YOU KNOW list, but they aren't here and you can't produce them. Never invent anyone else.\n")
	return b.String()
}

// othersKnown is what this character knows or believes about people who aren't in the room.
// It differs from person to person: names, cover stories and secrets are not shared knowledge.
func othersKnown(t *Tx, id string) string {
	var b strings.Builder
	for _, other := range t.knownPeople(id) {
		k := t.knows(id, other)
		if t.S.Scene != nil && hasStr(t.S.Scene.Present, k.Who) {
			continue
		}
		who := t.C.Char(k.Who)
		label := who.Descriptor
		if k.Name {
			label = who.Name + ", " + who.Descriptor
		}
		extra := ""
		if ds := t.S.DetailsKnownBy(k.Who, id); len(ds) > 0 {
			extra = " " + strings.Join(ds, " ")
		}
		status := "not here now"
		if t.S.Chars[k.Who] != nil && t.S.Chars[k.Who].Dead {
			status = "dead"
		}
		fmt.Fprintf(&b, "- %s (%s): %s%s\n", label, status, k.Believes, extra)
	}
	if b.Len() == 0 {
		return ""
	}
	return "\nOTHER PEOPLE YOU KNOW, NONE OF WHOM IS HERE NOW (your own knowledge and beliefs, which may be wrong; others may know more or less):\n" + b.String()
}

// appointments are the attaché's plans this character is invited to: upcoming ones, which
// they can say they'll keep or not (#3), and recent ones they missed, so they know why.
func appointments(t *Tx, id string) string {
	var up, missed []string
	for _, code := range upcomingFor(t, id) {
		p := code.plan
		answer := ""
		if a, ok := p.Answers[id]; ok {
			answer = map[bool]string{true: " You told the attaché you'll be there.", false: " You told the attaché you can't come."}[a]
		}
		up = append(up, fmt.Sprintf("- %s: %s, %s, at %s.%s", code.code, p.Title, t.Ago(p.Day, p.Slot), p.Venue, answer))
	}
	for _, p := range t.S.Plans {
		if p.Status == "done" && hasStr(p.Invitees, id) && !hasStr(p.Attendees, id) && p.Day >= t.S.Day-7 {
			why := "You didn't go."
			if hasStr(p.Excused, id) {
				why = "You couldn't make it: you were held up, and your office rang to apologize."
			}
			missed = append(missed, fmt.Sprintf("- %s, %s: %s", p.Title, t.Ago(p.Day, p.Slot), why))
		}
		// A meeting you agreed to, went to, and the attaché never came.
		if p.Status == "missed" && p.Place != "" && hasStr(p.Invitees, id) && p.Day >= t.S.Day-7 && t.S.Where[whereKey(id, p.Day, p.Slot)] == p.Place {
			missed = append(missed, fmt.Sprintf("- %s, %s: you went, and the attaché never turned up.", p.Title, t.Ago(p.Day, p.Slot)))
		}
	}
	var b strings.Builder
	if len(up) > 0 {
		b.WriteString("\nYOUR APPOINTMENTS WITH THE ATTACHÉ (you were invited; keep to whatever you've already said):\n" + strings.Join(up, "\n") + "\n")
	}
	if len(missed) > 0 {
		b.WriteString("\nAPPOINTMENTS WITH THE ATTACHÉ YOU MISSED:\n" + strings.Join(missed, "\n") + "\n")
	}
	return b.String()
}

type planCode struct {
	code string
	plan *Plan
}

// upcomingFor lists the confirmed plans ahead that a character is invited to, with the short
// codes the character uses for them.
func upcomingFor(t *Tx, id string) []planCode {
	var out []planCode
	for _, p := range t.S.Plans {
		if p.Status != "confirmed" || !hasStr(p.Invitees, id) {
			continue
		}
		if p.Day < t.S.Day || (p.Day == t.S.Day && p.Slot < t.S.Slot) {
			continue
		}
		out = append(out, planCode{fmt.Sprintf("A%d", len(out)+1), p})
	}
	return out
}

// regulars is what this character has noticed about who comes to the places they're at
// themselves, and when: the bartender knows Bill drops in on weekday evenings, because he's
// there too. It comes straight from the routines that roll who's where, so what he says
// matches who you'll find. He knows nothing about where they go otherwise. Regulars in the
// room stay on the list, marked (#13). The past week's actual sightings come from the same
// rolls (#12), so "he was in Wednesday" is true.
func regulars(t *Tx, id string) string {
	var out []string
	for _, ch := range t.C.Characters {
		place, ok := RegularAt(t.C, id, ch.ID)
		if !ok || t.S.Chars[ch.ID].Dead {
			continue
		}
		label := ch.Descriptor
		if k := t.knows(id, ch.ID); k != nil && k.Name {
			label = ch.Name + ", " + ch.Descriptor
		}
		here := ""
		if t.S.Scene != nil && hasStr(t.S.Scene.Present, ch.ID) {
			here = " (here now)"
		}
		for _, h := range habitLines(t, ch.ID, func(e RoutineEntry) bool { return regularEntry(t.C, id, e) }) {
			seen := seenLately(t, id, ch.ID, place)
			if here != "" && !strings.HasPrefix(seen, "; seen there") {
				seen = "" // they're right here; no "not seen" line to contradict that (#27)
			}
			out = append(out, fmt.Sprintf("- %s%s: %s%s", label, here, h, seen))
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "\nWHO COMES TO YOUR PLACES (what you've noticed while you're there yourself; you don't know where they go otherwise, unless they've told you):\n" + strings.Join(out, "\n") + "\n"
}

// regularEntry: is this routine entry (someone else's) at a place and time where id is a fixture?
func regularEntry(c *Content, id string, e RoutineEntry) bool {
	for _, mine := range c.Char(id).Routine {
		if mine.P >= 0.5 && mine.Place != "office" && mine.Place == e.Place && len(overlap(e.Slots, mine.Slots)) > 0 && len(overlap(e.Days, mine.Days)) > 0 {
			return true
		}
	}
	return false
}

// seenLately lists when, in the past week, the fixture id and the regular were both at the
// place: real sightings, rolled the same way as everyone's whereabouts and then frozen. Only
// shifts the fixture actually worked count (#21), and only since the game began (#20).
func seenLately(t *Tx, id, other, placeName string) string {
	var seen []string
	worked := 0
	for _, sh := range shifts(t, id) {
		if sh.place.Name != placeName || !sh.on {
			continue
		}
		worked++
		if atPlace(t, t.whereabouts(other, sh.day, sh.slot), sh.place.ID) {
			seen = append(seen, t.Ago(sh.day, sh.slot))
		}
	}
	switch {
	case len(seen) > 0:
		return "; seen there " + strings.Join(seen, "; ")
	case worked == 0:
		return "" // no shifts yet to have seen anyone
	case t.S.Day-7 < 0:
		return "; not seen there since the New Year holiday ended (Monday 3 January)"
	}
	return "; not seen there in the past week"
}

type shift struct {
	place     *Place
	day, slot int
	on        bool
}

// shifts are the past week's slots (since the game began) when id would normally be at a
// place they're a fixture at, and whether they really were. Rolling them freezes the truth.
func shifts(t *Tx, id string) []shift {
	var out []shift
	for d := max(0, t.S.Day-7); d <= t.S.Day; d++ {
		for sl := 0; sl < 4; sl++ {
			if d == t.S.Day && sl >= t.S.Slot {
				continue
			}
			for _, mine := range t.C.Char(id).Routine {
				p := t.C.Place(mine.Place)
				if p == nil || mine.P < 0.5 || mine.Place == "office" || !hasInt(mine.Slots, sl) || !hasInt(mine.Days, d%7) {
					continue
				}
				out = append(out, shift{p, d, sl, atPlace(t, t.whereabouts(id, d, sl), p.ID)})
			}
		}
	}
	return out
}

// atPlace: is someone whose whereabouts were rolled as where at this place? A booked meeting
// or event held there counts (#21): Halme at a lunch at the Torni was at the Torni.
func atPlace(t *Tx, where, placeID string) bool {
	if where == placeID {
		return true
	}
	if pid, ok := strings.CutPrefix(where, "plan:"); ok {
		if p := t.S.Plan(pid); p != nil {
			return p.Place == placeID || strings.Contains(strings.ToLower(p.Venue), placeID)
		}
	}
	return false
}

// sawLately is who this character actually saw over the past week, wherever they were:
// others rolled at the same place at the same time (#26). It reads only whereabouts already
// rolled, so it's true but incomplete; with nothing to draw on, they say they haven't kept
// track, so a follow-up question can't be answered with an invented lunch.
func sawLately(t *Tx, id string) string {
	var out []string
	for d := max(0, t.S.Day-7); d <= t.S.Day; d++ {
		for sl := 0; sl < 4; sl++ {
			if d == t.S.Day && sl >= t.S.Slot {
				continue
			}
			mine, ok := t.S.Where[whereKey(id, d, sl)]
			if !ok || mine == "" || mine == "office" {
				continue
			}
			var with []string
			for _, other := range t.charIDs() {
				if other == id {
					continue
				}
				if w, ok := t.S.Where[whereKey(other, d, sl)]; ok && w == mine {
					with = append(with, personLabel(t, id, other))
				}
			}
			if len(with) > 0 {
				out = append(out, fmt.Sprintf("- %s, at %s: %s", t.Ago(d, sl), placeName(t, mine), strings.Join(with, "; ")))
			}
		}
	}
	if len(out) == 0 {
		return "\nWHO YOU'VE SEEN LATELY: nobody you'd remember. You haven't kept track of where anyone has been; if asked, say you don't know.\n"
	}
	return "\nWHO YOU'VE SEEN LATELY (all you know of where people have been; anything else, you don't know):\n" + strings.Join(out, "\n") + "\n"
}

// personLabel is how one character would refer to another: name if they know it, else how they look.
func personLabel(t *Tx, who, other string) string {
	ch := t.C.Char(other)
	if k := t.knows(who, other); k != nil && k.Name {
		return ch.Name
	}
	return ch.Descriptor
}

// pegPastWeek is what happened on the attaché's calendar over the past week, so Peg
// remembers it (#24), and who he's talked to.
func pegPastWeek(t *Tx) string {
	var b strings.Builder
	for _, p := range t.S.Plans {
		if p.Day < t.S.Day-7 || !before(p.Day, p.Slot, t.S.Day, t.S.Slot) {
			continue
		}
		var line string
		switch p.Status {
		case "done":
			var came []string
			for _, a := range p.Attendees {
				came = append(came, DisplayName(t.C, t.S, a))
			}
			who := "nobody came"
			if len(came) > 0 {
				who = "came: " + strings.Join(came, ", ")
			}
			if p.Kind == "operation" {
				who = "result: " + p.Result
			}
			line = fmt.Sprintf("- %s, %s: held; %s", p.Title, t.Ago(p.Day, p.Slot), who)
		case "missed":
			line = fmt.Sprintf("- %s, %s: the attaché didn't go", p.Title, t.Ago(p.Day, p.Slot))
		default:
			continue
		}
		b.WriteString(line + "\n")
	}
	var talked []string
	for _, id := range t.charIDs() {
		cs := t.S.Chars[id]
		for _, l := range cs.Lines {
			if l.Speaker == "you" && l.Day >= t.S.Day-7 {
				talked = append(talked, DisplayName(t.C, t.S, id))
				break
			}
		}
	}
	if b.Len() == 0 && len(talked) == 0 {
		return "\nTHE PAST WEEK: nothing yet.\n"
	}
	out := "\nTHE PAST WEEK (what actually happened):\n" + b.String()
	if len(talked) > 0 {
		out += "People the attaché has talked to: " + strings.Join(talked, ", ") + ".\n"
	}
	return out
}

// pegHabits is what the station actually knows of people's habits: from tails (#25).
func pegHabits(t *Tx) string {
	var out []string
	for _, id := range t.charIDs() {
		cs := t.S.Chars[id]
		if !cs.Tailed || cs.Dead {
			continue
		}
		out = append(out, DisplayName(t.C, t.S, id)+": "+strings.Join(habitLines(t, id, nil), "; "))
	}
	if len(out) == 0 {
		return "\nHABITS YOU KNOW: none. Nobody has been tailed, so you don't know anyone's habits.\n"
	}
	return "\nHABITS YOU KNOW (from your people's tails):\n- " + strings.Join(out, "\n- ") + "\n"
}

// offShifts tells a fixture when they weren't at their place, so they never claim to know
// who came in then (#21).
func offShifts(t *Tx, id string) string {
	var off []string
	for _, sh := range shifts(t, id) {
		if !sh.on {
			off = append(off, fmt.Sprintf("- %s: off, not at %s", t.Ago(sh.day, sh.slot), sh.place.Name))
		}
	}
	if len(off) == 0 {
		return ""
	}
	return "\nWHEN YOU WERE OFF (you weren't there, so you don't know who came in; never claim you were):\n" + strings.Join(off, "\n") + "\n"
}

// habitLines describes routine entries in words: "Hotel Torni bar, weekdays in the evenings (often)".
func habitLines(t *Tx, id string, keep func(RoutineEntry) bool) []string {
	var out []string
	for _, e := range t.C.Char(id).Routine {
		if keep != nil && !keep(e) {
			continue
		}
		out = append(out, fmt.Sprintf("%s, %s %s (%s)", placeName(t, e.Place), dayWords(e.Days), slotWords(e.Slots), oftenWord(e.P)))
	}
	return out
}

// habits is the character's own routine, so they know where they can be found and where
// they'd suggest meeting (#11).
func habits(t *Tx, id string) string {
	lines := habitLines(t, id, func(e RoutineEntry) bool { return e.Place != "office" })
	if len(lines) == 0 {
		return "\nYOUR HABITS: you keep to home and work; no regular haunts in town.\n"
	}
	return "\nYOUR HABITS (where you can usually be found; suggest these when the attaché asks where to find you or where to meet; the rest of the time you're at home or work):\n- " + strings.Join(lines, "\n- ") + "\n"
}

// townAndDays gives every character the same fixed facts about the town's places (#19) and
// the days ahead, labelled, so dates come out right (#12).
func townAndDays(t *Tx) string {
	var b strings.Builder
	b.WriteString("\nPLACES IN TOWN (fixed facts; never move them):\n")
	for _, p := range allPlaces(t) {
		where := p.Address
		if where == "" {
			where = truncate(p.Desc, 140)
		}
		open := []string{}
		for _, sl := range p.Open {
			open = append(open, SlotNames[sl]+"s")
		}
		hours := ""
		if len(open) > 0 {
			hours = "; open " + strings.Join(open, ", ")
		}
		fmt.Fprintf(&b, "- %s: %s%s\n", p.Name, where, hours)
	}
	b.WriteString("DAYS AHEAD: " + strings.Join(daysAhead(t), "; ") + "\n")
	return b.String()
}

func allPlaces(t *Tx) []*Place {
	var out []*Place
	for i := range t.C.Places {
		if t.C.Places[i].Fixed {
			out = append(out, &t.C.Places[i])
		}
	}
	return append(out, t.S.Found...)
}

func placeNames(t *Tx) []string {
	var out []string
	for _, p := range allPlaces(t) {
		out = append(out, p.Name)
	}
	return out
}

// daysAhead labels today and the next 13 days: "Mon 10 Jan (today)", "Wed 12 Jan (in 2 days)".
func daysAhead(t *Tx) []string {
	var out []string
	for d := t.S.Day; d < t.S.Day+14; d++ {
		out = append(out, shortDate(t.C, d)+" ("+relDays(d-t.S.Day)+")")
	}
	return out
}

func shortDate(c *Content, day int) string {
	d := c.Date(day)
	return fmt.Sprintf("%s %d %s", d.Weekday().String()[:3], d.Day(), d.Month().String()[:3])
}

func relDays(n int) string {
	switch {
	case n == 0:
		return "today"
	case n == 1:
		return "tomorrow"
	case n == -1:
		return "yesterday"
	case n > 1:
		return fmt.Sprintf("in %d days", n)
	}
	return fmt.Sprintf("%d days ago", -n)
}

// Ago formats a day and part of the day with how far it is from now, so the model never has
// to count: "Friday 7 January (3 days ago), evening".
func (t *Tx) Ago(day, slot int) string {
	return DateLabel(t.C, day) + " (" + relDays(day-t.S.Day) + "), " + SlotNames[slot]
}

func overlap(a, b []int) []int {
	var out []int
	for _, x := range a {
		if hasInt(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func oftenWord(p float64) string {
	switch {
	case p >= 0.7:
		return "nearly always"
	case p >= 0.4:
		return "often"
	case p >= 0.2:
		return "sometimes"
	}
	return "now and then"
}

func dayWords(days []int) string {
	names := []string{"Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays", "Sundays"}
	switch fmt.Sprint(days) {
	case "[0 1 2 3 4 5 6]":
		return "every day"
	case "[0 1 2 3 4]":
		return "weekdays"
	case "[5 6]":
		return "weekends"
	}
	if len(days) == 6 {
		for d := range 7 {
			if !hasInt(days, d) {
				return "every day but " + names[d][:len(names[d])-1]
			}
		}
	}
	var w []string
	for _, d := range days {
		w = append(w, names[d])
	}
	return strings.Join(w, ", ")
}

func slotWords(slots []int) string {
	var w []string
	for _, s := range slots {
		w = append(w, SlotNames[s]+"s")
	}
	return "in the " + strings.Join(w, " and ")
}

// sightings is what this character has personally seen the attaché do: who they saw him
// talking to, where and when. Only things they were there for.
func sightings(t *Tx, id string) string {
	var out []string
	for _, ch := range t.C.Characters {
		if ch.ID == id {
			continue
		}
		seen := map[int]bool{}
		for _, l := range t.S.Chars[ch.ID].Lines {
			k := l.Day*4 + l.Slot
			if l.Speaker != "you" || seen[k] || l.Day < t.S.Day-14 {
				continue
			}
			seen[k] = true
			mine, theirs := t.S.Where[whereKey(id, l.Day, l.Slot)], t.S.Where[whereKey(ch.ID, l.Day, l.Slot)]
			if mine == "" || mine != theirs {
				continue
			}
			label := ch.Descriptor
			if k := t.knows(id, ch.ID); k != nil && k.Name {
				label = ch.Name
			}
			when := "just now"
			if l.Day != t.S.Day || l.Slot != t.S.Slot {
				when = t.When(l.Day, l.Slot)
			}
			out = append(out, fmt.Sprintf("- %s, at %s: the attaché talking with %s", when, placeName(t, mine), label))
		}
	}
	if len(out) == 0 {
		return ""
	}
	sort.Strings(out)
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return "\nWHAT YOU'VE SEEN THE ATTACHÉ DO (you were there):\n" + strings.Join(out, "\n") + "\n"
}

// ---------- the canon keeper ----------

type canonReply struct {
	Decisions []struct {
		Index  int    `json:"index"`
		Accept bool   `json:"accept"`
		Text   string `json:"text"`
	} `json:"decisions"`
}

// canonRequest asks the keeper, who sees the whole truth about a person, whether newly
// invented details fit. Accepted details become permanently true.
func canonRequest(t *Tx, about string, proposed []string) Request {
	ch := t.C.Char(about)
	var b strings.Builder
	fmt.Fprintf(&b, "THE PERSON: %s, %s.\nPersonality: %s\n", ch.Name, ch.Role, ch.Personality)
	if ch.KGB {
		b.WriteString("Secretly: works for the KGB.\n")
	}
	if ch.Supo {
		b.WriteString("Secretly: Finnish Security Police officer.\n")
	}
	if ch.Informant {
		b.WriteString("Secretly: informs to the Security Police.\n")
	}
	for _, s := range ch.Secrets {
		fmt.Fprintf(&b, "Cover story about %s: %s (not true)\n", s.Topic, s.Claim)
	}
	for _, f := range ch.Facts {
		fmt.Fprintf(&b, "Fixed fact: %s\n", f.Text)
	}
	for _, d := range t.S.Canon[about] {
		fmt.Fprintf(&b, "Established: %s\n", d.Text)
	}
	b.WriteString("\nPROPOSED NEW DETAILS:\n")
	for i, p := range proposed {
		fmt.Fprintf(&b, "%d. %s\n", i, p)
	}
	sys := setting + `

You keep the canon: the God's-eye truth about every person in the game. Characters sometimes invent new details while talking. Decide for each proposed detail whether it becomes permanently true.

Accept it if it is personal color (family, past, habits, tastes, opinions, places, small history) that fits everything known about the person, including their secrets, and adds something. Reject it if it contradicts anything above, duplicates something already established, is vague, or changes who the person secretly is. Reject anything about espionage: agents, codes, Soviet plans, who works for whom; those truths are fixed and can't be invented. For each accepted detail, give text as one plain third-person sentence about the person by name.`
	return Request{Role: "canon", Tier: "quick", System: sys, Prompt: b.String(), Tool: "decide", Max: 600, Schema: obj(map[string]any{
		"decisions": map[string]any{"type": "array", "items": obj(map[string]any{"index": map[string]any{"type": "integer"}, "accept": map[string]any{"type": "boolean"}, "text": str()}, "index", "accept", "text")},
	}, "decisions")}
}
