# Quizz-Us

A multiplayer quiz game platform.

## What is it?

Quizz-Us lets you host and play quiz games with multiple players in real-time. Create your own questions or use the provided quiz data.

## Quick Start

### Option 1: Using Docker (Recommended)

**Prerequisites:** Docker and Docker Compose

```bash
docker-compose up
```

Then open your browser to:
- Frontend: http://localhost:3001
- Backend API: http://localhost:8080

### Option 2: Local Development

**Prerequisites:** Go 1.20+ and Node.js

1. Start the backend:
   ```bash
   make run-backend
   ```

2. Start the frontend (new terminal):
   ```bash
   make run-frontend
   ```

3. Open your browser and navigate to the URL shown.

## How to Play

**Players:** Join using a game code, answer questions, and see your score in real-time.

**Hosts:** Start a server, share the game code, and manage the quiz session.

## Custom Questions

Add a `*.yaml` file to `quiz-data/custom/` (see its README) and restart:

```yaml
- question: "Your question here?"
  answer: "The answer"
  tags: ["category"]   # first tag is the category; new ones show up in the host picker
  difficulty: easy     # optional: easy | medium | hard (not yet selectable by hosts)
```

**Multiple choice:** when hosting, pick "Multiple choice" under Answer Style. Those games only use questions that have `options` (the OpenTDB import includes them; for custom questions add `options:` that include the answer). Hosting is refused if the selected categories have none.

## Documentation

**For Developers:**
- [Developer Guide](./docs/developerGuide.md)
- [Developer README](./README_DEV.md)
- [Admin Guide](./docs/admin.md)

**Technical Design:**
- [Game Engine](./docs/engine.md)
- [Architecture Diagram](./docs/multiplayerquizz-Page-1.drawio.svg)
- [Game Handler Flow](./docs/multiplayerquizz-Page-3-game-handler.drawio.svg)
- [Requirements](./docs/requirements.md)
- [Frontend](./frontend/README.md)

## Architecture

Quizz-Us is a Go backend plus a static Vue 3 frontend (no build step). Games live in memory; there is no database.

### Production topology

```mermaid
flowchart LR
    B[Browser]
    subgraph Vercel["Vercel - quiz.chinmaya.fyi"]
        S["Static frontend<br/>index-modular.html, components/, config.js"]
    end
    subgraph Render["Render - api.chinmaya.fyi (single instance)"]
        H["HTTP server :$PORT<br/>/playws, /games, /healthz"]
        G["gRPC server :9090 (localhost)<br/>Games service"]
        E["Game engine<br/>GameRegistry + per-game processor"]
        Q[("quiz-data/<br/>loaded into memory")]
        H --> G --> E
        Q -.-> E
    end
    B -- "1. page + assets" --> S
    B -- "2. POST /games (Vercel rewrite proxies it)" --> H
    B -- "3. wss://api.../playws (direct, Vercel cannot proxy WebSockets)" --> H
```

Cloudflare only provides DNS: `quiz` is a CNAME to Vercel and `api` is a CNAME to Render, both DNS-only.

### Request flow

1. **Load the app.** The browser fetches the static frontend from Vercel. `config.js` sets `window.QUIZ_API_URL` to the backend's `wss://` URL.
2. **Create a game (host).** The frontend `POST`s `/games`. Vercel rewrites this to the backend, where the gRPC-gateway turns it into the `CreateGame` RPC and the server generates a game code, registers the game and the host in the in-memory `GameRegistry`, and returns the code. Locally, `frontend/server.js` proxies this call instead.
3. **Play.** The browser opens a WebSocket to `/playws` (`pkg/transport/ws`). The WebSocket bridge checks the `Origin` header against the allowlist (`ALLOWED_ORIGINS` plus the built-in defaults), then proxies JSON messages to and from the `Play` bidirectional gRPC stream (`pkg/play/server.go`).
4. **Join and begin.** A JOIN adds the player to the game. The host's BEGIN starts the game processor goroutine (`pkg/gameengine/quiz`). A player who reconnects is restored with their score and current question.
5. **Questions and scoring.** The processor picks a random question from the data loaded from `quiz-data/`, broadcasts it to each player's channel, and compares answers case-insensitively. Scores and results go back down each player's stream to the browser.

