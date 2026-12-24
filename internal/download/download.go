package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"osu-collector-downloader/internal/beatmap"
	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/fsutil"
	"osu-collector-downloader/internal/netclient"
)

var Mirrors = map[string]string{"hinai": "https://mirror.hinamizawa.ai/api/v1/hinai/d", "nerinyan": "https://api.nerinyan.moe/d"}

const DefaultMaxBytes int64 = 2 << 30

var errTooLarge = errors.New("download exceeds size limit")

type Options struct {
	Directory, Mirror string
	Workers           int
	NoVideo           bool
	MaxBytes          int64
	Order             []int64
	ETA               *Estimator
	Started           func(int64)
	Progress          func(Result)
}
type Result struct {
	SetID       int64
	Path, State string
	Err         error
}
type job struct {
	id   int64
	maps []collector.Beatmap
}
type Getter = netclient.Getter

// Run bounds concurrency with a worker pool. Fatal transport/disk failures
// cancel the entire batch; missing or invalid sets are isolated.
func Run(ctx context.Context, cl Getter, groups map[int64][]collector.Beatmap, o Options) ([]Result, error) {
	if o.Workers < 1 || o.Workers > 32 || o.MaxBytes < 1 || o.MaxBytes > 1<<40 {
		return nil, errors.New("invalid download options")
	}
	base, ok := Mirrors[o.Mirror]
	if !ok {
		return nil, errors.New("unknown mirror")
	}
	if e := os.MkdirAll(o.Directory, 0755); e != nil {
		return nil, e
	}
	return run(ctx, cl, groups, o, base)
}
func run(ctx context.Context, cl Getter, groups map[int64][]collector.Beatmap, o Options, base string) ([]Result, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	ids := o.Order
	if ids == nil {
		for id := range groups {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	} else {
		seen := make(map[int64]bool, len(ids))
		for _, id := range ids {
			if seen[id] || len(groups[id]) == 0 {
				return nil, errors.New("invalid set order")
			}
			seen[id] = true
		}
		if len(seen) != len(groups) {
			return nil, errors.New("incomplete set order")
		}
	}
	jobs := make(chan job)
	results := make(chan Result)
	var wg sync.WaitGroup
	for i := 0; i < o.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				if o.Started != nil {
					results <- Result{SetID: j.id, State: "active"}
				}
				r := one(ctx, cl, j, o, base)
				if r.Err != nil && !errors.Is(r.Err, netclient.ErrNotFound) && !errors.Is(r.Err, beatmap.ErrInvalid) && !errors.Is(r.Err, errTooLarge) {
					cancel(r.Err)
				}
				results <- r
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, id := range ids {
			select {
			case <-ctx.Done():
				return
			case jobs <- job{id, groups[id]}:
			}
		}
	}()
	go func() { wg.Wait(); close(results) }()
	out := make([]Result, 0, len(ids))
	for r := range results {
		if r.State == "active" {
			o.Started(r.SetID)
			continue
		}
		out = append(out, r)
		if o.ETA != nil {
			o.ETA.finish(r, time.Now())
		}
		if o.Progress != nil {
			o.Progress(r)
		}
	}
	if o.Workers > 1 {
		sort.Slice(out, func(i, j int) bool { return out[i].SetID < out[j].SetID })
	}
	return out, context.Cause(ctx)
}
func one(ctx context.Context, cl Getter, j job, o Options, base string) Result {
	full := filepath.Join(o.Directory, fmt.Sprintf("%d.osz", j.id))
	dest := full
	if o.NoVideo {
		dest = filepath.Join(o.Directory, fmt.Sprintf("%d.no-video.osz", j.id))
	}
	r := Result{SetID: j.id, Path: dest, State: "failed"}
	if e := beatmap.Verify(ctx, dest, j.maps, o.NoVideo); e == nil {
		r.State = "cached"
		return r
	}
	url := fmt.Sprintf("%s/%d", base, j.id)
	r.Err = fsutil.Atomic(dest, func(temp string) error {
		if !o.NoVideo {
			if e := transfer(ctx, cl, url, temp, j.id, o); e != nil {
				return e
			}
			return beatmap.Verify(ctx, temp, j.maps, false)
		}
		if e := beatmap.Verify(ctx, full, j.maps, false); e == nil {
			if e = beatmap.StripVideos(ctx, full, temp); e != nil {
				return e
			}
			return beatmap.Verify(ctx, temp, j.maps, true)
		}
		raw, e := os.CreateTemp(o.Directory, ".raw-*.part")
		if e != nil {
			return e
		}
		p := raw.Name()
		defer os.Remove(p)
		if e = raw.Close(); e != nil {
			return e
		}
		if e = transfer(ctx, cl, url+"?noVideo=1", p, j.id, o); e != nil {
			return e
		}
		if e = beatmap.StripVideos(ctx, p, temp); e != nil {
			return e
		}
		return beatmap.Verify(ctx, temp, j.maps, true)
	})
	if r.Err == nil {
		r.State = "downloaded"
	}
	return r
}
func transfer(ctx context.Context, cl Getter, url, path string, id int64, o Options) error {
	return netclient.Read(ctx, cl, url, func(r *http.Response) error {
		var stream io.Reader = r.Body
		if o.ETA != nil {
			stream = io.TeeReader(stream, o.ETA.begin(id, r.ContentLength, time.Now()))
		}
		err := writeBody(ctx, stream, r.ContentLength, path, o.MaxBytes)
		if err != nil && o.ETA != nil {
			// A retry will begin with a new response and byte count.
			o.ETA.discard(id)
		}
		return err
	})
}

func writeBody(ctx context.Context, body io.Reader, size int64, path string, maxBytes int64) error {
	if size > maxBytes {
		return errTooLarge
	}
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	buf := make([]byte, 128<<10)
	n, e := io.CopyBuffer(f, io.LimitReader(beatmap.ContextReader{Context: ctx, Reader: body}, maxBytes+1), buf)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		return errors.Join(e, closeErr)
	}
	if n > maxBytes {
		return errTooLarge
	}
	if size >= 0 && n != size {
		return io.ErrUnexpectedEOF
	}
	return nil
}
