package platform

import "path/filepath"

func Open(path string) error {
	p, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	return launch(p)
}
