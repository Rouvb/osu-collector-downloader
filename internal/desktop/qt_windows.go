package desktop

import (
	"strconv"

	"golang.org/x/sys/windows/registry"
)

// Read PyQt's QSettings once, leaving the Python installation untouched.
func importQt(opt *Settings) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Rouvb\osu-collector-downloader`, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	value := func(name string) string {
		if s, _, err := key.GetStringValue(name); err == nil {
			return s
		}
		if n, _, err := key.GetIntegerValue(name); err == nil {
			return strconv.FormatUint(n, 10)
		}
		return ""
	}
	for name, dst := range map[string]*string{"output": &opt.Output, "songs": &opt.Songs, "mirror": &opt.Mirror} {
		if s, _, err := key.GetStringValue(name); err == nil {
			*dst = s
		}
	}
	opt.SkipInstalled = opt.Songs != ""
	if v, err := strconv.Atoi(value("interval")); err == nil {
		opt.Interval = v
	}
	for name, dst := range map[string]*bool{"no_video": &opt.NoVideo, "skip_installed": &opt.SkipInstalled} {
		if v, err := strconv.ParseBool(value(name)); err == nil {
			*dst = v
		}
	}
}
