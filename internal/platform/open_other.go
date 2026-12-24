//go:build !windows

package platform

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
)

func launch(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("--open requires Windows")
	}
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	return exec.Command(command, path).Run()
}
