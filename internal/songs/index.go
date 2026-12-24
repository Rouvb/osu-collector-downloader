package songs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"osu-collector-downloader/internal/beatmap"
	"osu-collector-downloader/internal/collector"
	"osu-collector-downloader/internal/fsutil"
)

func Default() string {
	if p := os.Getenv("LOCALAPPDATA"); p != "" {
		s := filepath.Join(p, "osu!", "Songs")
		if i, e := os.Stat(s); e == nil && i.IsDir() {
			return s
		}
	}
	return ""
}
func Resolve(p string) (string, error) {
	p, e := fsutil.Absolute(p)
	if e != nil {
		return "", e
	}
	i, e := os.Stat(p)
	if e != nil || !i.IsDir() {
		return "", fmt.Errorf("Songs folder not found: %s", p)
	}
	if strings.EqualFold(filepath.Base(p), "Songs") {
		return p, nil
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(p)), "Songs") {
		return filepath.Dir(p), nil
	}
	s := filepath.Join(p, "Songs")
	if i, e := os.Stat(s); e == nil && i.IsDir() {
		return s, nil
	}
	if strings.EqualFold(filepath.Base(p), "osu!") || filepath.Dir(p) == p {
		return "", errors.New("choose the folder containing beatmaps")
	}
	return p, nil
}

type Installed struct {
	IDs        map[int64]struct{}
	Hashes     map[string]struct{}
	Unreadable int
}

func (i Installed) Matching(c collector.Collection) map[int64]struct{} {
	out := map[int64]struct{}{}
	for _, m := range c.Beatmaps {
		_, id := i.IDs[m.ID]
		_, hash := i.Hashes[m.Hash()]
		if id || hash {
			out[m.ID] = struct{}{}
		}
	}
	return out
}
func Scan(ctx context.Context, path string) (Installed, error) {
	return new(Index).Scan(ctx, path, nil)
}

type entry struct {
	size, mtime int64
	id          int64
	hash        string
}

// Index is reused by consecutive scans in one session. A cancelled scan never
// publishes its partial cache. A complete scan drops all deleted paths.
type Index struct {
	cache map[string]entry
}

func (idx *Index) Scan(ctx context.Context, path string, progress func(int)) (Installed, error) {
	out := Installed{IDs: map[int64]struct{}{}, Hashes: map[string]struct{}{}}
	root, e := Resolve(path)
	if e != nil {
		return out, e
	}
	current := make(map[string]entry, len(idx.cache))
	if progress != nil {
		progress(0)
	}
	e = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if err != nil {
			if p == root {
				return err
			}
			out.Unreadable++
			log.Printf("cannot scan %s: %v", p, err)
			return nil
		}
		if p != root && d.IsDir() {
			skip, e := isReparse(p, d)
			if e != nil {
				out.Unreadable++
				return fs.SkipDir
			}
			if skip {
				return fs.SkipDir
			}
		}
		if !d.Type().IsRegular() || !beatmap.IsOSU(d.Name()) {
			return nil
		}
		info, e := d.Info()
		item, ok := idx.cache[p]
		if e == nil && (!ok || item.size != info.Size() || item.mtime != info.ModTime().UnixNano()) {
			item.size, item.mtime = info.Size(), info.ModTime().UnixNano()
			item.id, item.hash, e = identity(ctx, p)
		}
		if e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			out.Unreadable++
			log.Printf("cannot read %s: %v", p, e)
			return nil
		}
		current[p] = item
		if item.id > 0 {
			out.IDs[item.id] = struct{}{}
		} else {
			out.Hashes[item.hash] = struct{}{}
		}
		if progress != nil && len(current)%500 == 0 {
			progress(len(current))
		}
		return nil
	})
	if e != nil {
		return Installed{}, e
	}
	if err := ctx.Err(); err != nil {
		return Installed{}, err
	}
	idx.cache = current
	return out, nil
}
func identity(ctx context.Context, path string) (int64, string, error) {
	f, e := os.Open(path)
	if e != nil {
		return 0, "", e
	}
	defer f.Close()
	r := beatmap.ContextReader{Context: ctx, Reader: f}
	id, e := beatmap.ReadID(r)
	if e != nil || id > 0 {
		return id, "", e
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return 0, "", e
	}
	h, e := beatmap.Hash(r)
	return 0, h, e
}
