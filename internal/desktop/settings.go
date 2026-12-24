package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"osu-collector-downloader/internal/download"
	"osu-collector-downloader/internal/fsutil"
	"osu-collector-downloader/internal/songs"
)

type Settings struct {
	Output        string `json:"output"`
	Songs         string `json:"songs"`
	Mirror        string `json:"mirror"`
	Interval      int    `json:"interval"`
	SkipInstalled bool   `json:"skipInstalled"`
	NoVideo       bool   `json:"noVideo"`
	Language      string `json:"language"`
}

func SettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "osu-collector-downloader", "settings.json"), nil
}

func LoadSettings(path string) (Settings, error) {
	folder := songs.Default()
	defaults := Settings{Output: "beatmap", Songs: folder, Mirror: "hinai", Interval: 2, SkipInstalled: folder != "", Language: "ko"}
	opt := defaults
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		importQt(&opt)
	case err != nil:
		return defaults, err
	default:
		if err := json.Unmarshal(data, &opt); err != nil {
			return defaults, err
		}
	}
	if _, ok := download.Mirrors[opt.Mirror]; !ok {
		opt.Mirror = defaults.Mirror
	}
	opt.Interval = max(2, min(3600, opt.Interval))
	if opt.Language != "en" {
		opt.Language = "ko"
	}
	return opt, nil
}

func (opt Settings) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(opt, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.Atomic(path, func(tmp string) error {
		return os.WriteFile(tmp, data, 0600)
	})
}
