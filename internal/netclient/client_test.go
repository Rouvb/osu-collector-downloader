package netclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQuota(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tc := range []struct {
		h    map[string]string
		want time.Duration
	}{{map[string]string{"Retry-After": "90"}, 90 * time.Second}, {map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "1800000120"}, 120 * time.Second}, {map[string]string{"RateLimit-Remaining": "3", "RateLimit-Reset": "90"}, 30 * time.Second}, {map[string]string{"RateLimit-Remaining": "0"}, time.Minute}, {map[string]string{"Retry-After": now.Add(40 * time.Second).UTC().Format(http.TimeFormat)}, 40 * time.Second}} {
		h := http.Header{}
		for k, v := range tc.h {
			h.Set(k, v)
		}
		if got := quotaWait(h, now); got != tc.want {
			t.Fatalf("%v: %v want %v", h, got, tc.want)
		}
	}
}
func TestLimiterConcurrent(t *testing.T) {
	l := limiter{interval: 25 * time.Millisecond}
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := l.wait(context.Background()); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if time.Since(start) < 75*time.Millisecond {
		t.Fatal("rate limit bypassed")
	}
}
func TestCooldownCancellation(t *testing.T) {
	l := limiter{interval: time.Second}
	l.deferFor(time.Hour, true)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if e := l.wait(ctx); e == nil {
		t.Fatal("expected cancellation")
	}
	if l.interval != 2*time.Second {
		t.Fatal(l.interval)
	}
}
func TestNotFoundAndThrottling(t *testing.T) {
	var count atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.URL.Path == "/missing" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Retry-After", "90")
		w.WriteHeader(429)
	}))
	defer s.Close()
	c, _ := New(2*time.Second, time.Second, 3)
	defer c.Close()
	c.gate.interval = time.Millisecond
	if _, e := c.Get(context.Background(), s.URL+"/missing"); e == nil {
		t.Fatal("missing error")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, e := c.Get(ctx, s.URL+"/limited"); e == nil {
		t.Fatal("missing throttle error")
	}
	if count.Load() != 2 {
		t.Fatalf("unexpected request count %d", count.Load())
	}
	if time.Until(c.gate.next) < 80*time.Second {
		t.Fatal("did not honor Retry-After")
	}
}
func TestRejectShortInterval(t *testing.T) {
	if _, e := New(time.Second, time.Second, 2); e == nil {
		t.Fatal("allowed short interval")
	}
}

func TestSessionKeepsThrottleAcrossJobs(t *testing.T) {
	c, err := New(MinInterval, time.Second, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.gate.deferFor(time.Minute, true)
	c.SetInterval(MinInterval)
	if c.gate.interval != 4*time.Second {
		t.Fatal("lost 429 backoff")
	}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- c.gate.wait(ctx) }()
		limit := time.Now().Add(time.Second)
		for c.Waiting() == 0 && time.Now().Before(limit) {
			time.Sleep(time.Millisecond)
		}
		wait := c.Waiting()
		cancel()
		if err := <-done; err != context.Canceled || wait < 50*time.Second || c.Waiting() != 0 {
			t.Fatal(err, wait)
		}
	}
}

func TestRetryTruncatedBodyButNotConsumerError(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Length", "30")
			io.WriteString(w, "partial")
			return
		}
		io.WriteString(w, "complete")
	}))
	defer server.Close()
	client, err := New(MinInterval, 3*time.Second, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.gate.interval = time.Millisecond
	var bodies []string
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = Read(ctx, client, server.URL, func(r *http.Response) error {
		b, err := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		return err
	})
	if err != nil || len(bodies) != 2 || bodies[0] != "partial" || bodies[1] != "complete" {
		t.Fatal(err, bodies)
	}
	disk := errors.New("disk write failed")
	err = Read(ctx, client, server.URL, func(r *http.Response) error { return disk })
	if !errors.Is(err, disk) || calls.Load() != 3 {
		t.Fatal(err, calls.Load())
	}
}
