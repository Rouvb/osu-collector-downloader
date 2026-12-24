package download

import (
	"errors"
	"testing"
	"time"
)

func TestETAFirstTransferAndRetry(t *testing.T) {
	now := time.Unix(1, 0)
	e := NewEstimator(1, 1)
	m := e.begin(7, 100, now)
	m.Write(make([]byte, 25))
	if got := e.SecondsLeft(now.Add(2*time.Second), 10*time.Second, 0); got != 6 {
		t.Fatalf("quarter received in 2s, got %ds left", got)
	}
	m.Write(make([]byte, 50))
	if got := e.SecondsLeft(now.Add(6*time.Second), 10*time.Second, 0); got != 2 {
		t.Fatalf("last set should not incur another request, got %ds", got)
	}
	e.discard(7)
	m = e.begin(7, -1, now.Add(10*time.Second))
	m.Write(make([]byte, 50))
	if got := e.SecondsLeft(now.Add(11*time.Second), 2*time.Second, 0); got != 0 {
		t.Fatalf("unknown size reused partial sample: %d", got)
	}
	e.finish(Result{SetID: 7, State: "downloaded"}, now.Add(12*time.Second))
	if got := e.SecondsLeft(now.Add(12*time.Second), 2*time.Second, time.Minute); got != 0 {
		t.Fatal("completed batch still has an ETA")
	}
}

func TestETACacheFailureAndCooldown(t *testing.T) {
	now := time.Unix(1, 0)
	e := NewEstimator(7, 1)
	e.finish(Result{SetID: 1, State: "cached"}, now)
	e.finish(Result{SetID: 2, State: "downloaded"}, now) // local video removal
	e.begin(3, 100, now)
	e.finish(Result{SetID: 3, Err: errors.New("invalid")}, now.Add(time.Minute))
	if got := e.SecondsLeft(now, 2*time.Second, 0); got != 0 {
		t.Fatalf("estimated from local or failed set: %d", got)
	}
	e.begin(4, -1, now)
	now = now.Add(4 * time.Second)
	e.finish(Result{SetID: 4, State: "downloaded"}, now)
	// Three sets at four seconds each, with a one-off 60s cooldown.
	if got := e.SecondsLeft(now, 2*time.Second, time.Minute); got != 72 {
		t.Fatal(got)
	}
	if got := e.SecondsLeft(now, 10*time.Second, 5*time.Second); got != 29 {
		t.Fatal(got)
	}
	e.begin(5, -1, now)
	// 3s left for the current transfer overlaps the next 9s request delay.
	if got := e.SecondsLeft(now.Add(time.Second), 10*time.Second, 0); got != 23 {
		t.Fatal(got)
	}
}

func TestETAParallelWorkAndSharedInterval(t *testing.T) {
	now := time.Unix(1, 0)
	e := NewEstimator(5, 2)
	e.begin(1, 100, now)
	now = now.Add(8 * time.Second)
	e.finish(Result{SetID: 1, State: "downloaded"}, now)
	e.begin(2, 100, now)
	// Two workers start at 0s and 2s, then 8s and 10s. The last finishes at 18s.
	if got := e.SecondsLeft(now, 2*time.Second, 0); got != 18 {
		t.Fatal(got)
	}
	// The global request interval remains in force even with a free worker.
	if got := e.SecondsLeft(now, 10*time.Second, 0); got != 38 {
		t.Fatal(got)
	}
}
