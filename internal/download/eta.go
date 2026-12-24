package download

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// Estimator belongs to one batch. Only transfers that reach the mirror and
// pass verification contribute to the average cost of future sets.
type Estimator struct {
	mu                 sync.Mutex
	remaining, workers int
	average            time.Duration
	active             map[int64]*meter
}

type meter struct {
	start    time.Time
	size     int64
	received atomic.Int64
}

func NewEstimator(sets, workers int) *Estimator {
	return &Estimator{remaining: sets, workers: max(1, workers), active: make(map[int64]*meter)}
}

// Write counts streamed bytes without retaining or copying the archive.
func (m *meter) Write(p []byte) (int, error) {
	m.received.Add(int64(len(p)))
	return len(p), nil
}

func (e *Estimator) begin(id, size int64, now time.Time) *meter {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := &meter{start: now, size: size}
	e.active[id] = m
	return m
}

func (e *Estimator) discard(id int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.active, id)
}

func (e *Estimator) finish(r Result, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.remaining--
	m := e.active[r.SetID]
	delete(e.active, r.SetID)
	if m == nil || r.Err != nil {
		return
	}
	d := now.Sub(m.start)
	if e.average == 0 {
		e.average = d
	} else {
		e.average += (d - e.average) / 4
	}
}

// SecondsLeft returns zero until there is a usable sample. The request limiter
// spaces starts across the entire pool, even when several transfers overlap.
func (e *Estimator) SecondsLeft(now time.Time, interval, wait time.Duration) int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.remaining <= 0 {
		return 0
	}
	typical := e.average.Seconds()
	first := math.Inf(1)
	var last, work, projected float64
	var samples int
	delay := wait.Seconds()
	for _, m := range e.active {
		elapsed := max(0, now.Sub(m.start).Seconds())
		left := max(0, typical-elapsed)
		n := m.received.Load()
		if elapsed >= 0.5 && n > 0 && n < m.size {
			left = elapsed * float64(m.size-n) / float64(n)
			projected += elapsed + left
			samples++
		}
		first = min(first, left)
		last = max(last, left)
		work += left
		// A transfer can use up some or all of its own request interval.
		delay = max(delay, interval.Seconds()-elapsed)
	}
	queued := e.remaining - len(e.active)
	if queued <= 0 {
		return int64(math.Ceil(last))
	}
	if typical == 0 {
		if samples == 0 {
			return 0
		}
		typical = projected / float64(samples)
	}

	// The next request can start once both a worker and the server are ready.
	if len(e.active) >= e.workers {
		delay = max(delay, first)
	}
	cadence := max(interval.Seconds(), typical/float64(e.workers))
	finish := delay + float64(queued-1)*cadence + typical
	work += float64(queued) * typical
	return int64(math.Ceil(max(finish, last, work/float64(e.workers))))
}
