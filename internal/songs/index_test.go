package songs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osu-collector-downloader/internal/beatmap"
	"osu-collector-downloader/internal/collector"
)

func TestScan(t *testing.T) {
	root := filepath.Join(t.TempDir(), "osu!")
	p := filepath.Join(root, "Songs", "123 title")
	if e := os.MkdirAll(p, 0755); e != nil {
		t.Fatal(e)
	}
	legacy := "BeatmapID:-1\nBeatmapSetID:123\n"
	for n, s := range map[string]string{"a.OSU": "\ufeffBeatmapID : 42\r\n[HitObjects]\n", "legacy.osu": legacy, "ignore.txt": "BeatmapID:33"} {
		if e := os.WriteFile(filepath.Join(p, n), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	i, e := Scan(context.Background(), p)
	if e != nil || len(i.IDs) != 1 || len(i.Hashes) != 1 {
		t.Fatal(i, e)
	}
	h, _ := beatmap.Hash(strings.NewReader(legacy))
	matches := i.Matching(collector.Collection{Beatmaps: []collector.Beatmap{{ID: 42}, {ID: 7, Checksum: &h}, {ID: 8, SetID: 123}}})
	if len(matches) != 2 {
		t.Fatal(matches)
	}
	os.Remove(filepath.Join(p, "a.OSU"))
	i, e = Scan(context.Background(), root)
	if e != nil || len(i.IDs) != 0 {
		t.Fatal(i, e)
	}
}

func TestIndexRefreshAndCancellation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Songs")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIBRARY_TEST_DIR", dir)
	path := filepath.Join(dir, "a.osu")
	write := func(id string) {
		if err := os.WriteFile(path, []byte("BeatmapID:"+id), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("42")
	idx := new(Index)
	ctx := context.Background()
	scan := func(want int64) {
		i, err := idx.Scan(ctx, `"%LIBRARY_TEST_DIR%"`, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := i.IDs[want]; !ok || len(i.IDs) != 1 {
			t.Fatal(i)
		}
	}
	scan(42)
	// A sentinel shows the unchanged identity is reused rather than read again.
	entry := idx.cache[path]
	entry.id = 99
	idx.cache[path] = entry
	scan(99)
	write("12345")
	scan(12345)
	stop, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := idx.Scan(stop, dir, func(n int) {
		if n == 0 {
			cancel()
		}
	}); err != context.Canceled || len(idx.cache) != 1 {
		t.Fatal(err, idx.cache)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if i, err := idx.Scan(ctx, dir, nil); err != nil || len(i.IDs) != 0 || len(idx.cache) != 0 {
		t.Fatal(err, i)
	}
}
