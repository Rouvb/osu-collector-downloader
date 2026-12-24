//go:build !windows

package songs

import "io/fs"

func isReparse(_ string, _ fs.DirEntry) (bool, error) { return false, nil }
