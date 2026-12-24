package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"osu-collector-downloader/internal/desktop"
	"osu-collector-downloader/internal/fsutil"
	"osu-collector-downloader/internal/netclient"
	"osu-collector-downloader/internal/platform"
	"osu-collector-downloader/internal/songs"
)

//go:embed ui
var files embed.FS

type App struct {
	ctx        context.Context
	session    *desktop.Session
	settingsMu sync.Mutex
	path       string
}

func (a *App) Settings() desktop.Settings {
	opt, err := desktop.LoadSettings(a.path)
	if err != nil {
		log.Print(err)
	}
	return opt
}

func (a *App) SaveSettings(opt desktop.Settings) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if dir, err := fsutil.Absolute(opt.Output); err == nil {
		opt.Output = dir
	}
	return opt.Save(a.path)
}

func (a *App) Start(req desktop.Request) error { return a.session.Start(req) }
func (a *App) Poll() desktop.Status            { return a.session.Poll() }
func (a *App) Stop()                           { a.session.Stop() }

func (a *App) Browse(initial string, library bool, title string) (string, error) {
	dir, _ := fsutil.Absolute(initial)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		dir = ""
	}
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		DefaultDirectory: dir, Title: title, CanCreateDirectories: !library,
	})
	if err != nil || path == "" || !library {
		return path, err
	}
	return songs.Resolve(path)
}

func (a *App) OpenFolder(value string) error {
	dir, err := fsutil.Absolute(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return platform.Open(dir)
}

func (a *App) Export(title string) (int, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: title, DefaultFilename: "installed-beatmap-ids.txt",
		Filters: []runtime.FileFilter{{DisplayName: "Text (*.txt)", Pattern: "*.txt"}},
	})
	if err != nil || path == "" {
		return 0, err
	}
	if filepath.Ext(path) == "" {
		path += ".txt"
	}
	return a.session.Export(path)
}

func main() {
	path, err := desktop.SettingsPath()
	if err != nil {
		log.Fatal(err)
	}
	client, err := netclient.New(netclient.MinInterval, 10*time.Minute, 1)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	app := &App{session: desktop.New(client), path: path}
	defer app.session.Close()
	assets, err := fs.Sub(files, "ui")
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title: "osu!Collector Downloader", Width: 1060, Height: 800, MinWidth: 800, MinHeight: 620,
		BackgroundColour: options.NewRGB(22, 21, 30),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{app},
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose: func(context.Context) bool {
			app.session.Close()
			return false
		},
		Windows: &windows.Options{Theme: windows.Dark, DisablePinchZoom: true,
			CustomTheme: &windows.ThemeSettings{DarkModeTitleBar: windows.RGB(22, 21, 30),
				DarkModeTitleBarInactive: windows.RGB(22, 21, 30), DarkModeTitleText: windows.RGB(245, 242, 249),
				DarkModeTitleTextInactive: windows.RGB(178, 174, 193)}},
	})
	if err != nil {
		log.Print(err)
	}
}
