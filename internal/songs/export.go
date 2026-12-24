package songs

import (
	"bufio"
	"errors"
	"os"
	"sort"
	"strconv"

	"osu-collector-downloader/internal/fsutil"
)

func (i Installed) Export(path string) error {
	ids := make([]int64, 0, len(i.IDs))
	for id := range i.IDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	return fsutil.Atomic(path, func(temp string) error {
		f, e := os.Create(temp)
		if e != nil {
			return e
		}
		w := bufio.NewWriter(f)
		for _, id := range ids {
			if _, e = w.WriteString(strconv.FormatInt(id, 10) + "\n"); e != nil {
				break
			}
		}
		return errors.Join(e, w.Flush(), f.Close())
	})
}
