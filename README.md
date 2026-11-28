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

Edit `quiz-data.yaml` to add your own questions:

```yaml
- question: "Your question here?"
  answer: "The answer"
  tags: ["category"]
```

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

`quiz-data.yaml` is generated from [Open Trivia DB](https://opentdb.com), licensed under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/); the frontend footer carries the attribution. Regenerate or extend it (about 3 minutes, the API allows one request per 5 s):

```bash
go run scripts/import_opentdb.go -base quiz-data.yaml -out quiz-data.yaml
```

Only questions with a short, typeable answer that make sense without the multiple-choice options are kept, because answers are matched as case-insensitive text.
