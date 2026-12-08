# Lessons learned

Every failure worth remembering, with its cause and its guard (a test named after the lesson,
or a rule). Mens Rea's lessons carry over where the stack is shared: thinking eats the token
budget (L7, L28), Railway hosting (L15), Docker builds in the sandbox (L16), the per-IP limit
and `X-Forwarded-For` (L22), and piping test output (L28).

| Id | Area | Guard |
| --- | --- | --- |
| L1 | Internal ids leaked who strangers were | test `TestViewHidesTheTruth` |

## L1. Internal ids leaked who strangers were (Dec 2026, caught in review)

Characters' ids are their surnames. The first view sent them to the browser as person ids,
plan invitees and attendees, and Peg's prompt listed them too, so a curious player (or Peg)
could learn that "the man in the gray overcoat" is `halme`. Now the client and Peg see opaque
per-game handles, mapped back on the server.
