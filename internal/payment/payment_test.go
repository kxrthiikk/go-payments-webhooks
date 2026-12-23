package payment

import "testing"

func TestTransitions(t *testing.T) {
	tests := []struct {
		name    string
		from    Status
		to      Status
		wantErr bool
	}{
		{"pending to succeeded", StatusPending, StatusSucceeded, false},
		{"pending to failed", StatusPending, StatusFailed, false},
		{"pending to pending", StatusPending, StatusPending, true},
		{"succeeded to failed (late duplicate)", StatusSucceeded, StatusFailed, true},
		{"succeeded to succeeded", StatusSucceeded, StatusSucceeded, true},
		{"failed to succeeded", StatusFailed, StatusSucceeded, true},
		{"failed to pending", StatusFailed, StatusPending, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New("pay_1", 10000, "INR", "merch_1")
			p.Status = tt.from
			err := p.Transition(tt.to)
			if tt.wantErr && err == nil {
				t.Fatalf("expected error for %s -> %s, got nil", tt.from, tt.to)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error for %s -> %s: %v", tt.from, tt.to, err)
			}
			if !tt.wantErr && p.Status != tt.to {
				t.Fatalf("status = %s, want %s", p.Status, tt.to)
			}
			if tt.wantErr && p.Status != tt.from {
				t.Fatalf("status changed on rejected transition: %s", p.Status)
			}
		})
	}
}
