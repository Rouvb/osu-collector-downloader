package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/download"
	"osu-collector-downloader/internal/netclient"
	"osu-collector-downloader/internal/platform"
	"osu-collector-downloader/internal/songs"
)

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:]))
}

// The Python command permits flags on either side of the collection.
func parseArgs(f *flag.FlagSet, args []string) (string, error) {
	if err := f.Parse(args); err != nil || f.NArg() == 0 {
		return "", err
	}
	identifier := f.Arg(0)
	if err := f.Parse(f.Args()[1:]); err != nil {
		return "", err
	}
	if f.NArg() != 0 {
		f.Usage()
		return "", errors.New("too many collections")
	}
	return identifier, nil
}

func run(ctx context.Context, args []string) int {
	f := flag.NewFlagSet("osu-collector-downloader", flag.ContinueOnError)
	var output, songPath, mirror, export string
	var workers int
	var interval float64
	var timeout time.Duration
	var maxMiB int64
	var include, noVideo, listOnly, open bool
	f.StringVar(&output, "output", "beatmap", "output folder")
	f.StringVar(&output, "o", "beatmap", "output folder (short)")
	f.StringVar(&songPath, "songs", "", "osu!stable or Songs folder")
	f.StringVar(&mirror, "mirror", "hinai", "hinai or nerinyan")
	f.StringVar(&export, "export-ids", "", "export installed positive IDs to text file")
	f.IntVar(&workers, "workers", 3, "parallel download workers (1–32)")
	f.Float64Var(&interval, "interval", 2, "minimum seconds between HTTP requests (>=2)")
	f.DurationVar(&timeout, "timeout", 10*time.Minute, "timeout per HTTP request including body")
	f.Int64Var(&maxMiB, "max-mib", 2048, "max compressed download size in MiB")
	f.BoolVar(&include, "include-installed", false, "do not skip installed maps")
	f.BoolVar(&noVideo, "no-video", false, "remove video files")
	f.BoolVar(&listOnly, "list-only", false, "save full collection manifest only")
	f.BoolVar(&open, "open", false, "open verified .osz files on Windows")
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: osu-collector-downloader [collection ID/URL] [options]")
		f.PrintDefaults()
	}
	identifier, err := parseArgs(f, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if workers < 1 || workers > 32 || math.IsNaN(interval) || math.IsInf(interval, 0) || interval < 2 || interval > 86400 || timeout <= 0 || maxMiB < 1 || maxMiB > 1048576 || (include && songPath != "") || (include && export != "") || (listOnly && open) || (open && runtime.GOOS != "windows") {
		log.Print("invalid options; see --help")
		return 2
	}
	if _, ok := download.Mirrors[mirror]; !ok {
		log.Print("unknown mirror")
		return 2
	}
	if songPath == "" && !include {
		songPath = songs.Default()
	}
	if export != "" {
		if songPath == "" {
			log.Print("Songs folder required for export")
			return 2
		}
		i, e := songs.Scan(ctx, songPath)
		if e != nil {
			return fail(ctx, e)
		}
		if e = i.Export(export); e != nil {
			return fail(ctx, e)
		}
		log.Printf("exported %d IDs to %s", len(i.IDs), export)
		if identifier == "" {
			return 0
		}
	}
	if identifier == "" {
		fmt.Print("Collector URL or ID: ")
		line, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil && line == "" {
			return fail(ctx, e)
		}
		identifier = strings.TrimSpace(line)
	}
	id, e := collector.ParseID(identifier)
	if e != nil {
		return fail(ctx, e)
	}
	client, e := netclient.New(time.Duration(interval*float64(time.Second)), timeout, workers)
	if e != nil {
		return fail(ctx, e)
	}
	defer client.Close()
	c, e := collector.Fetch(ctx, client, id)
	if e != nil {
		return fail(ctx, e)
	}
	if e = os.MkdirAll(output, 0755); e != nil {
		return fail(ctx, e)
	}
	p, e := c.Save(output)
	if e != nil {
		return fail(ctx, e)
	}
	log.Printf("Collection %d: %d difficulties, %d sets; manifest: %s", id, len(c.Beatmaps), len(c.Groups(nil)), p)
	if c.Unresolved() > 0 {
		log.Printf("Unavailable: %d unsubmitted, %d pending checksums", c.Unsubmitted, len(c.Unknown))
	}
	if listOnly {
		return status(c.Unresolved() == 0)
	}
	var exclude map[int64]struct{}
	if songPath != "" {
		log.Printf("Scanning %s", songPath)
		i, e := songs.Scan(ctx, songPath)
		if e != nil {
			return fail(ctx, e)
		}
		exclude = i.Matching(c)
		log.Printf("Installed: %d IDs, %d matching difficulties, %d unreadable", len(i.IDs), len(exclude), i.Unreadable)
	}
	groups := c.Groups(exclude)
	done := 0
	eta := download.NewEstimator(len(groups), workers)
	rs, e := download.Run(ctx, client, groups, download.Options{
		Directory: output, Mirror: mirror, Workers: workers, NoVideo: noVideo,
		Order: c.SetIDs(groups), MaxBytes: maxMiB << 20, ETA: eta,
		Progress: func(r download.Result) {
			done++
			suffix := ""
			pace, delay := client.Pacing()
			if left := eta.SecondsLeft(time.Now(), pace, delay); left > 0 && ctx.Err() == nil {
				suffix = fmt.Sprintf(" · ETA %s", time.Duration(left)*time.Second)
			}
			if r.Err != nil {
				log.Printf("[%d/%d] %d failed: %v%s", done, len(groups), r.SetID, r.Err, suffix)
			} else {
				log.Printf("[%d/%d] %d %s%s", done, len(groups), r.SetID, r.State, suffix)
			}
		},
	})
	ready := 0
	openFailed := false
	for _, r := range rs {
		if r.Err == nil {
			ready++
			if open && e == nil && ctx.Err() == nil {
				if err := platform.Open(r.Path); err != nil {
					log.Printf("open %s: %v", r.Path, err)
					openFailed = true
				}
			}
		}
	}
	log.Printf("Verified %d/%d sets", ready, len(groups))
	if e != nil {
		return fail(ctx, e)
	}
	return status(ready == len(groups) && c.Unresolved() == 0 && !openFailed)
}
func fail(ctx context.Context, e error) int {
	log.Print(e)
	if ctx.Err() != nil {
		log.Print("Interrupted. Run again to resume verified sets.")
		return 130
	}
	return 1
}
func status(ok bool) int {
	if ok {
		return 0
	}
	return 1
}
