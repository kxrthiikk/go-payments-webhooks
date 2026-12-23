# Go Learning Plan — Karthik (PHP/Yii2 → Go backend)

Goal: job-ready Go backend for European fintech, built on existing payments experience.
Pace assumption: ~1 hour/day. Adjust weeks, not order.

## Phase 0 — Setup (Day 1)
- Install Go, VS Code Go extension, Docker
- Run the scaffolded webhook service, run its tests
- Learn: `go run`, `go test`, `go mod`, gofmt

## Phase 1 — Go language core (Week 1–2)
PHP → Go mapping focus:
- Types, structs (vs PHP classes/arrays), pointers
- Interfaces (implicit — no `implements`)
- Error handling: `if err != nil` (no exceptions)
- Slices/maps, goroutines + channels (concurrency — Go's superpower)
- Packages and modules
Exercise: rewrite a small PHP utility (e.g. EMI/fee calculator) in Go with tests.

## Phase 2 — HTTP APIs (Week 3)
- net/http, routing, JSON encode/decode, middleware
- HMAC webhook signature verification (already in scaffold — read and extend it)
- Idempotency keys, payment state machine
Milestone: explain every file in the scaffold without looking.

## Phase 3 — Data layer (Week 4)
- PostgreSQL with pgx/sqlc, migrations
- Transactions, unique constraints for idempotency at DB level
- Replace in-memory store with Postgres implementation of same interface

## Phase 4 — Production concerns (Week 5–6)
- Retry queue with exponential backoff, dead-letter handling
- Structured logging (slog), config via env, graceful shutdown
- Docker + docker-compose, GitHub Actions CI
- OpenAPI spec, README with architecture diagram

## Phase 5 — Portfolio polish (Week 7)
- Deploy (Fly.io/Render free tier), live demo URL
- Load test basics (k6), benchmark note in README
- Add project to portfolio + CV as "Go (personal project)"
- German README section (signals intent to German employers)

## Phase 6 — Next stacks (after Go)
1. AI agent project: Python + FastAPI, RAG, tool-calling, evals (finish MeetNote AI)
2. TypeScript/Node real-time service: WebSockets, Redis queues

## Interview readiness checklist
- [ ] Explain goroutines vs PHP request model
- [ ] Explain idempotency + exactly-once illusion in webhooks
- [ ] Explain state machine transitions and invalid-transition handling
- [ ] Whiteboard: payment webhook flow with retries and reconciliation