```mermaid
sequenceDiagram
    participant H as Host browser
    participant P as Player browser
    participant V as Vercel (static + /games rewrite)
    participant W as Backend /playws
    participant G as gRPC Play stream
    participant E as Game engine
    H->>V: GET / (static app)
    H->>V: POST /games
    V->>W: proxied to api.chinmaya.fyi/games
    W->>E: CreateGame, returns game code
    H->>W: WebSocket /playws, JOIN
    P->>W: WebSocket /playws, JOIN with game code
    W->>G: JSON mapped to GamePlay messages
    G->>E: register players
    H->>W: BEGIN
    E-->>P: question
    E-->>H: question
    P->>W: answer
    E-->>P: result and scores
    E-->>H: result and scores
```

### Backend components

| Component | Location | Role |
|---|---|---|
| CLI | `cmd/` | Cobra `serve` (HTTP + gRPC servers) and `client` (test client); flags `--port` (default `$PORT` or 8080), `--grpc-port`, `--log-level` |
| WebSocket bridge | `pkg/transport/ws/` | Upgrades HTTP to WebSocket, enforces the origin allowlist, maps JSON to the `GamePlay` protobuf, serves `/healthz` |
| gRPC server | `pkg/play/server.go` | `Games` service: `CreateGame` and the bidirectional `Play` stream; one goroutine per player |
| Game engine | `pkg/gameengine/quiz/` | `GameRegistry` is the source of truth for live games; each game runs a processor goroutine |
| Quiz data | `pkg/data/`, `quiz-data/` | Parsed at startup into in-memory maps; the server exits if it cannot be parsed |
| API contract | `api/quizz-us.proto` | Edit it, then run `make buf` to regenerate `gen/go/api/` |

### Local development

`make run-backend` serves HTTP/WebSocket on `:8080` and gRPC on `:9090`. `make run-frontend` serves the frontend on `:3001` with live reload and proxies `/games` to the backend. With no `QUIZ_API_URL` set, the frontend connects to `ws://127.0.0.1:8080/playws`.

## Deployment (Vercel frontend + Render backend)

Vercel cannot run the Go backend (long-lived WebSocket/gRPC streams and in-memory game state), so the two halves are hosted separately:

| Part | Host | Settings |
|---|---|---|
| Frontend (`frontend/`, static) | Vercel | uses `vercel.json`; custom domain `quiz.chinmaya.fyi` |
| Backend (Go) | Render web service, Go runtime, free plan | build `go build -tags netgo -ldflags '-s -w' -o app`, start `./app serve --port $PORT`, health check `/healthz`, custom domain `api.chinmaya.fyi` |

Backend environment variables:

- `PORT` – HTTP port (Render sets this; `--port` overrides it, default 8080).
- `ALLOWED_ORIGINS` – comma-separated extra origins allowed to open `/playws`, e.g. `https://quiz.chinmaya.fyi`.

The frontend finds the backend through `frontend/config.js` (`window.QUIZ_API_URL`). Vercel cannot proxy WebSockets, so the browser connects to the backend directly over `wss://`.

Cloudflare DNS: add `CNAME quiz -> <value Vercel shows>` and `CNAME api -> <service>.onrender.com`, both "DNS only" (grey cloud).

Known limits: games and scores live in memory only. They are lost when the server restarts, redeploys, or the free instance spins down after idling, and there is no leaderboard. Run a single instance.

## Questions

`quiz-data/opentdb/` (one file per category) is generated from [Open Trivia DB](https://opentdb.com), licensed under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/); the frontend footer carries the attribution. Regenerate or extend it (about 3 minutes, the API allows one request per 5 s):

```bash
go run scripts/import_opentdb.go -base quiz-data/opentdb -out quiz-data/opentdb
```

Hand-written questions live in `quiz-data/custom/`, which the importer never touches. Only questions with a short, typeable answer that make sense without the multiple-choice options are kept, because answers are matched as case-insensitive text.
