package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	windowShow = iota
	windowHide
	windowMinimize
	windowIsMinimized
	windowSetMini
	windowQuit
	windowOpenURL
	windowOpenFile
	windowSaveFile
	windowEvent
	windowSuspend
)

// WindowCommand and WindowResult also carry native window operations over the
// private connection to the Linux window process.
type WindowCommand struct {
	Kind int
	Mini bool
	URL  string
	Open runtime.OpenDialogOptions
	Save runtime.SaveDialogOptions
	Name string
	Data []json.RawMessage
}

type WindowResult struct {
	Minimized bool
	Path      string
	Suspended bool
	Retry     bool
	Placement WindowPlacement
	View      json.RawMessage
}

type WindowPlacement struct {
	Width     int
	Height    int
	Maximized bool
}

type appWindow interface {
	apply(WindowCommand) (WindowResult, error)
	emit(string, ...any)
}

type wailsWindow struct {
	ctx       context.Context
	mu        sync.Mutex
	mini      bool
	placement WindowPlacement
}

func (w *wailsWindow) emit(name string, args ...any) {
	runtime.EventsEmit(w.ctx, name, args...)
}

func (w *wailsWindow) rememberPlacement() {
	width, height := runtime.WindowGetSize(w.ctx)
	if width >= 680 && height >= 480 {
		w.placement = WindowPlacement{Width: width, Height: height, Maximized: runtime.WindowIsMaximised(w.ctx)}
	}
}

func (w *wailsWindow) setMini(on bool) {
	w.mini = on
	if on {
		w.rememberPlacement()
		runtime.WindowUnmaximise(w.ctx)
		runtime.WindowSetMinSize(w.ctx, 300, 168)
		runtime.WindowSetSize(w.ctx, 332, 186)
		runtime.WindowSetAlwaysOnTop(w.ctx, true)
	} else {
		runtime.WindowSetAlwaysOnTop(w.ctx, false)
		runtime.WindowSetMinSize(w.ctx, 680, 480)
		runtime.WindowSetSize(w.ctx, w.placement.Width, w.placement.Height)
		if w.placement.Maximized {
			runtime.WindowMaximise(w.ctx)
		}
	}
	w.emit("mini:mode", on)
}

func (w *wailsWindow) apply(command WindowCommand) (WindowResult, error) {
	var result WindowResult
	var err error
	switch command.Kind {
	case windowShow:
		runtime.WindowShow(w.ctx)
		if runtime.WindowIsMinimised(w.ctx) {
			runtime.WindowUnminimise(w.ctx)
		}
		w.mu.Lock()
		if command.Mini != w.mini {
			w.setMini(command.Mini)
		}
		w.mu.Unlock()
	case windowHide:
		runtime.WindowHide(w.ctx)
	case windowMinimize:
		runtime.WindowMinimise(w.ctx)
	case windowIsMinimized:
		result.Minimized = runtime.WindowIsMinimised(w.ctx)
	case windowSetMini:
		w.mu.Lock()
		w.setMini(command.Mini)
		w.mu.Unlock()
	case windowQuit:
		runtime.Quit(w.ctx)
	case windowOpenURL:
		runtime.BrowserOpenURL(w.ctx, command.URL)
	case windowOpenFile:
		result.Path, err = runtime.OpenFileDialog(w.ctx, command.Open)
	case windowSaveFile:
		result.Path, err = runtime.SaveFileDialog(w.ctx, command.Save)
	case windowEvent:
		args := make([]any, len(command.Data))
		for i, arg := range command.Data {
			args[i] = arg
		}
		w.emit(command.Name, args...)
	default:
		err = errors.New("unsupported native window operation")
	}
	return result, err
}

func desktopOptions(dataDir, theme string, placement WindowPlacement) (*options.App, error) {
	distFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return nil, err
	}
	if placement.Width < 680 || placement.Height < 480 {
		placement = WindowPlacement{Width: 1180, Height: 720}
	}
	windowState := options.Normal
	if placement.Maximized {
		windowState = options.Maximised
	}
	winTheme := windows.Dark
	if theme == "light" {
		winTheme = windows.Light
	}
	gpuPolicy := linux.WebviewGpuPolicyNever
	acceleration, configured := os.LookupEnv("COPPERLIT_WEBVIEW_ACCELERATION")
	if !configured {
		acceleration = os.Getenv("UPSOLVE_WEBVIEW_ACCELERATION")
	}
	if acceleration == "1" {
		gpuPolicy = linux.WebviewGpuPolicyOnDemand
	}
	return &options.App{
		Title:            "Copperlit",
		Width:            placement.Width,
		Height:           placement.Height,
		MinWidth:         680,
		MinHeight:        480,
		WindowStartState: windowState,
		AssetServer:      &assetserver.Options{Assets: distFS},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 255},
		Linux: &linux.Options{
			Icon:             appIconPNG,
			ProgramName:      "copperlit",
			WebviewGpuPolicy: gpuPolicy,
		},
		Windows: &windows.Options{
			WebviewUserDataPath:  filepath.Join(dataDir, "webview2"),
			Theme:                winTheme,
			DisablePinchZoom:     true,
			IsZoomControlEnabled: false,
			WindowClassName:      "CopperlitWindow",
		},
	}, nil
}

// Keep activation interoperable with previously installed binaries.
const singleInstanceID = "upsolve_tracker_saif_sakib"

func runDesktopInProcess(activate <-chan struct{}) error {
	store, err := db.Open("")
	if err != nil {
		return err
	}
	defer store.Close()
	cfg, _ := store.GetSettings()
	opts, err := desktopOptions(store.DataDir(), cfg.Theme, WindowPlacement{})
	if err != nil {
		return err
	}

	app := NewApp(store, appIconPNG)
	opts.Bind = []any{app}
	opts.OnStartup = func(ctx context.Context) {
		app.startup(ctx)
		if activate != nil {
			go app.listenActivation(activate)
		}
	}
	opts.OnBeforeClose = app.beforeClose
	opts.OnShutdown = app.shutdown
	if activate == nil {
		opts.SingleInstanceLock = &options.SingleInstanceLock{
			UniqueId:               singleInstanceID,
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		}
	}
	return wails.Run(opts)
}
