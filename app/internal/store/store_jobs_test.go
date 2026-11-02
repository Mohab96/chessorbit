package store

import (
	"math"
	"testing"
)

func TestRetryDelaySeconds(t *testing.T) {
	got := retryDelaySeconds(`Please retry in 11h27m16.940322971s.`)
	want := 11*60*60 + 27*60 + 16.940322971
	if math.Abs(got-want) > 0.001 {
		t.Fatalf("retryDelaySeconds() = %v, want %v", got, want)
	}
	if got := retryDelaySeconds("provider returned 500"); got != 0 {
		t.Fatalf("retryDelaySeconds() = %v for message without retry delay, want 0", got)
	}
}
