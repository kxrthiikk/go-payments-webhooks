package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kxrthiikk/go-payments-webhooks/internal/store"
	"github.com/kxrthiikk/go-payments-webhooks/internal/webhook"
)

const testSecret = "test-secret"

func newTestServer() http.Handler {
	srv := &Server{
		Store:         store.NewMemoryStore(),
		WebhookSecret: testSecret,
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return srv.Routes()
}

func postWebhook(t *testing.T, h http.Handler, body, idempotencyKey string, sign bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/payments", strings.NewReader(body))
	if sign {
		req.Header.Set("X-Webhook-Signature", webhook.Sign(testSecret, []byte(body)))
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWebhookIdempotency(t *testing.T) {
	h := newTestServer()
	body := `{"payment_id":"pay_1","amount":10000,"currency":"INR","merchant_id":"merch_1","status":"succeeded"}`

	first := postWebhook(t, h, body, "key-1", true)
	if first.Code != http.StatusCreated {
		t.Fatalf("first delivery: got %d, want 201; body=%s", first.Code, first.Body)
	}
	second := postWebhook(t, h, body, "key-1", true)
	if second.Code != http.StatusOK {
		t.Fatalf("duplicate delivery: got %d, want 200; body=%s", second.Code, second.Body)
	}
	if !strings.Contains(second.Body.String(), `"duplicate":true`) {
		t.Fatalf("duplicate flag missing: %s", second.Body)
	}
}

func TestWebhookRejectsBadSignatureAndMissingKey(t *testing.T) {
	h := newTestServer()
	body := `{"payment_id":"pay_2","amount":500,"currency":"INR","merchant_id":"m","status":"failed"}`

	if rec := postWebhook(t, h, body, "key-2", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned: got %d, want 401", rec.Code)
	}
	if rec := postWebhook(t, h, body, "", true); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing idempotency key: got %d, want 400", rec.Code)
	}
}

func TestWebhookRejectsInvalidTransitionAndGetPayment(t *testing.T) {
	h := newTestServer()
	ok := `{"payment_id":"pay_3","amount":700,"currency":"INR","merchant_id":"m","status":"succeeded"}`
	if rec := postWebhook(t, h, ok, "key-3", true); rec.Code != http.StatusCreated {
		t.Fatalf("setup: got %d; body=%s", rec.Code, rec.Body)
	}
	// New idempotency key, same payment, terminal-state flip -> 409.
	flip := `{"payment_id":"pay_3","amount":700,"currency":"INR","merchant_id":"m","status":"failed"}`
	if rec := postWebhook(t, h, flip, "key-4", true); rec.Code != http.StatusConflict {
		t.Fatalf("invalid transition: got %d, want 409; body=%s", rec.Code, rec.Body)
	}

	req := httptest.NewRequest(http.MethodGet, "/payments/pay_3", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"succeeded"`) {
		t.Fatalf("get payment: got %d body=%s", rec.Code, rec.Body)
	}

	req = httptest.NewRequest(http.MethodGet, "/payments/nope", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing payment: got %d, want 404", rec.Code)
	}
}
