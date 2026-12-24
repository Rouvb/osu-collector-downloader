package download

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/netclient"
)

type getFunc func(context.Context, string) (*http.Response, error)

func (f getFunc) Get(c context.Context, u string) (*http.Response, error) { return f(c, u) }
func payload(id int64) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("map.osu")
	fmt.Fprintf(w, "BeatmapID:%d\n", id)
	w, _ = z.Create("video.mp4")
	w.Write([]byte("video"))
	z.Close()
	return b.Bytes()
}
func response(b []byte) *http.Response {
	return &http.Response{Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}
}
func TestPoolCacheAndNoVideo(t *testing.T) {
	var active, peak, calls atomic.Int32
	cl := getFunc(func(_ context.Context, u string) (*http.Response, error) {
		calls.Add(1)
		n := active.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		time.Sleep(30 * time.Millisecond)
		active.Add(-1)
		id, _ := strconv.ParseInt(u[strings.LastIndex(u, "/")+1:], 10, 64)
		return response(payload(id)), nil
	})
	groups := map[int64][]collector.Beatmap{}
	for i := int64(1); i <= 6; i++ {
		groups[i] = []collector.Beatmap{{ID: i, SetID: i}}
	}
	o := Options{Directory: t.TempDir(), Workers: 3, MaxBytes: 1 << 20}
	rs, e := run(context.Background(), cl, groups, o, "http://test")
	if e != nil || len(rs) != 6 || peak.Load() != 3 {
		t.Fatal(e, rs, peak.Load())
	}
	for _, r := range rs {
		if r.State != "downloaded" {
			t.Fatal(r)
		}
	}
	rs, e = run(context.Background(), cl, groups, o, "http://test")
	if e != nil || calls.Load() != 6 {
		t.Fatal(e, calls.Load())
	}
	for _, r := range rs {
		if r.State != "cached" {
			t.Fatal(r)
		}
	}
	o.NoVideo = true
	rs, e = run(context.Background(), cl, groups, o, "http://test")
	if e != nil || calls.Load() != 6 {
		t.Fatal(e, calls.Load())
	}
	for _, r := range rs {
		if r.Err != nil || !strings.HasSuffix(r.Path, ".no-video.osz") {
			t.Fatal(r)
		}
	}
}
func TestFailurePreservesOldFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "1.osz")
	os.WriteFile(p, []byte("old"), 0600)
	cl := getFunc(func(_ context.Context, _ string) (*http.Response, error) { return response([]byte("bad")), nil })
	rs, e := run(context.Background(), cl, map[int64][]collector.Beatmap{1: {{ID: 1}}}, Options{Directory: dir, Workers: 1, MaxBytes: 100}, "http://test")
	if e != nil || len(rs) != 1 || rs[0].Err == nil {
		t.Fatal(e, rs)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatal(files)
	}
}
func Test404IsolatedAndFatalStops(t *testing.T) {
	groups := map[int64][]collector.Beatmap{1: {{ID: 1}}, 2: {{ID: 2}}}
	o := Options{Directory: t.TempDir(), Workers: 1, MaxBytes: 1 << 20}
	cl := getFunc(func(_ context.Context, u string) (*http.Response, error) {
		if strings.HasSuffix(u, "/1") {
			return nil, netclient.ErrNotFound
		}
		return response(payload(2)), nil
	})
	rs, e := run(context.Background(), cl, groups, o, "http://test")
	if e != nil || len(rs) != 2 || rs[1].Err != nil {
		t.Fatal(e, rs)
	}
	fatal := errors.New("HTTP 429 retry exhausted")
	cl = getFunc(func(_ context.Context, _ string) (*http.Response, error) { return nil, fatal })
	rs, e = run(context.Background(), cl, groups, o, "http://test")
	if !errors.Is(e, fatal) || len(rs) != 1 {
		t.Fatal(e, rs)
	}
}

func TestSizeLimitAndCancellation(t *testing.T) {
	dir := t.TempDir()
	cl := getFunc(func(_ context.Context, _ string) (*http.Response, error) {
		r := response(bytes.Repeat([]byte("x"), 1024))
		r.ContentLength = -1
		return r, nil
	})
	groups := map[int64][]collector.Beatmap{1: {{ID: 1}}}
	o := Options{Directory: dir, Workers: 1, MaxBytes: 32}
	rs, e := run(context.Background(), cl, groups, o, "http://test")
	if e != nil || len(rs) != 1 || !errors.Is(rs[0].Err, errTooLarge) {
		t.Fatal(e, rs)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatal(files)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e = run(ctx, cl, groups, o, "http://test")
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
