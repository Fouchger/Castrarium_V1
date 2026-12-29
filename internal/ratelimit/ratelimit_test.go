package ratelimit

import (
	"strconv"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }

	if !l.Take("a") || !l.Take("a") {
		t.Fatal("first two attempts must pass")
	}
	if l.Take("a") {
		t.Fatal("third attempt must be refused")
	}
	if !l.Take("b") {
		t.Fatal("keys are independent")
	}
	l.Refund("a")
	if !l.Take("a") {
		t.Fatal("a refunded attempt is available again")
	}
	now = now.Add(time.Minute)
	if !l.Take("a") {
		t.Fatal("the window must expire")
	}
}

// Many distinct keys inside one window cannot grow the limiter without bound.
func TestKeysStayBounded(t *testing.T) {
	l := New(5, time.Hour)
	for i := range maxKeys + 500 {
		l.Take(strconv.Itoa(i))
	}
	if len(l.hits) > maxKeys {
		t.Fatalf("%d keys held, cap is %d", len(l.hits), maxKeys)
	}
}
