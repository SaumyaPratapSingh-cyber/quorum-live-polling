# Quorum — Real-Time Live Polling Tool

A fast, real-time live polling application built with **React**, **Go (Gin)**, **MongoDB**, and **Redis**.

> **Core Flow:** Creator Signs In → Creates Poll → Shares Link / QR Code → Audience Votes Frictionlessly → Everyone Sees Live Results Update Without Refreshing

---

## Architecture Overview

```
React (Editorial Studio UI)
  │
  ├── REST + Auth (JWT / HttpOnly Cookie) ───────▶ Go (Gin) API + Validation
  ├── Vote Mutations (Signed HMAC Voter Token) ──▶ Redis Lua Script (Atomic Guard + Count)
  │                                                   │
  │                                                   ├──▶ Redis Pub/Sub ("livepoll:events")
  │                                                   │        │
  └── Live SSE Stream (/api/polls/:code/events) ◀─────┴── Go Realtime Hub (Per-Poll Fan-Out)
                                                               │
                                                Async Worker Pool (Graceful Drain)
                                                               │
                                                               ▼
                                                        MongoDB (Durable Source of Truth)
```

### Why All Four Layers Do Real Work

1. **Redis (Real-Time Hot Path & Coordination)**
   - **Atomic Lua Voting (`backend/internal/store/redis.go`)**: Every vote executes a single Redis Lua script that checks cache hydration, poll lock status, valid option existence, and duplicate-voter membership (`HEXISTS` on `poll:voters:<pollId>`) before running `HSET` + `HINCRBY` atomically—preventing TOCTOU race conditions under concurrent voting.
   - **Pub/Sub Fan-Out (`livepoll:events`)**: Accepted votes and creator control changes (lock/unlock/reveal/delete) publish compact events to Redis Pub/Sub so every connected SSE viewer updates immediately without polling MongoDB.
   - **Rate Limiting (`backend/internal/middleware/ratelimit.go`)**: Redis fixed-window Lua rate limiter (`INCR` + `PEXPIRE`) protects auth, poll creation, and voting endpoints.

2. **MongoDB (Durable Persistence & Cold Hydration)**
   - Stores `users`, `polls`, and `votes` with unique indexes on `users.email`, `polls.shortCode`, and `{ votes.pollId, votes.voterHash }`.
   - **Cache-Miss Hydration**: If Redis is cold or restarted, Go hydrates `poll:meta`, `poll:counts`, and `poll:voters` seamlessly from MongoDB using per-poll locking.
   - **Buffered Vote Persister (`backend/internal/store/persister.go`)**: Writes durable `VoteRecord` documents and updates poll totals asynchronously via a bounded worker pool that drains cleanly on `SIGINT`/`SIGTERM`.

3. **Go + Gin (Strict Validation, Security & SSE Hub)**
   - Validates all user inputs, poll options (2–8 unique options), ownership (`creatorId`), and voter sessions server-side.
   - **Server-Side Blind Mode Enforcement**: When a poll has Blind Mode enabled and unrevealed, Go actively strips per-option vote counts from public REST payloads and non-owner SSE streams—only revealing them simultaneously when the creator triggers Reveal.
   - **SSE Fan-Out Hub (`backend/internal/realtime/hub.go`)**: Tracks live active viewers (`N watching`), filters blind payloads per subscriber role, and sends 25-second keepalive frames so reverse proxies don't drop connections.

4. **React (Editorial Studio UI)**
   - Warm high-contrast editorial interface with `tabular-nums` counters, smooth percentage bar transitions, keyboard voting (`1`–`8`, `Enter`), and a full-screen **Presenter Stage Mode** with instant SVG **QR Code** sharing.

---

## Key Features Beyond Core Flow

1. **Presenter Stage Mode + Instant QR Code Share**: One click flips any live poll into a high-contrast projection display with a scannable QR code, short join link (`/p/:code`), live viewer count, and real-time animated bars.
2. **Live Creator Controls (Lock/Unlock + Blind Mode Reveal)**: Lock/re-open voting at any moment or keep option breakdowns hidden while total vote counts tick up live—then reveal all results simultaneously across every screen via Redis Pub/Sub.
3. **Frictionless 1-Vote Anti-Spam Guard**: Audience members vote without signing up, protected by server-minted HMAC-SHA256 voter tokens (`HttpOnly` cookie + `X-Voter-Token` header), Redis Lua atomic deduplication, and Redis IP rate limiting.

---

## Key Engineering Decisions

