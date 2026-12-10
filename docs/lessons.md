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
| L11 | Event summaries leaked internal ids | test `TestRandomPlayKeepsInvariants` |
| L12 | The message box lost focus after every line | `scripts/keyboard_chat.py` |
| L13 | The bartender filled an empty bar with regulars who were elsewhere | tests `TestGhostsInTheRoomAreFlagged`, `TestTheEmptyRoomIsSaidPlainly`, `TestRegularsAreKnownWhereYouWork`; prompt eval 10/10 → 0/10 |
| L14 | Peg said "I've booked" before the player confirmed, and promised errands the game can't run | test `TestPegProposesRatherThanBooks` |
| L15 | A lunch agreed face to face failed silently, half the time | tests `TestAgreeingInPersonIsACommitment`, `TestNoShowsSendWord` |
| L16 | Characters didn't know their own lives or calendars: meetings agreed face to face were never kept, they sent the player where they never go, and invented where others were | tests `TestMeetingsAgreedInConversationAreKept`, `TestCharactersKnowTheirOwnHabits`, `TestWhereaboutsAreTrueOrUnknown`, `TestARegularInTheRoomIsStillARegular` |
| L17 | Fixing L16 leaked names, denied true sightings and invented a week of history | tests `TestRegularsKnownBySightKeepTheirNamesSecret`, `TestAFixtureOffShiftDoesNotDenySightings`, `TestNoInventedHistoryOnDayOne` |
| L18 | The model booked meetings nobody agreed to; Peg and characters without lists guessed | tests `TestMeetingsOfferedInConversationWaitForConfirmation`, `TestPegRemembersTheWeekAndDoesNotGuessHabits`, `TestEveryoneKnowsOnlyWhoTheyActuallySaw`, `TestARegularHereNowIsNotUnseen` |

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
invented her. Decision (David): the room is fixed the moment the attaché walks in. Nobody new
arrives, and characters may not promise, fetch or point out anyone who isn't there. They can
talk about people they know, but can't produce them. Introductions are an engine action
(`introduce`) limited to people in the room whose names the speaker knows; the attaché learns
the name on the spot. Rule: any promise a character can make must map to something the engine
can keep. Characters will later interact with each other, which depends on this fixed roster.

## L11. Event summaries leaked internal ids (Dec 2026, random-play test)

The after-event summary added `talked` and `learned` to Plan, and the view sent the Plan
through, so a stranger you'd talked to at an event showed up as `"halme"` in the browser's
data (same class as L1). Found by `TestRandomPlayKeepsInvariants`, which plays hundreds of
random moves offline and checks after every one that replay is deterministic, the view has no
null lists, nothing hidden leaks and the budget never goes negative. Rule: when a struct that
holds ids is embedded in the view, clear every id field and map it to names; add new fields
to the random test's leak list.

## L12. The message box lost focus after every line (Dec 2026, David)

Every reply re-rendered the whole screen, which replaced the text box, so you had to tap it
again after each line (and the phone keyboard closed). Chat screens now update in place: the
new screen is built off-screen and everything except the message box is swapped in. You can
keep typing while a reply is on its way; Enter sends once it arrives. Guard:
`scripts/keyboard_chat.py` types and presses Enter several times on Peg and a person, at phone
and desktop sizes, and fails if focus is lost or typed text disappears.

## L13. The bartender filled an empty bar with regulars (Dec 2026, David)

