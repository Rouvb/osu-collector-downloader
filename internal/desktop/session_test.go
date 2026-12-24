package desktop

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"osu-collector-downloader/internal/beatmap"
	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/download"
	"osu-collector-downloader/internal/netclient"
)

const summary = `{"id":44,"name":"연습","beatmapCount":3,"beatmapsets":[
  {"id":20949,"beatmaps":[{"id":73066},{"id":74684}]},
  {"id":1102531,"beatmaps":[{"id":2698472}]}]}`

type scripted struct {
	requests []string
	data     map[string][]byte
	interval time.Duration
	wait     time.Duration
	block    string
	started  chan struct{}
}

func (f *scripted) SetInterval(d time.Duration)            { f.interval = d }
func (f *scripted) Waiting() time.Duration                 { return f.wait }
func (f *scripted) Pacing() (time.Duration, time.Duration) { return f.interval, 0 }
func (f *scripted) Get(ctx context.Context, url string) (*http.Response, error) {
	f.requests = append(f.requests, url)
	if url == f.block {
		close(f.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	b, ok := f.data[url]
	if !ok {
		return nil, netclient.ErrNotFound
	}
	return &http.Response{Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}, nil
}

func archive(t *testing.T, ids ...int) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, id := range ids {
		w, err := z.Create(fmt.Sprintf("%d.osu", id))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(w, "[Metadata]\r\nBeatmapID:%d\r\n", id)
	}
	if _, err := z.Create("background.MP4"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func setup(t *testing.T) (*Session, *scripted, Request) {
	t.Helper()
	client := &scripted{data: map[string][]byte{
		collector.BaseURL + "/44":              []byte(summary),
		download.Mirrors["hinai"] + "/20949":   archive(t, 73066, 74684),
		download.Mirrors["hinai"] + "/1102531": archive(t, 2698472),
	}}
	s := &Session{client: client, open: func(path string) error { return fmt.Errorf("unexpected open %s", path) }}
	t.Cleanup(s.Close)
	req := Request{Collection: "https://osucollector.com/collections/44", Options: Settings{
		Output: filepath.Join(t.TempDir(), "새 폴더"), Mirror: "hinai", Interval: 7,
	}}
	return s, client, req
}

func wait(t *testing.T, s *Session) Status {
	t.Helper()
	select {
	case <-s.done:
	case <-time.After(4 * time.Second):
		t.Fatal("job timed out")
	}
	res := s.Poll()
	if res.Running {
		t.Fatal("job still running")
	}
	return res
}

func run(t *testing.T, s *Session, req Request) Status {
	t.Helper()
	if err := s.Start(req); err != nil {
		t.Fatal(err)
	}
	res := wait(t, s)
	if res.Stopped || res.Error != "" || res.Preview == nil {
		t.Fatalf("%+v", res)
	}
	return res
}

func TestPreviewPartialFailureResumeAndOpen(t *testing.T) {
	s, f, r := setup(t)
	var opened []string
	s.open = func(path string) error { opened = append(opened, path); return nil }
	r.Open = true
	view := run(t, s, r).Preview
	if view.Total != 3 || len(view.Rows) != 2 || view.Rows[0].Maps[1] != "74684" || len(opened) != 0 || f.interval != 7*time.Second {
		t.Fatal(view, opened)
	}
	if s.Poll().Preview != nil {
		t.Fatal("preview sent twice")
	}
	r.Download = true
	url := download.Mirrors["hinai"] + "/20949"
	first := f.data[url]
	delete(f.data, url)
	res := run(t, s, r)
	if len(res.Changes) != 4 || res.Changes[1].State != "failed" || !strings.Contains(res.Changes[1].Detail, "404") || res.Changes[3].State != "downloaded" {
		t.Fatal(res.Changes)
	}
	if !reflect.DeepEqual(opened, []string{filepath.Join(r.Options.Output, "1102531.osz")}) {
		t.Fatal(opened)
	}
	f.data[url] = first
	res = run(t, s, r)
	if res.Changes[1].State != "downloaded" || res.Changes[3].State != "cached" || len(f.requests) != 4 || len(opened) != 3 {
		t.Fatal(res.Changes, f.requests, opened)
	}
	res = run(t, s, r)
	if res.Changes[1].State != "cached" || len(f.requests) != 4 {
		t.Fatal(res.Changes, f.requests)
	}
}

func TestScanExportAndRecheck(t *testing.T) {
	s, f, r := setup(t)
	dir := filepath.Join(t.TempDir(), "osu!", "Songs", "20949 test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	add := func(id string) {
		if err := os.WriteFile(filepath.Join(dir, id+".osu"), []byte("BeatmapID:"+id), 0600); err != nil {
			t.Fatal(err)
		}
	}
	add("42")
	add("73066")
	add("2698472")
	r.Options.SkipInstalled, r.Options.Songs = true, dir
	view := run(t, s, r).Preview
	if !reflect.DeepEqual(view.Rows, []Row{{"20949", []string{"74684"}}}) || view.Skipped != 2 {
		t.Fatal(view)
	}
	p := filepath.Join(dir, "ids.txt")
	if n, err := s.Export(p); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "42\n73066\n2698472\n" {
		t.Fatal(string(b), err)
	}
	add("74684")
	r.Download = true
	r.Options.Output = t.TempDir()
	view = run(t, s, r).Preview
	if view.Skipped != 3 || len(view.Rows) != 0 || len(f.requests) != 1 {
		t.Fatal(view, f.requests)
	}
	b, err := os.ReadFile(filepath.Join(r.Options.Output, "collection-44.json"))
	var c collector.Collection
	if err != nil || json.Unmarshal(b, &c) != nil || len(c.Beatmaps) != 3 {
		t.Fatal(err, c)
	}
	r.Options.SkipInstalled = false
	if s.Start(r) == nil {
		t.Fatal("stale queue accepted")
	}
}

func TestStopAndResumeWithoutRefetch(t *testing.T) {
	s, f, r := setup(t)
	if preview := run(t, s, r); preview.ETASeconds != 0 {
		t.Fatal("preview has ETA")
	}
	f.started = make(chan struct{})
	f.block = download.Mirrors["hinai"] + "/1102531"
	f.wait = 15 * time.Second
	r.Download = true
	if err := s.Start(r); err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.started:
	case <-time.After(4 * time.Second):
		t.Fatal("second set did not start")
	}
	if s.Start(r) == nil {
		t.Fatal("concurrent job accepted")
	}
	during := s.Poll()
	if during.Wait != 15 || during.ETASeconds < 15 || !during.Running {
		t.Fatalf("missing live ETA during cooldown: %+v", during)
	}
	s.Stop()
	res := wait(t, s)
	res.Changes = append(during.Changes, res.Changes...)
	if !res.Stopped || res.ETASeconds != 0 || res.Error != "" || len(res.Changes) != 4 || res.Changes[3].State != "pending" {
		t.Fatal(res)
	}
	if paths, _ := filepath.Glob(filepath.Join(r.Options.Output, "*.part")); len(paths) != 0 {
		t.Fatal(paths)
	}
	f.block = ""
	f.wait = 0
	res = run(t, s, r)
	if res.ETASeconds != 0 || res.Changes[1].State != "cached" || res.Changes[3].State != "downloaded" || len(f.requests) != 4 {
		t.Fatal(res, f.requests)
	}
}

func TestCloseDuringLoad(t *testing.T) {
	s, f, r := setup(t)
	f.started = make(chan struct{})
	f.block = collector.BaseURL + "/44"
	if err := s.Start(r); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if !s.Poll().Stopped || s.Start(r) == nil {
		t.Fatal("closed session accepted a job")
	}
}

func TestNoVideoAndSettings(t *testing.T) {
	s, f, r := setup(t)
	r.Options.NoVideo = true
	r.Options.Mirror = "nerinyan"
	r.Options.Language = "ko"
	path := filepath.Join(t.TempDir(), "설정", "settings.json")
	if err := r.Options.Save(path); err != nil {
		t.Fatal(err)
	}
	if opt, err := LoadSettings(path); err != nil || opt != r.Options {
		t.Fatal(opt, err)
	}
	run(t, s, r)
	r.Download = true
	first := download.Mirrors["nerinyan"] + "/20949?noVideo=1"
	f.data[first] = archive(t, 73066, 74684)
	f.data[download.Mirrors["nerinyan"]+"/1102531?noVideo=1"] = archive(t, 2698472)
	res := run(t, s, r)
	if f.requests[1] != first || res.Changes[1].State != "downloaded" || res.Changes[3].State != "downloaded" {
		t.Fatal(res, f.requests)
	}
	if err := beatmap.Verify(context.Background(), filepath.Join(r.Options.Output, "20949.no-video.osz"), []collector.Beatmap{{ID: 74684}}, true); err != nil {
		t.Fatal(err)
	}
}

func TestRejectIncompleteAndInvalid(t *testing.T) {
	s, f, r := setup(t)
	r.Collection = "https://invalid.example/collections/44"
	if s.Start(r) == nil || len(f.requests) > 0 {
		t.Fatal(f.requests)
	}
	r.Collection = "44"
	f.data[collector.BaseURL+"/44"] = []byte(`{"id":44,"beatmapCount":1}`)
	f.data[collector.BaseURL+"/44/beatmapsv2?perPage=20"] = []byte(`{"hasMore":false,"beatmaps":[]}`)
	if err := s.Start(r); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, s); !strings.Contains(res.Error, "incomplete") || res.Preview != nil {
		t.Fatal(res)
	}
	if _, err := os.Stat(filepath.Join(r.Options.Output, "collection-44.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestUnresolved(t *testing.T) {
	s, f, r := setup(t)
	f.data[collector.BaseURL+"/44"] = []byte(strings.Replace(summary, `"id":44`, `"id":44,"unknownChecksums":["waiting"],"unsubmittedBeatmapCount":1`, 1))
	view := run(t, s, r).Preview
	if view.Unsubmitted != 1 || view.Pending != 1 || len(view.Rows) != 2 {
		t.Fatal(view)
	}
}
