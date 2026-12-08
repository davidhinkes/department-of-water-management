# Lessons learned

Every failure worth remembering, with its cause and its guard (a test named after the lesson,
or a rule). Mens Rea's lessons carry over where the stack is shared: thinking eats the token
budget (L7, L28), Railway hosting (L15), Docker builds in the sandbox (L16), the per-IP limit
and `X-Forwarded-For` (L22), and piping test output (L28).

| Id | Area | Guard |
| --- | --- | --- |
| L1 | Internal ids leaked who strangers were | test `TestViewHidesTheTruth` |
| L2 | Strangers named themselves in stage directions | prompt rule + live check |
| L3 | Peg invented calendar events | prompt (full calendar in context) + live check |
| L4 | Anachronisms from the model | prompt rule |
| L5 | An empty room crashed the client | test `TestL5EmptySceneSendsAnEmptyList` + client guard |
| L6 | A CSS class name collided | rule |

## L1. Internal ids leaked who strangers were (Dec 2026, caught in review)

Characters' ids are their surnames. The first view sent them to the browser as person ids,
plan invitees and attendees, and Peg's prompt listed them too, so a curious player (or Peg)
could learn that "the man in the gray overcoat" is `halme`. Now the client and Peg see opaque
per-game handles, mapped back on the server.

## L2. Strangers named themselves in stage directions (Dec 2026, live test)

The waitress, still unnamed to the player, replied "(Anneli stops wiping the table...)". Models
write stage directions in the third person and reach for the name. The prompt now says to
use he or she in actions, never a name. Check by talking to a stranger on the live server.

## L3. Peg invented calendar events (Dec 2026, live test)

Asked what was on, Peg made up a "Water Board budget meeting" and claimed the KGB film evening
was ours. Her prompt didn't include the invitations, so she filled the gap. She now sees every
booking and invitation with HQ's assessment, and is told those lists are the whole calendar.
Rule: any assistant that's asked about state must have that state in its prompt.

## L4. Anachronisms (Dec 2026, live test)

The inspector asked about a wastewater plant that opened in 1994 and an institute founded in
1995. The setting now tells every character to keep to what existed by early 1977.

## L5. An empty room crashed the client (Dec 2026, live playthrough)

Walking into the Torni when nobody was there showed "Cannot read properties of null". Go
encodes a nil slice as `null`, and the client read `present.length`. The view now always sends
lists as `[]`, and the scene screen guards against null anyway. The offline playthrough never
hit it because its rolls always put someone in the bar (Mens Rea L8: run the live one).

## L6. A CSS class name collided (Dec 2026, screenshot review)

The day dots used the class `past`, which the calendar already used for its past-event rows
(padding, border), so the first dot rendered as a tall oval. Rule: scope new classes under
their component (`.dots-day i.gone`) or pick names not already in `style.css`; grep first.
