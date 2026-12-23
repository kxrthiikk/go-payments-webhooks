# go-payments-webhooks

A payments webhook service in Go, handling real production concerns from
payment-gateway work: signed webhooks, idempotency, payment state machines,
and retrying downstream merchant callbacks.

**Stdlib only.** No external dependencies, so it compiles and tests offline.

## What it does

| Endpoint | Description |
|---|---|
| `POST /webhooks/payments` | Receive a provider webhook. Verifies HMAC-SHA256 signature, deduplicates via `Idempotency-Key`, applies the payment state machine, enqueues downstream delivery with exponential-backoff retries. |
| `GET /payments/{id}` | Fetch a payment. |
| `GET /health` | Liveness check. |

### Webhook flow

1. Read the **raw** body, verify `X-Webhook-Signature` =
   `hex(HMAC-SHA256(secret, raw_body))` with a constant-time compare.
   Bad signature → `401`.
2. Require an `Idempotency-Key` header. Missing → `400`.
3. Claim the key. A duplicate delivery returns the original payment with
   `"duplicate": true` and does **not** reprocess.
4. Create the payment as `pending`, then transition to `succeeded`/`failed`.
   The state machine rejects invalid transitions (e.g. a late duplicate
   trying `succeeded -> failed`) with `409`.
5. Enqueue downstream delivery (async goroutine, backoff 1s→2s→4s→8s,
   max 5 attempts) and return fast — providers expect a quick 200.

Amounts are integer minor units (paise/cents), never floats.

## Run it

```bash
WEBHOOK_SECRET=dev-secret go run ./cmd/server
```

Send a signed webhook (signature computed like a real provider would):

```bash
BODY='{"payment_id":"pay_1","amount":10000,"currency":"INR","merchant_id":"merch_1","status":"succeeded"}'
SIG=$(printf %s "$BODY" | openssl dgst -sha256 -hmac "dev-secret" | awk '{print $2}')
curl -i -X POST localhost:8080/webhooks/payments \
  -H "X-Webhook-Signature: $SIG" -H "Idempotency-Key: key-1" -d "$BODY"
# Send it again with the same key -> 200 {"duplicate":true,...}
curl localhost:8080/payments/pay_1
curl localhost:8080/health
```

Watch the logs: downstream delivery is simulated to fail once, so you will
see a retry with backoff, then success.

## Test it

```bash
go vet ./...
go test ./...
```

Table-driven tests cover signature verification (valid, tampered, wrong
secret, malformed), every state-machine transition, idempotent redelivery,
and invalid-transition rejection over HTTP.

## Architecture

```
cmd/server/          entrypoint: config, wiring, graceful shutdown
internal/payment/    Payment model + state machine (pending->succeeded/failed)
internal/webhook/    HMAC signature sign/verify
internal/store/      Store interface + in-memory implementation
internal/retry/      goroutine + channel retry queue, exponential backoff
internal/httpapi/    handlers (stdlib ServeMux, method+path patterns)
```

The `store.Store` interface is the key seam: handlers depend on the
interface, so swapping the in-memory map for Postgres touches one package.

## Roadmap

1. **Postgres store** — implement `store.Store` with `database/sql` + pgx;
   idempotency via `INSERT ... ON CONFLICT DO NOTHING`. Schema in
   `docker-compose.yml` service already waiting.
2. **Real downstream delivery** — HTTP POST to merchant callback URL with
   its own signature, timeout, and per-merchant config.
3. **Redis queue** — move retries out of process (Redis Streams) so they
   survive restarts; add a dead-letter queue after max attempts.
4. **OpenAPI spec** — document the API, generate a client.
5. **CI** — `.github/workflows/ci.yml` already runs vet + tests on push.
6. **Observability** — request IDs, Prometheus metrics (webhooks received,
   duplicates, retry exhaustion), tracing.
7. **Reconciliation job** — nightly compare provider settlement file vs
   local payments; flag mismatches.

## Docker

```bash
docker compose up --build   # app on :8080, postgres on :5432 (placeholder)
```
