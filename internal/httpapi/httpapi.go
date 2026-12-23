// Package httpapi wires HTTP handlers to the domain packages.
//
// PHP mapping: Yii2 controllers + routing. Go stdlib ServeMux (1.22+)
// supports method+path patterns like "POST /webhooks/payments" and
// "GET /payments/{id}", so no framework is needed to start.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/kxrthiikk/go-payments-webhooks/internal/payment"
	"github.com/kxrthiikk/go-payments-webhooks/internal/retry"
	"github.com/kxrthiikk/go-payments-webhooks/internal/store"
	"github.com/kxrthiikk/go-payments-webhooks/internal/webhook"
)

// Server holds handler dependencies.
type Server struct {
	Store         store.Store
	Queue         *retry.Queue
	WebhookSecret string
	Log           *slog.Logger
}

// webhookEvent is the provider payload we accept.
type webhookEvent struct {
	PaymentID  string         `json:"payment_id"`
	Amount     int64          `json:"amount"`
	Currency   string         `json:"currency"`
	MerchantID string         `json:"merchant_id"`
	Status     payment.Status `json:"status"` // succeeded | failed
}

// Routes returns the HTTP handler with all routes registered.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /webhooks/payments", s.paymentWebhook)
	mux.HandleFunc("GET /payments/{id}", s.getPayment)
	return s.logRequests(mux)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) getPayment(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.Get(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "payment not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// paymentWebhook flow:
//  1. Read RAW body, verify HMAC signature (401 if bad).
//  2. Require Idempotency-Key header (400 if missing).
//  3. Claim the key: duplicates return the original payment, unprocessed.
//  4. Create payment (pending) and transition to succeeded/failed.
//     Invalid transitions are rejected with 409.
//  5. Enqueue downstream delivery (async, with retries) and return fast.
func (s *Server) paymentWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot read body"})
		return
	}
	if err := webhook.Verify(s.WebhookSecret, body, r.Header.Get("X-Webhook-Signature")); err != nil {
		s.Log.Warn("rejected webhook: bad signature", "remote", r.RemoteAddr)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key header required"})
		return
	}

	var ev webhookEvent
	if err := json.Unmarshal(body, &ev); err != nil || ev.PaymentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	if existingID, dup := s.Store.ClaimIdempotencyKey(idempotencyKey, ev.PaymentID); dup {
		s.Log.Info("duplicate webhook ignored", "idempotency_key", idempotencyKey, "payment_id", existingID)
		if p, err := s.Store.Get(existingID); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"duplicate": true, "payment": p})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"duplicate": true, "payment_id": existingID})
		return
	}

	// Existing payment? Apply transition to it (rejects invalid ones).
	// New payment? Create pending, then transition.
	p, err := s.Store.Get(ev.PaymentID)
	if errors.Is(err, store.ErrNotFound) {
		p = payment.New(ev.PaymentID, ev.Amount, ev.Currency, ev.MerchantID)
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if err := p.Transition(ev.Status); err != nil {
		s.Log.Warn("rejected invalid transition", "payment_id", ev.PaymentID, "error", err)
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := s.Store.Save(p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if s.Queue != nil {
		s.Queue.Enqueue(retry.Job{PaymentID: p.ID, Event: "payment." + string(p.Status)})
	}
	s.Log.Info("payment webhook processed", "payment_id", p.ID, "status", p.Status)
	writeJSON(w, http.StatusCreated, map[string]any{"duplicate": false, "payment": p})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Log.Info("http request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
