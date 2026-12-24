package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"osu-collector-downloader/internal/fsutil"
	"osu-collector-downloader/internal/netclient"
)

const BaseURL = "https://osucollector.com/api/collections"

var collectionPath = regexp.MustCompile(`^/(?:api/)?collections/([1-9][0-9]*)(?:/.*)?$`)
var positive = regexp.MustCompile(`^[1-9][0-9]*$`)

func ParseID(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if positive.MatchString(value) {
		return strconv.ParseInt(value, 10, 64)
	}
	u, e := url.Parse(value)
	if e == nil && (u.Scheme == "https" || u.Scheme == "http") && (strings.EqualFold(u.Host, "osucollector.com") || strings.EqualFold(u.Host, "www.osucollector.com")) && u.User == nil {
		if m := collectionPath.FindStringSubmatch(u.Path); m != nil {
			return strconv.ParseInt(m[1], 10, 64)
		}
	}
	return 0, errors.New("expected osu!Collector URL or positive ID")
}

type Beatmap struct {
	ID       int64   `json:"id"`
	SetID    int64   `json:"beatmapset_id"`
	Checksum *string `json:"checksum"`
}

func (b Beatmap) Hash() string {
	if b.Checksum == nil {
		return ""
	}
	return strings.ToLower(*b.Checksum)
}

type Collection struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Expected    int               `json:"beatmapCount"`
	Unsubmitted int               `json:"unsubmittedBeatmapCount"`
	Unknown     []json.RawMessage `json:"unknownChecksums"`
	Beatmaps    []Beatmap         `json:"beatmaps"`
}

func (c Collection) Unresolved() int { return c.Unsubmitted + len(c.Unknown) }
func (c Collection) Groups(exclude map[int64]struct{}) map[int64][]Beatmap {
	g := make(map[int64][]Beatmap)
	for _, b := range c.Beatmaps {
		if _, ok := exclude[b.ID]; !ok {
			g[b.SetID] = append(g[b.SetID], b)
		}
	}
	return g
}

// SetIDs keeps the first appearance of each remaining set in collection order.
func (c Collection) SetIDs(groups map[int64][]Beatmap) []int64 {
	ids := make([]int64, 0, len(groups))
	for _, b := range c.Beatmaps {
		if group := groups[b.SetID]; len(group) > 0 && group[0].ID == b.ID {
			ids = append(ids, b.SetID)
		}
	}
	return ids
}

func (c Collection) Save(dir string) (string, error) {
	p := filepath.Join(dir, fmt.Sprintf("collection-%d.json", c.ID))
	e := fsutil.Atomic(p, func(t string) error {
		f, e := os.Create(t)
		if e != nil {
			return e
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		e = enc.Encode(c)
		return errors.Join(e, f.Close())
	})
	return p, e
}

type Getter = netclient.Getter

func getJSON[T any](ctx context.Context, cl Getter, u string, dst *T) error {
	return netclient.Read(ctx, cl, u, func(r *http.Response) error {
		// A truncated transfer can end after the first valid JSON value.
		// Publish nothing until the entire response has been checked.
		var value T
		if err := decodeJSON(r.Body, &value); err != nil {
			return err
		}
		*dst = value
		return nil
	})
}

func decodeJSON(reader io.Reader, dst any) error {
	const maxJSON = 64 << 20
	lr := &io.LimitedReader{R: reader, N: maxJSON + 1}
	dec := json.NewDecoder(lr)
	if e := dec.Decode(dst); e != nil {
		return fmt.Errorf("invalid collection response: %w", e)
	}
	var extra any
	if e := dec.Decode(&extra); e != io.EOF {
		if e != nil {
			return fmt.Errorf("invalid trailing collection data: %w", e)
		}
		return errors.New("unexpected trailing collection data")
	}
	if lr.N == 0 {
		return errors.New("collection response exceeds 64 MiB")
	}
	return nil
}

// Optional arrays may be absent, but an explicit null is not an empty list.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		return errors.New("expected a JSON array")
	}
	return json.Unmarshal(raw, (*[]T)(l))
}

