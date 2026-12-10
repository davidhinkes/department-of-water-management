# Implementation notes

The game design lives in Notion ("Department of Water Management — Game Dynamics" and its
"Tech Design" sub-page). This file records how the first build implements it and what it
leaves out.

## First build (one quarter)

- 12 weeks from Monday 3 January 1977, four slots a day. The tour ends with the quarterly
  review (outstanding / satisfactory / unsatisfactory), or early if you're expelled.
- Fixed places: your office (morning to evening), the Hotel Torni bar (afternoon to night) and
  Café Ekberg (morning and afternoon). Closed places are shown but can't be chosen, and
  characters' routines are validated against opening hours. Everything else is an event.
- 14 hand-written characters with routines, ties, hidden facts, cover stories, levers and
  portrait looks. HQ files on known figures are incomplete, never wrong.
- Peg (the assistant) turns free text into a plan: event or meeting, day, slot, venue, guests,
  size, discreet or illicit, tags, cost. The engine checks staff, budget, time and conflicts,
  and the player confirms.
- Other organizations' events arrive as invitations with HQ's assessment (some are KGB
  fronts). Attend or let them pass. At a front or a Soviet function, anything revealing you
  say also reaches the Security Police through Soviet channels.
- Conversations: one forced-tool call per line returns the reply plus structured effects
  (facts revealed, name given, claims, trust change, exposure, cover slip, pitch). Trust rises
  at most once per scene. A pitch is decided by the engine first, then the character reacts.
- Suspicion: informants report what you say; rumors spread along ties each night; illicit
  events and blown pitches add to it. Each morning a roll may bring a detention: four
  questions from the Security Police, then credibility (1 to 5) and a roll decide: released,
  watched, or expelled.
- Score: points per fact against HQ's requirements and the hidden opportunities, +15 per
  asset, −10 per blown pitch.

## Not yet

- Signal sites and one-on-one contact channels (meetings exist; signals don't).
- Staff growth across quarters (a single quarter for now).
- Counter-surveillance and travel risk (deferred in the design).
- Snapshots of the event log (games are small; full replay is fast).
- World generation by AI (the cast is hand-written).

## Flow conventions (UX pass, Dec 2026)

- Anything that costs time says so on its button: "Leave · on to evening", "Stay in and do
  paperwork until afternoon". Talking never costs time.
- The top bar shows the four parts of the day as dots.
- Choosing a place or staying in while you have a booking right now asks before skipping it.
- Unconfirmed proposals lapse when their time passes and can't be confirmed late.
- In conversations, your line appears at once with a typing indicator; what you learned shows
  as chips under the reply, not toasts. Unsent text survives errors and screen changes.
- Tabs: Town (Scene while you're out), Peg, Calendar (grouped by day), Files (met, then HQ
  files not yet met), HQ (review date, requirements, cables).

## Second UX pass (Dec 2026)

- **Warning signs.** As the Security Police's interest passes thresholds (content `signs`),
  the player sees a sign once: a car outside, a phone call, a searched desk, an open tail. Signs
  show in the morning briefing, on the Town screen, and Peg knows about them.
- **Morning briefing.** Each morning with something to report opens a sheet: today's bookings
  and invitations, new cables, new signs. Once per game day.
- **Relationship cue.** Files show a one-word mood for people you've met (guarded, polite,
  friendly, trusts you, confides in you, devoted; wary of you; working for you).
- **Event summaries.** Leaving an event or meeting records who you talked to and what you
  learned; past events on the calendar show it.
- **Office.** The office is where you spend a quiet slot: paperwork, and sometimes a visitor
  (Laine, Harmon, Aaltonen have office visits in their routines). At night you go home to bed.
- **Peg replaces proposals.** A new proposal withdraws the unconfirmed one.
- **Debrief.** The end screen lists what HQ wanted and you never found, and who knew it.
- **Interrogations.** A first detention never ends in expulsion; expulsion needs a second one.

## Audience and tone

For adults, PG-13 to R. Characters swear, drink, smoke, gamble, flirt, scheme and make dark
jokes, and the game is happy to get outlandish when the player pushes it. Seduction and honey
traps stay suggestive and fade to black. Violence is threatened or offstage, never gory. No
real-world instructions for weapons, drugs or crimes. The rule lives in the shared `setting`
prompt, so every character, Peg and the interrogator follow it.

## Going somewhere on your own (Dec 2026)

Town has a "Somewhere else" box. The player names a place ("Kotiharju Sauna"); the first time,
a place call decides whether it's somewhere a diplomat could walk into in Helsinki in 1977,
and describes it with opening hours and tags. The engine records it (`PlaceFound`) and it joins
the map under "Places you've found." Private homes, offices and embassies need an invitation
(Peg sets up a meeting instead). Regulars whose tags match a found place may turn up there
(up to 30%), instead of wherever their routine would put them. At most 30 found places.

