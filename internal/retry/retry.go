// Package retry delivers events downstream with exponential backoff.
//
// PHP mapping: your cron/queue retry loop for failed merchant callbacks.
// In Go this is a goroutine + channel instead of a separate worker
// process. Roadmap step: replace the channel with Redis Streams / SQS so
// retries survive restarts.
package retry

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Job is one downstream delivery attempt series.
type Job struct {
	PaymentID string
	Event     string
	Attempts  int
}

// DeliverFunc simulates (later: performs) the downstream HTTP call.
// Return an error to trigger a retry.
type DeliverFunc func(ctx context.Context, job Job) error

// Queue is a simple in-process retry queue.
type Queue struct {
	jobs       chan Job
	deliver    DeliverFunc
	maxRetries int
	baseDelay  time.Duration
	log        *slog.Logger
	wg         sync.WaitGroup
}

// New creates a Queue. baseDelay is the first backoff; each retry doubles it.
func New(deliver DeliverFunc, maxRetries int, baseDelay time.Duration, log *slog.Logger) *Queue {
	return &Queue{
		jobs: make(chan Job, 128), deliver: deliver,
		maxRetries: maxRetries, baseDelay: baseDelay, log: log,
	}
}

// Enqueue adds a job without blocking the webhook handler.
// Providers expect a fast 200 — never do downstream work inline.
func (q *Queue) Enqueue(job Job) {
	select {
	case q.jobs <- job:
	default:
		q.log.Error("retry queue full, dropping job", "payment_id", job.PaymentID)
	}
}

// Run processes jobs until ctx is cancelled. Call in a goroutine.
func (q *Queue) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-q.jobs:
			q.wg.Add(1)
			go func(j Job) {
				defer q.wg.Done()
				q.process(ctx, j)
			}(job)
		}
	}
}

func (q *Queue) process(ctx context.Context, job Job) {
	delay := q.baseDelay
	for attempt := 1; attempt <= q.maxRetries; attempt++ {
		job.Attempts = attempt
		if err := q.deliver(ctx, job); err == nil {
			q.log.Info("downstream delivery succeeded",
				"payment_id", job.PaymentID, "event", job.Event, "attempt", attempt)
			return
		} else {
			q.log.Warn("downstream delivery failed, will retry",
				"payment_id", job.PaymentID, "attempt", attempt, "error", err)
		}
		if attempt == q.maxRetries {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay *= 2 // exponential backoff: 1s, 2s, 4s, 8s, ...
	}
	q.log.Error("downstream delivery exhausted retries",
		"payment_id", job.PaymentID, "event", job.Event, "attempts", q.maxRetries)
}

// Wait blocks until in-flight jobs finish (used in tests/shutdown).
func (q *Queue) Wait() { q.wg.Wait() }