- **Atomic `PUBLISH` Inside Redis Lua vs. Post-Vote Publish**: During concurrency testing, calling `PUBLISH` from Go *after* `CastVote` created a subtle race where an earlier vote (`totalVotes = 18`) could be published to Redis Pub/Sub after a later concurrent vote (`totalVotes = 26`). Moving `cjson.encode` + `redis.call("PUBLISH", ...)` inside the single-threaded Redis Lua script guarantees strict monotonic event ordering and cuts two extra Redis network round-trips per vote.
- **SSE (`text/event-stream`) over WebSockets**: Live poll broadcasts are server-to-client, while votes are validated REST mutations that cleanly return semantic HTTP status codes (`409 Conflict`, `423 Locked`, `429 Too Many Requests`). SSE works over standard HTTP proxies with built-in reconnection, and our custom `fetch()` stream reader (`frontend/src/lib/sse.js`) lets creators send `Authorization: Bearer` headers even across cross-origin deployments.
- **Signed Voter Tokens vs. IP-Only Blocking**: Blocking purely by IP would stop multiple students or colleagues on shared Wi-Fi from voting once each. Signing voter tokens with `HMAC-SHA256` (`VOTER_SECRET`) + storing SHA-256 hashes in Redis stops forged tokens and refresh-spam while keeping shared networks working.
- **Bounded Worker Pool vs. Unbounded Goroutines**: Async MongoDB vote writes go through a bounded channel (`VotePersister`) with synchronous fallback and shutdown draining, keeping hot-path voting fast without losing votes on shutdown.

---

## Project Structure

```text
├── docker-compose.yml          # Full local stack: MongoDB 7, Redis 7, Go backend, React + Nginx
├── README.md
├── backend/
│   ├── Dockerfile
│   ├── .env.example
│   ├── go.mod
│   ├── cmd/server/main.go      # Entrypoint, Gin router, graceful shutdown
│   └── internal/
│       ├── auth/               # bcrypt password hashing, JWT, HMAC voter tokens
│       ├── config/             # Environment loading & release validation
│       ├── handlers/           # Health, auth, poll CRUD/controls, voting & SSE
│       ├── middleware/         # CORS, RequireAuth/OptionalAuth, Redis RateLimit
│       ├── models/             # MongoDB models, request DTOs, PollView, SSEEvent
│       ├── realtime/           # Redis Pub/Sub subscriber & SSE Hub
│       └── store/              # MongoDB store, Redis Lua store, VotePersister
└── frontend/
    ├── Dockerfile
    ├── nginx.conf              # SPA routing + /api proxy (proxy_buffering off for SSE)
    ├── vercel.json             # Production SPA rewrite rules
    ├── .env.example
    └── src/
        ├── context/AuthContext.jsx
        ├── lib/                # API client + fetch SSE reader
        ├── components/         # Navbar, ShareModal (QR), PollResultsBars
        └── pages/              # HomePage, AuthPage, DashboardPage, PollPage (Vote + Stage)
```

---

## Running Locally

### Option 1: One-Command Full Stack (Recommended)

Requires **Docker Desktop** (runs MongoDB 7, Redis 7, Go backend on `:8081`, and React + Nginx on `:5173`):

```bash
docker compose up -d --build
```

- **App URL:** http://localhost:5173
- **Backend Health Check:** http://localhost:8081/api/health

### Option 2: Running Backend & Frontend Natively

1. Start MongoDB & Redis (`docker compose up -d mongodb redis`).
2. Configure and run the Go backend:
   ```bash
   cd backend
   cp .env.example .env
   go run ./cmd/server
   ```
3. Configure and run the React frontend:
   ```bash
   cd frontend
   npm install
   npm run dev
   ```

---

## Production Deployment Guide

1. **Database & Realtime**:
   - Create a free **MongoDB Atlas** cluster (`MONGO_URI`).
   - Create a free **Upstash Redis** instance (`REDIS_URL` using `rediss://...`).
2. **Backend (`/backend` on Render / Railway / Fly.io)**:
   - Deploy using `backend/Dockerfile`.
   - Set environment variables:
     - `GIN_MODE=release`
     - `MONGO_URI=<atlas-uri>`
     - `MONGO_DB=livepoll`
     - `REDIS_URL=<upstash-rediss-url>`
     - `JWT_SECRET=<random-32+-char-string>`
     - `VOTER_SECRET=<different-random-32+-char-string>`
     - `CORS_ORIGINS=https://your-frontend.vercel.app`
     - `COOKIE_SECURE=true`
3. **Frontend (`/frontend` on Vercel)**:
   - Set Root Directory to `frontend`.
   - Set `VITE_API_URL=https://your-backend.onrender.com`.
   - Deploy (`frontend/vercel.json` handles React Router fallback routes).