Files now show a contact log instead of transcripts: each time you talked, where, how much,
whether you learned their name, and what came out of it.

## Calendar vs. invitations (Dec 2026)

The calendar holds only what you've committed to: your bookings (proposed and confirmed) and
invitations you accepted. Other organizations' events are a separate list, Invitations, where
you say "I'll go" (status `accepted`, onto the calendar) or change your mind. An accepted
invitation you skip is missed; an open one just passes. You can still turn up uninvited when
one is happening now. The morning briefing lists only what's on your calendar.

## Who knows what: symmetric and asymmetric knowledge (Dec 2026)

Some things everyone in a scene shares; most things they don't.

- **Shared (symmetric):** who is physically in the room. Every character gets the same roster,
  described the way the player sees people (descriptors), and is told no one else is present,
  arriving or just leaving. Background staff and strangers stay nameless and unimportant.
- **Private (asymmetric), per character:**
  - *What they know or believe about each other person* (content `knows`): whether they know
    the name, and what they believe, which can be a cover story they've swallowed. The Torni
    bartender knows the man in the gray overcoat is Security Police; Bill Harmon has no idea.
    Volkov knows the photographer is his illegal; the journalist only suspects his story.
  - *What they've personally seen the attaché do:* who he talked to, where and when, but only
    in scenes they were in (derived from the frozen whereabouts and the conversation log).
  - *What they've heard about the attaché* (rumor level), *their claims* and *their memory* of
    past conversations, as before.
- A character uses a name only if their own knowledge includes it. Until the attaché learns a
  character's name, the engine also strips it from their stage directions (L2).

## The canon: innate truth, revealed unevenly, extended in play (Dec 2026)

Every person has a God's-eye truth. Part of it is written (content: role, personality, secrets,
facts, what they know of others). The rest grows in play:

1. When a character invents something new and specific while talking (a sister in Tampere, a
   summer cottage, an old feud), their reply lists it in `new_details`, about themselves or
   someone they can see or know.
2. A canon-keeper call, which sees the person's whole truth (secrets included), accepts each
   detail only if it fits everything already true, adds something, and isn't espionage
   (intelligence is fixed and can't be invented).
3. Accepted details become `DetailEstablished` events: permanent truth. They are known
   asymmetrically: by the person they're about, by whoever said them, and by the attaché if
   said to him. Each character's prompt carries the truths about them, and only the details
   about others that they personally know.
4. The attaché's files list the personal details he's heard.

At most two proposals a line, 30 established details a person.

## A room is fixed when you walk in (Dec 2026)

Who is in a room is decided on arrival and doesn't change while you're there: nobody arrives,
and characters can't promise, fetch or point out anyone who isn't present. They can talk about
people they know elsewhere, but can't produce them. A character can introduce you to someone in
the room whose name they know (you learn the name). This fixed roster is also the basis for
characters interacting with each other later.

## Relationships that hold across rooms (Dec 2026)

Five records keep the social world consistent, and a character only ever sees their own slice:

1. **A fixed cast list.** Only content characters exist. Every person a character or the
   player mentions is resolved to a cast member (names case-sensitive, descriptions not, from
   content `aliases`); anything unresolvable is dropped. Background strangers stay nameless.
2. **The truth about each person:** written background plus details established in play,
   each with who knows it.
3. **A who-knows-whom map** (`knows` in content, plus `Rels` built in play). People who meet at
   an event may learn each other's names (`Acquainted`), and established details spread each
   night along ties (`DetailSpread`, 12% per tie per night), so knowledge travels by gossip.
4. **Where everyone actually was:** frozen per slot. A character knows where someone was only
   if they were in the same place at the same time.
4a. **Who comes to your places (habits):** a character who is a fixture somewhere (routine
   odds 50% or more; the bartender at the Torni, the waitress at Ekberg) knows the habits of
   anyone whose routine overlaps theirs there: "Bill, weekday evenings, often". It's read
   straight from the routines that roll whereabouts, so what they say matches who you'll find
   when you come back. They know nothing about where those people go otherwise, unless it was
   established in conversation. Anyone not in the room is marked "not here now".
4b. **The room is checked:** every reply also lists who it says is in the room (`here_now`).
   If that names anyone who isn't there, the engine records a `GhostFlagged` event, an alarm
   to count in the event log, not a retry: the prompt is built so this doesn't happen (L13).
5. **Each person's own record:** claims (lies included), rumors about the attaché, what they've
   seen him do, and memory of earlier conversations.

When the player mentions someone who isn't in the room, the speaker gets exactly what they
know or believe about that person, where they've personally seen them lately, or that they've
never heard of them. `TestRandomPlayKeepsInvariants` plays hundreds of random moves and checks
after each that replay is deterministic, lists are never null, no internal id or secret leaks
and the budget never goes negative.

## Playtest fixes (Dec 2026, GitHub issues #1 to #9)

- **Appointments are commitments.** Characters see the attaché's upcoming plans they're
  invited to (as A1, A2...) and any they recently missed. What they say about coming is
  recorded (`PlanAnswered`): yes makes it 92% likely they come, no means they won't. Anyone who
  doesn't turn up to a meeting without having said so sends apologies through Peg
  (`PlanExcused`), and remembers being held up. A past plan nobody came to says so.
- **Fixtures know their regulars by name.** Anyone whose routine overlaps a fixture's at
  their place (the Torni bartender, the Ekberg waitress) is known to them by name and habit,
  and to no one else by that route (`RegularAt`).
- **The diplomatic corps is small.** Volkov, Nordström, Kuznetsov and their colleagues know
  each other by name in the cast data, and official or diplomatic events introduce strangers
  70% of the time (other events 30%).
- **How a line landed.** After a notable line the engine adds an aside under the reply, written
  from what it scored, never by the model: a long look or going still (exposure), a thin
  cover story (slip), warming or cooling (trust). It's the player's read on the moment: it
  stays in the contact log, and the character never sees it. Hints, not numbers.
- **Peg proposes; the confirm button books.** She says what she'd set up and promises nothing
  outside her plans.
- **Real named places keep their real facts** (opening hours, separate sauna sessions).
- **Chats are ordinary game screens:** top bar and tabs (the sidebar on a computer) stay
  around a conversation, and the column doesn't change width.

## Second playtest round (Dec 2026, GitHub issues #10 to #19)

- **Meetings agreed face to face are real** (amended in L18: the reply must name the time,
  and the meeting is offered as a card the attaché confirms). When a character and the attaché fix a place and
  time, the reply's `arrange` (place from the town's places, a labelled day, a part of the
  day) is checked by the engine (real, open, ahead) and becomes a confirmed meeting on the
  calendar with the character committed. Their whereabouts then put them there 92% of the
  time, whether the attaché walks in or uses the calendar; otherwise Peg gets their apologies.
  If the attaché doesn't come, they remember waiting.
