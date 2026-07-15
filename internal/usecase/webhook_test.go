package usecase

import (
	"strings"
	"testing"
)

func TestNextRetrySchedule(t *testing.T) {
	for i := range BackoffSchedule {
		d, terminal := NextRetry(i)
		if terminal {
			t.Fatalf("attempt %d unexpectedly terminal", i)
		}
		if d != BackoffSchedule[i] {
			t.Fatalf("attempt %d: got %v want %v", i, d, BackoffSchedule[i])
		}
	}
	if _, terminal := NextRetry(len(BackoffSchedule)); !terminal {
		t.Fatal("expected terminal after schedule exhausted")
	}
}

func TestSignatureHeader(t *testing.T) {
	h := SignatureHeader("whsec_test", 1752489600, []byte(`{"demo":true}`))
	if !strings.HasPrefix(h, "t=1752489600, v1=") {
		t.Fatalf("unexpected header shape: %s", h)
	}
	if len(strings.TrimPrefix(h, "t=1752489600, v1=")) != 64 {
		t.Fatalf("v1 must be 64 hex chars: %s", h)
	}
	if h != SignatureHeader("whsec_test", 1752489600, []byte(`{"demo":true}`)) {
		t.Fatal("signature must be deterministic")
	}
}
