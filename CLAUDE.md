# Department of Water Management

Spy RPG, Helsinki 1977. Phone-first web client (TypeScript, Vite, plain DOM) plus a Go server
that owns every game. Deployed on Railway at https://dwm.up.railway.app with Postgres.

- **Game design:** Notion, "Department of Water Management — Game Dynamics" (Projects → Tech
  Projects), with a "Tech Design" sub-page. Implementation notes: `docs/design.md`.
- **Lessons:** `docs/lessons.md`. When something breaks, add a lesson, a test named after it if
  it can be tested, then fix it. Mens Rea's lessons (github.com/davidhinkes/mens-rea) apply too.

## The one rule

**The engine owns the facts; the AI owns the words.** Every AI call returns structured JSON
through a forced tool call. The engine validates it and turns only what it allows into events.
A character can reveal only facts it holds and has been trusted enough to share
(`authorizedFacts`); invented intelligence never scores.

## State

- Each game is an append-only event log (`events` table in Postgres, keyed by game id and
  sequence). Nothing is updated or deleted.
- `game.State` is a projection rebuilt by replaying the log (`Replay`). `State.Apply` must stay
  free of randomness and AI calls.
- Commands run in a `Tx` on a private copy of the state; if anything fails, nothing is saved.
  The server appends the new events with an expected sequence number (conflict = reload).
- Three layers of knowledge: the truth (engine only), what each character knows and has
  claimed, and what the player knows (`BuildView`). The client only ever gets the View.
- Whereabouts are rolled lazily when the player arrives somewhere, then frozen.
- Who is in a room is engine-owned: every reply declares `here_now`, and anyone absent is
  recorded as `GhostFlagged` (an alarm, not a retry; fix causes in the prompt, L13). Characters
  know others' habits only at places they're fixtures at.
- Peg never refuses ("we're all spies, so there are no morals"). Operations (dirt, leverage,
  tail, smear, wet, other) are plans the engine resolves with dice when their slot passes
  (`ops.go`); a killed character is `Dead` and gone from the game.
- Characters' internal ids are surnames; the client sees opaque per-game handles (`Handle`) so
  a stranger's id never gives away who they are. Test: `TestViewHidesTheTruth`.

## Layout

```
server/game/content.json  the world: cast, places, HQ requirements, hidden opportunities,
                          other organizations' events (some KGB fronts), portrait looks
server/game/              engine: state.go (events, Apply), engine.go (time, places, plans),
                          talk.go (conversations, pitches, interrogation, canon, introductions),
                          ops.go (Peg's operations: dice, effects, deaths),
                          relations.go (who knows whom, gossip, mentions), ai.go (prompts),
                          view.go (what the player sees), mock.go (offline replies)
server/                   HTTP API, Claude client, Postgres and memory stores
src/                      client: main.ts (screens), portrait.ts (SVG cartoon portraits),
                          art.ts (Helsinki skyline and place vignettes), snow.ts, style.css
scripts/playthrough.py    every screen at phone size -> shots/
```

## Commands

- `npm run build`, `npm run dev` (proxies /api to :8080)
- `cd server && go test ./...` (`PG_TEST_URL=...` also tests the Postgres store)
- `python3 scripts/playthrough.py http://localhost:8080/` and look at `shots/`
- `python3 scripts/keyboard_chat.py http://localhost:8080/` chats by keyboard only and fails if the
  message box loses focus after Enter
- `python3 scripts/overlaps.py http://localhost:8080/` fails on overlapping text or controls at
  390px and 320px (run the server with `PER_IP_PER_MINUTE=100000` locally)
- Run shell tests with `set -o pipefail` (Mens Rea L28).
- Tests never spend tokens: Go tests use `MockAI`/`fakeAI`, `TestMain` drops `ANTHROPIC_API_KEY`,
  and `claudeAI.Call` refuses under `go test` (`TestTestsNeverCallRealClaude`). The screen scripts
  refuse a server whose `/api/health` says `ai: claude` unless given `--live`.

## Models

Every call is `claude-haiku-5-5` with thinking disabled and a forced tool (`server/claude.go`).
Calls per action: one for a line of dialogue (two for a pitch), one per message to Peg, one
per interrogation answer, and an occasional memory summary when leaving a scene.

## Conventions

- Chat screens (a conversation, Peg, an interrogation) update in place: `render` rebuilds off-screen and
  swaps in everything except the message box, so focus and the phone keyboard stay put.
- Model text reaches the page only through `textContent` (the `h()` helper). `html` is only
  for our own SVG.
- Screens: phones are the main target; at 760px+ the column widens and grids gain columns, and at
  1100px+ the tabs become a left sidebar. `scripts/overlaps.py` checks 320, 390, 820 and 1366px.
- Layout: game screens are one screen-tall column (top bar, scrolling middle, tab bar). No
  `position: fixed` bars and no absolutely positioned decorations over text (L8).
- Audience: adults, PG-13 to R (see docs/design.md, "Audience and tone").
- Visual style: Helsinki winter. Night blue, snow, amber window light, copper-green domes,
  typography from Mens Rea: Cormorant Garamond display, Cormorant SC labels, Spectral body,
  Special Elite for cables and files. Dialogue reads like a script, not chat bubbles.
- Numbers in the engine (odds, costs, suspicion) are first drafts for tuning.