type optionalCount int

func (n *optionalCount) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		return errors.New("expected a count")
	}
	return json.Unmarshal(raw, (*int)(n))
}

type summary struct {
	ID          int64                 `json:"id"`
	Name        string                `json:"name"`
	Count       *int                  `json:"beatmapCount"`
	Unsubmitted optionalCount         `json:"unsubmittedBeatmapCount"`
	Unknown     list[json.RawMessage] `json:"unknownChecksums"`
	Sets        list[struct {
		ID   int64         `json:"id"`
		Maps list[Beatmap] `json:"beatmaps"`
	}] `json:"beatmapsets"`
}
type page struct {
	Maps []Beatmap `json:"beatmaps"`
	More *bool     `json:"hasMore"`
}

func Fetch(ctx context.Context, cl Getter, id int64) (Collection, error) {
	return fetch(ctx, cl, BaseURL, id)
}
func fetch(ctx context.Context, cl Getter, base string, id int64) (Collection, error) {
	var c Collection
	var s summary
	u := fmt.Sprintf("%s/%d", base, id)
	if e := getJSON(ctx, cl, u, &s); e != nil {
		return c, e
	}
	if id <= 0 || s.ID != id || s.Count == nil || *s.Count < 0 || s.Unsubmitted < 0 {
		return c, errors.New("invalid collection summary")
	}
	c = Collection{ID: id, Name: s.Name, Expected: *s.Count, Unsubmitted: int(s.Unsubmitted), Unknown: s.Unknown, Beatmaps: []Beatmap{}}
	if c.Unknown == nil {
		c.Unknown = []json.RawMessage{}
	}
	maps := make(map[int64]int)
	add := func(b Beatmap) error {
		if b.ID <= 0 || b.SetID <= 0 {
			return errors.New("invalid beatmap ID or set ID")
		}
		if pos, ok := maps[b.ID]; ok {
			old := c.Beatmaps[pos]
			if old.SetID != b.SetID {
				return fmt.Errorf("conflicting sets for %d", b.ID)
			}
			if old.Hash() == "" {
				c.Beatmaps[pos] = b
			}
			return nil
		}
		maps[b.ID] = len(c.Beatmaps)
		c.Beatmaps = append(c.Beatmaps, b)
		return nil
	}
	for _, g := range s.Sets {
		if g.ID <= 0 {
			return c, errors.New("invalid set ID")
		}
		for _, b := range g.Maps {
			if b.SetID != 0 && b.SetID != g.ID {
				return c, errors.New("conflicting nested set ID")
			}
			b.SetID = g.ID
			if e := add(b); e != nil {
				return c, e
			}
		}
	}
	if len(maps) < c.Expected {
		base := u + "/beatmapsv2?perPage=20"
		next := base
		seen := map[int64]struct{}{}
		for {
			var p page
			if e := getJSON(ctx, cl, next, &p); e != nil {
				return c, e
			}
			before := len(seen)
			for _, b := range p.Maps {
				if e := add(b); e != nil {
					return c, e
				}
				seen[b.ID] = struct{}{}
			}
			if len(maps) > c.Expected {
				return c, errors.New("collection grew during recovery")
			}
			if p.More == nil || p.Maps == nil {
				return c, errors.New("invalid pagination")
			}
			if !*p.More {
				break
			}
			if len(seen) == before {
				return c, errors.New("stalled pagination")
			}
			next = fmt.Sprintf("%s&cursor=%d", base, p.Maps[len(p.Maps)-1].ID)
		}
	}
	if c.Expected != len(maps) && c.Expected != len(maps)+c.Unresolved() {
		return c, fmt.Errorf("incomplete collection: found %d, expected %d, unresolved %d", len(maps), c.Expected, c.Unresolved())
	}
	return c, nil
}
