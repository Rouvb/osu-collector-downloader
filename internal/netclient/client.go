// Package netclient implements a shared request-start limiter, including retries
// and redirects. Workers may overlap transfers, not bypass the request quota.
package netclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const MinInterval = 2 * time.Second
const attempts = 4

var ErrNotFound = errors.New("HTTP 404")

type limiter struct {
	mu       sync.Mutex
	interval time.Duration
	backoff  time.Duration
	waiters  int
	next     time.Time
}

func (l *limiter) wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		now := time.Now()
		delay := l.next.Sub(now)
		if delay <= 0 {
			l.next = now.Add(l.interval)
			l.mu.Unlock()
			return nil
		}
		l.waiters++
		l.mu.Unlock()
		t := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			t.Stop()
		case <-t.C:
		}
		l.mu.Lock()
		l.waiters--
		l.mu.Unlock()
	}
}
func (l *limiter) deferFor(d time.Duration, slow bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if slow {
		l.interval = max(l.interval, min(60*time.Second, l.interval*2))
		l.backoff = l.interval
		d = max(d, l.interval)
	}
	next := time.Now().Add(d)
	if next.After(l.next) {
		l.next = next
	}
}
func seconds(n float64) time.Duration {
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	if n >= float64(math.MaxInt64)/float64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(n * float64(time.Second))
}
func retryAfter(s string, now time.Time) time.Duration {
	if n, e := strconv.ParseFloat(strings.TrimSpace(s), 64); e == nil {
		return seconds(n)
	}
	if t, e := http.ParseTime(s); e == nil {
		return max(0, t.Sub(now))
	}
	return 0
}
func quotaWait(h http.Header, now time.Time) time.Duration {
	d := retryAfter(h.Get("Retry-After"), now)
	for _, p := range []string{"RateLimit-", "X-RateLimit-"} {
		n, e := strconv.Atoi(h.Get(p + "Remaining"))
		if e != nil {
			continue
		}
		raw := h.Get(p + "Reset")
		reset := retryAfter(raw, now)
		if v, e := strconv.ParseFloat(raw, 64); e == nil && v >= 1e9 {
			reset = seconds(v - float64(now.Unix()))
		}
		if n <= 0 {
			if reset == 0 {
				reset = time.Minute
			}
			d = max(d, reset)
		} else {
			d = max(d, reset/time.Duration(n))
		}
	}
	return d
}

type Client struct {
	http *http.Client
	gate limiter
}

type Getter interface {
	Get(context.Context, string) (*http.Response, error)
}

// Read runs consume inside the request retry budget. The consumer must start
// from scratch on each call. Only a failed network read warrants a retry, not a
// parse error, local write failure or exceeded size limit.
func Read(ctx context.Context, cl Getter, url string, consume func(*http.Response) error) error {
	if c, ok := cl.(*Client); ok {
		_, err := c.get(ctx, url, consume)
		return err
	}
	resp, err := cl.Get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return consume(resp)
}

type responseBody struct {
	io.ReadCloser
	failure error
}

func (r *responseBody) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		r.failure = err
	}
	return n, err
}

func New(interval, timeout time.Duration, workers int) (*Client, error) {
	if interval < MinInterval || timeout <= 0 || workers < 1 {
		return nil, errors.New("invalid client configuration (interval >= 2s)")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = workers
	tr.MaxConnsPerHost = workers
	tr.MaxIdleConns = max(16, workers*4)
	tr.ResponseHeaderTimeout = 30 * time.Second
	return &Client{http: &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, gate: limiter{interval: interval}}, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }

// SetInterval changes the user's preference between jobs without forgetting
// the server's existing deadline or a reduced rate imposed after HTTP 429.
func (c *Client) SetInterval(d time.Duration) {
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	c.gate.interval = max(MinInterval, d, c.gate.backoff)
}

func (c *Client) Waiting() time.Duration {
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	if c.gate.waiters == 0 {
		return 0
	}
	return max(0, time.Until(c.gate.next))
}

// Pacing includes any rate reduction following a 429, and the earliest
// permitted start for a subsequent request, even during an active transfer.
func (c *Client) Pacing() (interval, delay time.Duration) {
	c.gate.mu.Lock()
	defer c.gate.mu.Unlock()
	return c.gate.interval, max(0, time.Until(c.gate.next))
}

// Get returns the successful response; caller owns Body and must close it.
func (c *Client) Get(ctx context.Context, url string) (*http.Response, error) {
	return c.get(ctx, url, nil)
}

func (c *Client) get(ctx context.Context, url string, consume func(*http.Response) error) (*http.Response, error) {
	for redirects := 0; redirects <= 5; redirects++ {
		resp, err := c.request(ctx, url, consume)
		if err != nil {
			return nil, err
		}
		switch resp.StatusCode {
		case 200:
			return resp, nil
		case 301, 302, 303, 307, 308:
			target, e := resp.Location()
			resp.Body.Close()
			if e != nil || target.Scheme != "https" {
				return nil, fmt.Errorf("invalid or non-HTTPS redirect from %s", url)
			}
			url = target.String()
		default:
			resp.Body.Close()
			if resp.StatusCode == 404 {
				return nil, fmt.Errorf("%w: %s", ErrNotFound, url)
			}
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, url)
		}
	}
	return nil, errors.New("too many redirects")
}
func (c *Client) request(ctx context.Context, url string, consume func(*http.Response) error) (*http.Response, error) {
	var last error
	for i := 0; i < attempts; i++ {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("User-Agent", "osu-collector-downloader-go/1.0")
		if e = c.gate.wait(ctx); e != nil {
			return nil, e
		}
		r, e := c.http.Do(req)
		throttled := false
		if e != nil {
			last = e
		} else {
			c.gate.deferFor(quotaWait(r.Header, time.Now()), false)
			s := r.StatusCode
			switch {
			case s == http.StatusOK && consume != nil:
				body := &responseBody{ReadCloser: r.Body}
				r.Body = body
				err := consume(r)
				body.Close()
				if body.failure == nil || !errors.Is(err, body.failure) {
					return r, err
				}
				last = body.failure
			case s == 408 || s == 429 || s >= 500 && s < 600:
				r.Body.Close()
				last = fmt.Errorf("HTTP %d", s)
				throttled = s == 429
			default:
				return r, nil
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		delay := 5 * time.Second
		if throttled {
			delay = time.Minute
		}
		c.gate.deferFor(delay*time.Duration(1<<i), throttled)
		if i+1 < attempts {
			log.Printf("request failed (%v); retry %d/%d after shared cooldown", last, i+2, attempts)
		}
	}
	c.gate.mu.Lock()
	wait := math.Ceil(time.Until(c.gate.next).Seconds())
	c.gate.mu.Unlock()
	return nil, fmt.Errorf("%s after %d attempts: %w. Wait at least %.0fs before resuming", url, attempts, last, wait)
}
