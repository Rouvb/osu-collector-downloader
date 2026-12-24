package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Expand the home directory and common variable forms in paths pasted into the UI.
var variable = regexp.MustCompile(`%[^%/\\]+%|\$\{[^}]+\}|\$[A-Za-z_][A-Za-z_0-9]*`)

func Absolute(value string) (string, error) {
	p := strings.Trim(strings.TrimSpace(value), `"`)
	if strings.TrimSpace(p) == "" {
		return "", errors.New("choose a folder")
	}
	p = variable.ReplaceAllStringFunc(p, func(name string) string {
		key := strings.Trim(name, "%${}")
		if s, ok := os.LookupEnv(key); ok {
			return s
		}
		return name
	})
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[1:])
	}
	return filepath.Abs(p)
}
