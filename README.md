# Secret Personas

A multiplayer Secret Hitler variant for in-person workshops. Players sit
together and use their phones as private screens. The app is the moderator: it
deals hidden roles and personas, runs the turn flow, resolves secret abilities,
and pushes a private view to each player over a WebSocket. Discussion happens
face to face.

Built from the OpenSpec change `secret-hitler`. Go backend, server-rendered
HTML over htmx + the htmx-ws extension, all state in memory, single binary.

## Run it

Requires Go 1.22+.

```bash
go run .
# or build a single self-contained binary and copy it to the host laptop:
go build -o secret-personas .
./secret-personas
```

Server listens on `:8080` (override with `ADDR=:9000 ./secret-personas`).

On a workshop LAN: run it on one laptop, find that laptop's IP
(`ipconfig` / `ip addr`), and have everyone open `http://<laptop-ip>:8080`
on their phone. The first visitor becomes the host.

The binary has no external dependencies. htmx and the ws extension are embedded
in `static/`; the WebSocket layer is hand-rolled on the standard library.

## How a session goes

1. Host opens the page, gets a room, shares the URL (room id is in the URL).
2. Everyone opens the URL, types a name. 5-10 players.
3. Host taps Start. Roles (Liberal / Fascist / Hitler) and personas are dealt
   independently and shown privately. Fascists learn their team per the
   standard rules (in 5-6 player games Hitler also sees the Fascists).
4. Play proceeds: nominate → vote → legislate → executive power → next
   President. Abilities fire through 10-second reaction windows or anytime
   buttons. The app narrates results without naming who used a hidden ability.
5. A team wins; everyone sees the full reveal.

## What is implemented

- Rooms, join-by-URL, reconnection via session cookie, lobby, host start gate.
- Standard role distribution table (5-10), fascist knowledge rules, death reveal.
- All 13 personas and their abilities:
  - Timed (reaction windows): Rollback, Foresight, Reflow, Override, Bunker,
    Roadworks, The Deal (vote flip).
  - Anytime: Side Channel, Prompt, Scan, Clam Up (refuse).
  - Passive: Second Wind, Off the Radar, Pitch jargon, Oyster hidden vote.
- The 10 reaction windows, each shown only to the relevant living player and
  skipped with no delay when nobody relevant is in play.
- Policy deck (6 Lib / 11 Fasc) with reshuffle, legislation, election tracker
  with chaos policy at 3, all four win conditions, executive actions by player
  count and track position, presidential succession with reversible order.
- Per-player rendering: every state change re-renders one `#app` container per
  player and pushes it as an htmx out-of-band swap. All mutations are
  serialized through a single goroutine per room.

## Honest notes / simplifications

- Balance is **not** playtested. Some persona + role pairings are deliberately
  swingy (a Liberal Traveller hurts their own side). That is by design per the
  spec, but no numbers have been tuned.
- Rendering pushes the whole `#app` per update rather than many small fragments.
  At 10 players this is trivial and far less error-prone; it is the one place I
  consciously departed from the "many small OOB fragments" sketch in the spec.
- Anytime abilities (Prompt, Side Channel) use a simple inbox: one message /
  one reply, no threading.
- The connection indicator is best-effort (htmx-ws auto-reconnects; the banner
  reflects open/close events).
- This was verified by an automated bot that plays full games to completion
  across all player counts under the Go race detector, plus a raw-WebSocket
  client check of the handshake and message round-trip. It has not been played
  by real humans in browsers yet, so treat the first live game as the real test.

## Layout

```
main.go                  embed static, wire routes, listen
internal/ws/ws.go        stdlib WebSocket (handshake + frames)
internal/server/         HTTP handlers (root, room page, ws upgrade)
internal/game/
  data.go                roles, distribution table, 13 personas, exec table
  room.go                Hub, Room, Player, the single-goroutine command loop
  engine.go              state machine, reaction windows, win conditions
  actions.go             action dispatch + anytime abilities
  render.go              per-player HTML + page layout
  engine_test.go         full-game bot test (run: go test ./... -race)
static/                  htmx, ws extension, style.css
```
