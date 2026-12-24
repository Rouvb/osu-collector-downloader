package beatmap

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osu-collector-downloader/internal/collector"
)

func makeZIP(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for k, v := range entries {
		w, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(v)); e != nil {
			t.Fatal(e)
		}
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestVerifyAndStrip(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "1.osz")
	dst := filepath.Join(d, "1.no-video.osz")
	legacy := "osu file format v5\nBeatmapID:-1\n"
	hash, _ := Hash(strings.NewReader(legacy))
	makeZIP(t, src, map[string]string{"a.osu": "\ufeff[Metadata]\n BeatmapID : 44\n[HitObjects]\n", "b.osu": legacy, "x.mp4": "video", "song.mp3": "audio"})
	maps := []collector.Beatmap{{ID: 44}, {ID: 45, Checksum: &hash}}
	ctx := context.Background()
	if e := Verify(ctx, src, maps, false); e != nil {
		t.Fatal(e)
	}
	if e := Verify(ctx, src, maps, true); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if e := StripVideos(ctx, src, dst); e != nil {
		t.Fatal(e)
	}
	if e := Verify(ctx, dst, maps, true); e != nil {
		t.Fatal(e)
	}
	if e := Verify(ctx, dst, []collector.Beatmap{{ID: 99}}, true); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(src)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if len(z.File) != 4 {
		t.Fatal("original changed")
	}
}
func TestInvalidArchive(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.osz")
	os.WriteFile(p, []byte("<html>error</html>"), 0600)
	if e := Verify(context.Background(), p, nil, false); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}
func TestCRC(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.osz")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	w, e := z.CreateHeader(&zip.FileHeader{Name: "a.osu", Method: zip.Store})
	if e != nil {
		t.Fatal(e)
	}
	w.Write([]byte("BeatmapID:44\n"))
	z.Close()
	f.Close()
	data, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	data = []byte(strings.Replace(string(data), "BeatmapID:44", "BeatmapID:45", 1))
	os.WriteFile(p, data, 0600)
	if e := Verify(context.Background(), p, nil, false); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}

func TestRejectTraversal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.osz")
	makeZIP(t, p, map[string]string{"../map.osu": "BeatmapID:1"})
	if e := Verify(context.Background(), p, nil, false); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}

func TestAlreadyVideoFreeIsByteIdentical(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "full.osz"), filepath.Join(dir, "clean.osz")
	makeZIP(t, src, map[string]string{"map.osu": "BeatmapID:42", "bg.png": "image"})
	if err := StripVideos(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	full, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	clean, err := os.ReadFile(dst)
	if err != nil || string(full) != string(clean) {
		t.Fatal("changed clean archive", err)
	}
}
