// Package webhook verifies provider webhook signatures.
//
// Same pattern as Razorpay/Stripe in your PHP work:
// signature = hex(HMAC-SHA256(secret, raw_body))
// The comparison MUST be constant-time (hmac.Equal), never ==, to avoid
// timing attacks. Always verify against the RAW body bytes, before JSON
// parsing — re-serialised JSON will not match.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrBadSignature is returned when verification fails.
var ErrBadSignature = errors.New("webhook signature verification failed")

// Sign computes the signature for a payload. Exported for tests and for
// simulating a provider locally with curl.
func Sign(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify checks header (optionally "sha256=<hex>") against payload.
func Verify(secret string, payload []byte, header string) error {
	header = strings.TrimSpace(strings.TrimPrefix(header, "sha256="))
	if header == "" {
		return ErrBadSignature
	}
	got, err := hex.DecodeString(header)
	if err != nil {
		return ErrBadSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrBadSignature
	}
	return nil
}