Alone at the Torni, asked "who's here?", the bartender said Volkov was drinking whisky at the
far end and Bill was making friends. Both were elsewhere; the player had just met Volkov at
the ice rink. The next night he repeated it ("same as last night"), because his own lie was now
in the transcript. His prompt said the room list was complete, but his personality ("knows
every regular") and his notes on Volkov's bar habits won out, and nothing checked. Prompt rules
aren't enough on their own, but the fix is the root cause, not a retry loop:

- *He had nothing true to say.* Asked who's in, a bartender lists regulars; he had notes on
  Volkov's habits but no idea when anyone comes, so the model improvised. Now characters who
  are fixtures at a place get the real habits of people there, from the same routines that
  roll whereabouts ("Bill, weekday evenings, often"), and nothing about where else they go.
- *The empty room was easy to miss:* one soft line, outweighed by a list of people he knows.
  Now an empty room says "NOBODY ELSE" and everyone absent is marked "(not here now)".
- Background extras get no names (the waitress's "ask for Lasse").

Measured on Haiku with last night's exact scene, ten tries each: the old prompt invented
people 10 times out of 10, the new one 0 out of 10 (one reply used the real habits: "you'll
get a better crowd Friday"). The engine still checks: every reply declares who it places in
the room (`here_now`), and anyone absent is recorded as a `GhostFlagged` event, an alarm we
can count, without retrying. Found by reading real game logs through a temporary admin route (since removed; it's in git
history at 08218a0 with `scripts/prompt_eval.py`, if an investigation needs it again).

## L14. Peg said "I've booked" before anything was booked (Dec 2026, playtest issue #1)

Her prompt told her to "say briefly what you've set up", so she narrated a proposal as done
and then asked for confirmation. She also promised to "leave a note at the front desk",
which nothing in the game does. A character's words must match what the engine will do: she
now says what she'd set up, and promises nothing beyond the plans her tool can make.

## L15. A lunch agreed face to face failed silently (Dec 2026, playtest issue #3)

Laine said "Yes, Thursday at Kappeli is fine", then didn't come, with no word, and the past
card said nothing. Three gaps: characters didn't know about the attaché's plans with them (he
improvised the answer), what they said wasn't a commitment, and a no-show was silent. Now an
invitee's prompt lists the plans they're invited to; saying yes or no is recorded
(`PlanAnswered`) and sets attendance (yes 92%, no 0%); a no-show sends apologies through Peg,
knows they missed it, and the card says "Nobody came."

## L16. Characters must be given the truth about their own lives (Dec 2026, playtest #10 to #13)

A second playtest found one root cause behind four bugs: the model was asked to talk about
things the prompt never told it, so it guessed. Kuznetsov didn't know he drinks at the Torni
("find me anywhere but here"); Bill agreed to coffee at Ekberg, where he never goes, and the
meeting was recorded nowhere, so he didn't come; the waitress invented which days Laine came
in; Bill said "the Friday before last" for three days ago; and in fixing L13 I had dropped
regulars from the bartender's list the moment they were in the room.

The rule: anything a character may be asked about their own world (their habits, their
appointments, who they've seen, what day it is) comes from the engine, true, in the prompt.
Characters now get their own habits; a meeting they agree to is booked by the engine
(`arrange`, checked: a real place, open, ahead) and rolls them there 92% of the time; fixtures
get the past week's real sightings from the same frozen whereabouts rolls; every date
carries "(3 days ago)" or "(in 2 days)" so the model never counts; and anything not in their
lists, they say they don't know.

## L17. Absence of data isn't data (Dec 2026, playtest #20 to #22)

Three bugs from the L16 fixes, one theme: the prompt stated or implied things the engine
didn't know. (1) Making fixtures know their regulars "by name" overrode cast data that says
the waitress knows Halme only by sight. Explicit data now wins over a default. (2) The
bartender's record skipped the evening he was off, and a sighting needed both people rolled
at the Torni, so Halme at a booked drink there didn't count: the model read the gap as "I
was on, and he wasn't in", and the player lost trust for telling the truth. Now off shifts
are listed ("off, not at the Torni bar; you don't know who came in"), and being at a meeting
held at a place counts as being there. (3) "Not seen in the past week" on day one claimed a
week the game never simulated; now absences date from the game's start, or aren't claimed.
When the engine doesn't know something, the prompt must say so, not stay silent.

## L18. An agreement needs both parties (Dec 2026, playtest #23 to #27)

L16 let a character's reply book a meeting on its own say-so, checking only that the place
and time were possible. The model then filled `arrange` from habits and old plans in replies
about something else, and the player's calendar filled with meetings nobody agreed to. An
agreement is two-sided, so the engine now needs both: the reply must name the day or time
itself, and the meeting is only offered, as a card in the conversation, until the player
confirms. The same lesson as L16 and L17 surfaced three more times: Peg had no record of the
past week ("you haven't met anyone"), no habits to answer from, and characters with no
regulars list had nothing true to say about anyone's whereabouts. Each now gets the truth
(the week's plans and who came; habits from tails; who they actually saw, from frozen rolls)
or an explicit "you don't know". And a "not seen since" line must never sit beside "(here now)".
