# Department of Water Management

A Cold War spy RPG set in Helsinki, January to March 1977. You are the American attaché for
the U.S. Department of Water Management, officially studying Finnish water practice. You know
nothing about water. You are with the CIA.

Host events, accept invitations (some are KGB fronts), work the room, cultivate people, pitch
them, and keep the Finnish Security Police from deciding you're more trouble than you're worth.
AI plays every character; the engine owns every fact.

Play: https://dwm.up.railway.app

## Run it

```
npm install && npm run build            # client -> dist/
cd server && go test ./... && go run .  # serves dist/ on :8080
```

Without `ANTHROPIC_API_KEY` the characters give offline placeholder replies. Without
`DATABASE_URL` games live in memory. See `.env.example` and `CLAUDE.md`.
