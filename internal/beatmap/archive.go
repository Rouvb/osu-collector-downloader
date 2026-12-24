package beatmap

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/md5" // osu! uses MD5 as a legacy identifier, not for security.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"osu-collector-downloader/internal/collector"
)

const MaxExpanded uint64 = 4 << 30
const MaxOSU uint64 = 64 << 20

var ErrInvalid = errors.New("invalid .osz")
var video = map[string]bool{".avi": true, ".flv": true, ".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".mpg": true, ".mpeg": true, ".wmv": true, ".webm": true, ".ogv": true, ".3gp": true, ".f4v": true, ".asf": true}

func IsVideo(name string) bool { return video[strings.ToLower(filepath.Ext(name))] }
func IsOSU(name string) bool   { return strings.EqualFold(filepath.Ext(name), ".osu") }

// ContextReader checks cancellation between reads, including archive verification.
type ContextReader struct {
	Context context.Context
	Reader  io.Reader
}

func (r ContextReader) Read(p []byte) (int, error) {
	if e := r.Context.Err(); e != nil {
		return 0, e
	}
	return r.Reader.Read(p)
}

// ReadID reads metadata only; callers that need a hash must rewind or tee the input.
func ReadID(r io.Reader) (int64, error) {
	b := bufio.NewReaderSize(r, 32<<10)
	for {
		line, e := b.ReadSlice('\n')
		if e == bufio.ErrBufferFull {
			for e == bufio.ErrBufferFull {
				_, e = b.ReadSlice('\n')
			}
			if e != nil && e != io.EOF {
				return 0, e
			}
			if e == io.EOF {
				return 0, nil
			}
			continue
		}
		s := strings.TrimSpace(strings.TrimPrefix(string(line), "\ufeff"))
		if strings.EqualFold(s, "[HitObjects]") {
			return 0, nil
		}
		k, v, ok := strings.Cut(s, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "BeatmapID") {
			v = strings.TrimSpace(v)
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 && len(v) <= 10 && v[0] != '+' {
				return n, nil
			}
		}
		if e == io.EOF {
			return 0, nil
		}
		if e != nil {
			return 0, e
		}
	}
}
func Hash(r io.Reader) (string, error) {
	h := md5.New()
	_, e := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), e
}
func open(filename string) (*zip.ReadCloser, error) {
	z, e := zip.OpenReader(filename)
	if e != nil {
		if z != nil {
			z.Close()
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalid, e)
	}
	var total uint64
	for _, f := range z.File {
		// Do not pass traversal paths or symlinks to a game importer.
		name := strings.ReplaceAll(f.Name, "\\", "/")
		clean := path.Clean(name)
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, ":") || clean == ".." || strings.HasPrefix(clean, "../") || f.Mode()&os.ModeSymlink != 0 {
			z.Close()
			return nil, fmt.Errorf("%w: unsafe ZIP entry %q", ErrInvalid, f.Name)
		}
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				z.Close()
				return nil, fmt.Errorf("%w: unsafe ZIP entry %q", ErrInvalid, f.Name)
			}
		}
		if f.UncompressedSize64 > MaxExpanded-total || (IsOSU(f.Name) && f.UncompressedSize64 > MaxOSU) {
			z.Close()
			return nil, fmt.Errorf("%w: expanded size limit", ErrInvalid)
		}
		total += f.UncompressedSize64
	}
	return z, nil
}
func Verify(ctx context.Context, path string, maps []collector.Beatmap, noVideo bool) error {
	z, e := open(path)
	if e != nil {
		return e
	}
	defer z.Close()
	ids := map[int64]bool{}
	hashes := map[string]bool{}
	buf := make([]byte, 64<<10)
	for _, f := range z.File {
		if e = ctx.Err(); e != nil {
			return e
		}
		if noVideo && IsVideo(f.Name) {
			return fmt.Errorf("%w: unexpected video", ErrInvalid)
		}
		r, e := f.Open()
		if e != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, e)
		}
		// Limit actual decompressed data too, even if a corrupt ZIP lies in its headers.
		lr := &io.LimitedReader{R: ContextReader{ctx, r}, N: int64(f.UncompressedSize64) + 1}
		var stream io.Reader = lr
		if IsOSU(f.Name) {
			h := md5.New()
			tee := io.TeeReader(lr, h)
			stream = tee
			var id int64
			id, e = ReadID(tee)
			if id > 0 {
				ids[id] = true
			}
			if e == nil {
				_, e = io.CopyBuffer(io.Discard, stream, buf)
			}
			hashes[hex.EncodeToString(h.Sum(nil))] = true
		} else {
			_, e = io.CopyBuffer(io.Discard, stream, buf)
		}
		r.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e != nil || lr.N != 1 {
			return fmt.Errorf("%w: CRC/size check %s: %v", ErrInvalid, f.Name, e)
		}
	}
	var missing []int64
	for _, m := range maps {
		if !ids[m.ID] && !hashes[m.Hash()] {
			missing = append(missing, m.ID)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: missing beatmap IDs %v", ErrInvalid, missing)
	}
	return nil
}

// StripVideos copies compressed entries directly; Verify must follow this operation.
func StripVideos(ctx context.Context, src, dst string) error {
	z, e := open(src)
	if e != nil {
		return e
	}
	defer z.Close()
	f, e := os.Create(dst)
	if e != nil {
		return e
	}
	// Preserve the mirror's exact ZIP bytes (comments, metadata and all)
	// when there is nothing to remove.
	hasVideo := false
	for _, entry := range z.File {
		if IsVideo(entry.Name) {
			hasVideo = true
			break
		}
	}
	if !hasVideo {
		source, err := os.Open(src)
		if err != nil {
			f.Close()
			return err
		}
		defer source.Close()
		_, err = io.Copy(f, ContextReader{ctx, source})
		return errors.Join(err, f.Close())
	}
	w := zip.NewWriter(f)
	for _, entry := range z.File {
		if e = ctx.Err(); e != nil {
			break
		}
		if IsVideo(entry.Name) {
			continue
		}
		r, err := entry.OpenRaw()
		if err != nil {
			e = fmt.Errorf("%w: %v", ErrInvalid, err)
			break
		}
		header := entry.FileHeader
		out, err := w.CreateRaw(&header)
		if err != nil {
			e = err
			break
		}
		_, e = io.Copy(out, ContextReader{ctx, r})
		if e != nil {
			break
		}
	}
	return errors.Join(e, w.Close(), f.Close())
}
