package webhook

import "testing"

func TestVerify(t *testing.T) {
	secret := "test-secret"
	payload := []byte(`{"payment_id":"pay_1","status":"succeeded"}`)
	valid := Sign(secret, payload)

	tests := []struct {
		name    string
		secret  string
		payload []byte
		header  string
		wantErr bool
	}{
		{"valid signature", secret, payload, valid, false},
		{"valid with sha256 prefix", secret, payload, "sha256=" + valid, false},
		{"wrong secret", "other-secret", payload, valid, true},
		{"tampered payload", secret, []byte(`{"payment_id":"pay_1","status":"failed"}`), valid, true},
		{"empty header", secret, payload, "", true},
		{"not hex", secret, payload, "zzzz", true},
		{"truncated signature", secret, payload, valid[:len(valid)-2], true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Verify(tt.secret, tt.payload, tt.header)
			if tt.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
