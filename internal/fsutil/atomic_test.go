package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "output")
	if e := os.WriteFile(p, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := Atomic(p, func(tmp string) error { os.WriteFile(tmp, []byte("partial"), 0600); return errors.New("fail") }); e == nil {
		t.Fatal("missing error")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
	if e := Atomic(p, func(tmp string) error { return os.WriteFile(tmp, []byte("new"), 0600) }); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(p)
	if string(b) != "new" {
		t.Fatal(string(b))
	}
}
