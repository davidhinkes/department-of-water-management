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
| L7 | The end-of-tour screen crashed with a score of 0 | test + client guard |
| L8 | The tab bar jumped up and down on phones | layout rule + `scripts/overlaps.py` |
| L9 | Characters described people who weren't in the room | test `TestCharactersSeeTheSameRoom` |
| L10 | The bartender promised a woman who doesn't exist | test `TestIntroductionsAreRealAndOnlyToPeopleTheyKnow` |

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

## L7. The end-of-tour screen crashed with a score of 0 (Dec 2026, overlap script)

A tour with nothing reported sent `lines: null` (a nil Go slice), and the ending screen called
`.map` on it. Same root cause as L5. `Score` now starts from an empty list, and the client
guards. Test: `TestL7EndingListsAreNeverNull`. Rule: in `BuildView`, every list is `[]`.

## L8. The tab bar jumped up and down on phones (Dec 2026, David)

The tab bar was `position: fixed` at the bottom, and a focus handler hid it while typing. On
iPhone, Safari's own toolbar and the keyboard move fixed elements, and the show/hide made it
pop. Game screens are now one column exactly the screen's height (top bar, scrolling middle,
tab bar), with nothing floating, and the hide-on-focus code is gone. `scripts/overlaps.py`
walks every screen at 390px and 320px and fails on overlapping text or controls.

## L9. Characters described people who weren't in the room (Dec 2026, David)

Characters talked about others in the room who didn't match the list on screen. Their prompt
named the others only by real name (which the player often doesn't know) and never said the
list was complete, so the model filled the room with its own extras. Now every character gets
the full roster as the player sees it: each person by their descriptor, with a name only if
the speaker would know it, which of them the attaché has also talked to, and a rule that no
one else is present, arriving or just leaving. Background staff and strangers stay nameless.

## L10. The bartender promised a woman who doesn't exist (Dec 2026, David)

The bartender offered to introduce "a lady in a green dress," and she never appeared: the model
invented her, and nothing in the engine could make that promise real. Introductions are now an
engine action (`introduce`): a character can only introduce someone they actually know. If the
person is in the room it happens on the spot (the attaché learns the name); otherwise a meeting
goes on the calendar, arranged by the speaker, who comes along, and the person is very likely
to show (85%). The prompt forbids mentioning or promising anyone outside the character's lists.
Rule: any promise a character can make must map to something the engine can keep.
