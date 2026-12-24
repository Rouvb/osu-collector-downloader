// Package desktop runs one cancellable job per window. The collection, scan
// cache and network schedule survive individual preview and download jobs.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/download"
	"osu-collector-downloader/internal/fsutil"
	"osu-collector-downloader/internal/netclient"
	"osu-collector-downloader/internal/platform"
	"osu-collector-downloader/internal/songs"
)

type Request struct {
	Collection string   `json:"collection"`
	Options    Settings `json:"options"`
	Download   bool     `json:"download"`
	Open       bool     `json:"open"`
}

type Row struct {
	ID   string   `json:"id"`
	Maps []string `json:"maps"`
}

type Preview struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Total       int    `json:"total"`
	Skipped     int    `json:"skipped"`
	Installed   int    `json:"installed"`
	Unreadable  int    `json:"unreadable"`
	Unsubmitted int    `json:"unsubmitted"`
	Pending     int    `json:"pending"`
	Rows        []Row  `json:"rows"`
}

type Change struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// Status carries the full table once after each scan, then only row changes.
type Status struct {
	Running    bool     `json:"running"`
	Stopped    bool     `json:"stopped"`
	Phase      string   `json:"phase"`
	Scanned    int      `json:"scanned"`
	Wait       int64    `json:"wait"`
	ETASeconds int64    `json:"etaSeconds,omitempty"`
	Preview    *Preview `json:"preview,omitempty"`
	Changes    []Change `json:"changes,omitempty"`
	Error      string   `json:"error"`
}

type transport interface {
	collector.Getter
	SetInterval(time.Duration)
	Waiting() time.Duration
	Pacing() (time.Duration, time.Duration)
}

type Session struct {
	client transport
	open   func(string) error
	index  songs.Index

	mu         sync.Mutex
	cancel     context.CancelFunc
	done       chan struct{}
	closed     bool
	status     Status
	eta        *download.Estimator
	collection collector.Collection
	source     string
	installed  songs.Installed
}

func New(client *netclient.Client) *Session {
	return &Session{client: client, open: platform.Open}
}

func (s *Session) Start(req Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.cancel != nil {
		return errors.New("the window is closing or a job is already running")
	}
	id, err := collector.ParseID(req.Collection)
	if err != nil {
		return err
	}
	opt := req.Options
	if _, ok := download.Mirrors[opt.Mirror]; !ok || opt.Interval < 2 || opt.Interval > 3600 {
		return errors.New("select a mirror and a request interval between 2 and 3600 seconds")
	}
	dir, err := fsutil.Absolute(opt.Output)
	if err != nil {
		return err
	}
	source := ""
	if opt.SkipInstalled {
		source = strings.TrimSpace(opt.Songs)
		if source == "" {
			return errors.New("choose a Songs folder or disable Skip installed")
		}
	}
	phase := "loading"
	if req.Download {
		if s.collection.ID != id || source != s.source {
			return errors.New("reload the collection before downloading")
		}
		phase = "preparing"
	} else {
		s.collection = collector.Collection{}
		s.installed = songs.Installed{}
	}
	s.client.SetInterval(time.Duration(opt.Interval) * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	s.status = Status{Running: true, Phase: phase}
	s.eta = nil
	go func() {
		defer cancel()
		err := s.run(ctx, req, id, dir, source)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.status.Running = false
		s.status.Stopped = ctx.Err() != nil
		if err != nil && !s.status.Stopped {
			s.status.Error = err.Error()
		}
		s.cancel = nil
		close(s.done)
	}()
	return nil
}

func (s *Session) Poll() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.status
	s.status.Preview, s.status.Changes = nil, nil
	if state.Running {
		wait := s.client.Waiting()
		state.Wait = int64(math.Ceil(wait.Seconds()))
		if state.Phase == "downloading" && s.eta != nil {
			interval, next := s.client.Pacing()
			// A request awaiting headers already owns its time slot. Only
			// carry over longer server-imposed delays into subsequent slots.
			if next > interval {
				wait = next
			}
			state.ETASeconds = s.eta.SecondsLeft(time.Now(), interval, wait)
		}
	}
	return state
}

func (s *Session) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Session) Close() {
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (s *Session) Export(path string) (int, error) {
	s.mu.Lock()
	i, busy := s.installed, s.cancel != nil
	s.mu.Unlock()
	if busy || len(i.IDs) == 0 {
		return 0, errors.New("scan your Songs folder first")
	}
	return len(i.IDs), i.Export(path)
}

func (s *Session) update(id int64, state, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Changes = append(s.status.Changes, Change{strconv.FormatInt(id, 10), state, detail})
}

func (s *Session) run(ctx context.Context, req Request, id int64, dir, source string) error {
	c := s.collection
	if !req.Download {
		var err error
		c, err = collector.Fetch(ctx, s.client, id)
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if _, err := c.Save(dir); err != nil {
		return err
	}

	var installed songs.Installed
	if source != "" {
		var err error
		installed, err = s.index.Scan(ctx, source, func(n int) {
			s.mu.Lock()
			s.status.Phase, s.status.Scanned = "scanning", n
			s.mu.Unlock()
		})
		if err != nil {
			return err
		}
	}
	excluded := installed.Matching(c)
	groups := c.Groups(excluded)
	order := c.SetIDs(groups)
	view := &Preview{
		ID: strconv.FormatInt(id, 10), Name: c.Name, Total: len(c.Beatmaps),
		Skipped: len(excluded), Installed: len(installed.IDs), Unreadable: installed.Unreadable,
		Unsubmitted: c.Unsubmitted, Pending: len(c.Unknown), Rows: make([]Row, 0, len(groups)),
	}
	for _, sid := range order {
		row := Row{ID: strconv.FormatInt(sid, 10)}
		for _, m := range groups[sid] {
			row.Maps = append(row.Maps, strconv.FormatInt(m.ID, 10))
		}
		view.Rows = append(view.Rows, row)
	}
	s.mu.Lock()
	s.collection, s.installed, s.source = c, installed, source
	s.status.Preview = view
	if req.Download && len(groups) > 0 {
		s.status.Phase = "downloading"
		s.eta = download.NewEstimator(len(groups), 1)
	}
	s.mu.Unlock()
	if !req.Download || len(groups) == 0 {
		return nil
	}

	results, err := download.Run(ctx, s.client, groups, download.Options{
		Directory: dir, Mirror: req.Options.Mirror, NoVideo: req.Options.NoVideo,
		Workers: 1, MaxBytes: download.DefaultMaxBytes, Order: order, ETA: s.eta,
		Started: func(sid int64) { s.update(sid, "active", "") },
		Progress: func(r download.Result) {
			detail := ""
			if r.Err != nil {
				if ctx.Err() != nil {
					s.update(r.SetID, "pending", "")
					return
				}
				detail = r.Err.Error()
			}
			s.update(r.SetID, r.State, detail)
		},
	})
	if err != nil || !req.Open {
		return err
	}
	s.mu.Lock()
	s.status.Phase = "opening"
	s.mu.Unlock()
	for _, r := range results {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Err == nil {
			if err := s.open(r.Path); err != nil {
				return fmt.Errorf("open %s: %w", r.Path, err)
			}
		}
	}
	return nil
}