- **Characters know their own habits** (`YOUR HABITS`) and suggest their own places to meet.
- **Whereabouts are true or unknown.** Fixtures get real sightings of their regulars over the
  past week, read from the same frozen rolls; everyone else says "I don't know" or gives a
  plain guess. Regulars in the room stay on the list, marked "(here now)".
- **Dates are labelled by the engine**: "Friday 7 January (3 days ago)", and a list of the
  days ahead, so the model never counts.
- **Places have one fixed address** given to every character (Ekberg, Bulevardi 9).
- **Peg's leaking ceiling is hers**: it's no longer in the setting every character reads.
- **Asides** start at exposure 2; a mildly pointed question gets none.
- **Calendar badge** counts invitations awaiting an answer, never unconfirmed proposals.

## Operations: "we're all spies, so there are no morals" (Dec 2026)

Peg is a fixer and a true believer. She never refuses, moralizes or waters down a scheme; she
may warn dryly about risk and price. Her only limits are the physically impossible (money,
people, time). Beside events and meetings she now proposes **operations**, run by her people
while the attaché is elsewhere. The engine owns every outcome; Peg writes two reports in
advance (if it works, if it doesn't) and the dice pick one when the slot passes.

| Op | Base odds | On success | 
| --- | --- | --- |
| tail | 80% | the target's habits go in their file |
| dirt | 60% | an unlearned fact from their file (scores like intel), else what they really are (KGB, Supo), else a cover story exposed |
| smear | 60% | suspicion -12; the rumor spreads to the target's ties |
| leverage | 55% | a pressure pitch succeeds at least 75% (not on KGB or Supo professionals) |
| wet | 45% | the target dies: gone from every room, event, list and plan for good; the town hears; suspicion +15 (+30 for a KGB man) |
| other | 65% | the success report becomes an established fact about the target |

Medium adds 7% and large 15%; professionals (KGB, Supo) take 20% off. Success still draws a
little heat (2 to 6); failure draws a lot (8 to 18, 30 for a botched killing), costs the
target's trust, and the target knows someone came after them. Killing needs at least a
medium operation. Costs from $100 (small), $400 (medium), $1,200 (large); small and medium
take one of your people, large takes two.
