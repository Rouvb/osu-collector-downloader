package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

func TestInterleavedArguments(t *testing.T) {
	f := flag.NewFlagSet("test", flag.ContinueOnError)
	output := f.String("o", "", "")
	noVideo := f.Bool("no-video", false, "")
	id, err := parseArgs(f, []string{"-o", "한글 경로", "44", "--no-video"})
	if err != nil || id != "44" || *output != "한글 경로" || !*noVideo {
		t.Fatal(id, *output, *noVideo, err)
	}
}

func TestCLIExportAndValidation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "map.osu"), []byte("BeatmapID:42"), 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "out.txt")
	if code := run(context.Background(), []string{"--songs", root, "--export-ids", dest}); code != 0 {
		t.Fatal(code)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "42\n" {
		t.Fatal(err, string(b))
	}
	for _, args := range [][]string{
		{"44", "--list-only", "--open"}, {"--songs", root, "44", "--include-installed"},
		{"44", "--interval", "1.5"}, {"44", "--workers", "33"}, {"44", "--mirror", "other"}, {"44", "45"},
	} {
		if got := run(context.Background(), args); got != 2 {
			t.Fatal(args, got)
		}
	}
}
