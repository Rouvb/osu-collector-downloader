//go:build windows

package songs

import (
	"io/fs"
	"syscall"
)

func isReparse(_ string, d fs.DirEntry) (bool, error) {
	i, e := d.Info()
	if e != nil {
		return false, e
	}
	a, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}
