package fsutil

import (
	"os"
	"path/filepath"
)

// Atomic publishes a completed file in the same directory. Failed writes leave
// existing files untouched. The callback must close any handles it opens.
func Atomic(dest string, write func(string) error) error {
	f, err := os.CreateTemp(filepath.Dir(dest), ".*.part")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err := f.Close(); err != nil {
		return err
	}
	if err := write(temp); err != nil {
		return err
	}
	return os.Rename(temp, dest)
}
