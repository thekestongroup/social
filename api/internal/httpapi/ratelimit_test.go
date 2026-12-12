package httpapi

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	rl := newRateLimiter(3, time.Minute)
	base := time.Unix(1_700_000_000, 0)

	for i := range 3 {
		ok, _ := rl.Allow("u1", base.Add(time.Duration(i)*time.Second))
		if !ok {
			t.Fatalf("request %d blocked unexpectedly", i+1)
		}
	}
	ok, retry := rl.Allow("u1", base.Add(5*time.Second))
	if ok {
		t.Fatal("4th request allowed, want rate limit")
	}
	if retry < 50 || retry > 60 {
		t.Fatalf("retryAfter = %d, want 55", retry)
	}

	// Independent user is unaffected.
	if ok, _ := rl.Allow("u2", base.Add(5*time.Second)); !ok {
		t.Fatal("different user blocked unexpectedly")
	}

	// Window resets after expiry.
	if ok, _ := rl.Allow("u1", base.Add(time.Minute)); !ok {
		t.Fatal("request after window expiry blocked")
	}
}
