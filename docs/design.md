# Implementation notes

The game design lives in Notion ("Department of Water Management — Game Dynamics" and its
"Tech Design" sub-page). This file records how the first build implements it and what it
leaves out.

## First build (one quarter)

- 12 weeks from Monday 3 January 1977, four slots a day. The tour ends with the quarterly
  review (outstanding / satisfactory / unsatisfactory), or early if you're expelled.
- Fixed places: your office, the Hotel Torni bar, Café Ekberg. Everything else is an event.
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
