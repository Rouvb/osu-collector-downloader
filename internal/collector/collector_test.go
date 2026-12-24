package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type fake struct {
	pages []string
	urls  []string
}

func (f *fake) Get(_ context.Context, u string) (*http.Response, error) {
	f.urls = append(f.urls, u)
	if len(f.pages) == 0 {
		return nil, fmt.Errorf("unexpected request")
	}
	s := f.pages[0]
	f.pages = f.pages[1:]
	return &http.Response{Body: io.NopCloser(strings.NewReader(s))}, nil
}
func TestParseID(t *testing.T) {
	for _, s := range []string{"44", " https://osucollector.com/collections/44/foo?x=1 ", "https://www.osucollector.com/api/collections/44"} {
		if n, e := ParseID(s); e != nil || n != 44 {
			t.Fatal(s, n, e)
		}
	}
	for _, s := range []string{"0", "-1", "https://osucollector.com.evil/collections/44", "https://osucollector.com/collections/44x"} {
		if _, e := ParseID(s); e == nil {
			t.Fatal(s)
		}
	}
}
func TestPaginationAndManifest(t *testing.T) {
	f := &fake{pages: []string{`{"id":44,"beatmapCount":3,"beatmapsets":[{"id":1,"beatmaps":[{"id":5}]}]}`, `{"hasMore":true,"nextPageCursor":7,"beatmaps":[{"id":5,"beatmapset_id":1},{"id":6,"beatmapset_id":1}]}`, `{"hasMore":false,"beatmaps":[{"id":7,"beatmapset_id":2}]}`}}
	c, e := Fetch(context.Background(), f, 44)
	if e != nil || len(c.Beatmaps) != 3 || len(c.Groups(nil)) != 2 {
		t.Fatal(c, e)
	}
	if !strings.HasSuffix(f.urls[2], "&cursor=6") {
		t.Fatal(f.urls)
	}
	if len(c.Groups(map[int64]struct{}{5: {}, 6: {}})) != 1 {
		t.Fatal("wrong exclusion")
	}
	p, e := c.Save(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	var saved Collection
	if e = json.Unmarshal(b, &saved); e != nil || len(saved.Beatmaps) != 3 {
		t.Fatal(e, saved)
	}
}
func TestStalledAndIncomplete(t *testing.T) {
	for _, p := range [][]string{{`{"id":1,"beatmapCount":2}`, `{"hasMore":true,"beatmaps":[{"id":5,"beatmapset_id":9}]}`, `{"hasMore":true,"beatmaps":[{"id":5,"beatmapset_id":9}]}`}, {`{"id":1,"beatmapCount":2}`, `{"hasMore":false,"beatmaps":[{"id":5,"beatmapset_id":9}]}`}, {`{"id":1,"beatmapCount":true}`}, {`{"id":1,"beatmapCount":1,"beatmapsets":[{"id":1,"beatmaps":[{"id":5}]},{"id":2,"beatmaps":[{"id":5}]}]}`}} {
		if _, e := Fetch(context.Background(), &fake{pages: p}, 1); e == nil {
			t.Fatal(p)
		}
	}
}

func TestCollectionOrderAndDuplicateIdentity(t *testing.T) {
	body := `{"id":1,"beatmapCount":3,"beatmapsets":[{"id":20,"beatmaps":[{"id":9},{"id":9,"checksum":"ABC"},{"id":8}]},{"id":10,"beatmaps":[{"id":4}]}]}`
	c, err := Fetch(context.Background(), &fake{pages: []string{body}}, 1)
	if err != nil || len(c.Beatmaps) != 3 || c.Beatmaps[0].Hash() != "abc" {
		t.Fatal(c, err)
	}
	groups := c.Groups(map[int64]struct{}{9: {}})
	if order := c.SetIDs(groups); len(order) != 2 || order[0] != 20 || groups[20][0].ID != 8 {
		t.Fatal(order, groups)
	}
}

func TestRejectExplicitNull(t *testing.T) {
	for _, field := range []string{"unknownChecksums", "unsubmittedBeatmapCount", "beatmapsets"} {
		body := fmt.Sprintf(`{"id":1,"beatmapCount":0,"%s":null}`, field)
		if _, err := Fetch(context.Background(), &fake{pages: []string{body}}, 1); err == nil {
			t.Fatal(field)
		}
	}
}
