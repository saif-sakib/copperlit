//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/rpc"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/tray"
	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// Use the existing Wails activation name so launchers can still raise a
// running instance when it was started by an older version.
const (
	activationName = "org.wails_app_" + singleInstanceID + ".SingleInstance"
	activationPath = "/org/wails_app_" + singleInstanceID + "/SingleInstance"
)

type appActivation chan struct{}

func (a appActivation) SendMessage(_ string) *dbus.Error {
	select {
	case a <- struct{}{}:
	default:
	}
	return nil
}

func runPlatformDesktop(windowProcess bool) error {
	if windowProcess {
		return runWindowProcess()
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return runDesktopInProcess(nil)
	}
	defer conn.Close()
	activate := make(appActivation, 1)
	if err := conn.Export(activate, activationPath, activationName); err != nil {
		return err
	}
	reply, err := conn.RequestName(activationName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}
	if reply == dbus.RequestNameReplyExists {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return conn.Object(activationName, activationPath).
			CallWithContext(ctx, activationName+".SendMessage", 0, "{}").Err
	}
	if !tray.HostAvailable(conn) {
		return runDesktopInProcess(activate)
	}

	store, err := db.Open("")
	if err != nil {
		return err
	}
	app := NewApp(store, appIconPNG)
	defer app.shutdown(nil)
	window := &linuxWindow{app: app, done: make(chan error, 1)}
	app.window = window
	app.startCore()
	if _, err := window.apply(WindowCommand{Kind: windowShow}); err != nil {
		return err
	}
	go app.listenActivation(activate)
	return <-window.done
}

type linuxWindow struct {
	app *App

	mu        sync.Mutex
	session   *windowProcess
	visible   bool
	mini      bool
	quitting  bool
	suspend   *time.Timer
	hideCycle uint64
	placement WindowPlacement
	view      json.RawMessage
	done      chan error
}

type windowProcess struct {
	cmd      *exec.Cmd
	control  *rpc.Client
	backend  net.Conn
	released bool
}

func (w *linuxWindow) apply(command WindowCommand) (WindowResult, error) {
	w.mu.Lock()
	session := w.session
	switch command.Kind {
	case windowShow:
		w.visible = true
		w.mini = command.Mini
		w.cancelSuspension()
		if session == nil && !w.quitting {
			err := w.launch()
			w.mu.Unlock()
			return WindowResult{}, err
		}
	case windowHide:
		w.visible = false
		w.scheduleSuspension()
	case windowSetMini:
		w.mini = command.Mini
	case windowQuit:
		w.quitting = true
		w.cancelSuspension()
		if session == nil {
			w.done <- nil
		} else {
			session.quit()
		}
		w.mu.Unlock()
		return WindowResult{}, nil
	}
	if session == nil || session.released || w.quitting {
		w.mu.Unlock()
		if command.Kind == windowOpenFile || command.Kind == windowSaveFile {
			return WindowResult{}, errors.New("window not ready")
		}
		return WindowResult{}, nil
	}
	w.mu.Unlock()
	return session.apply(command)
}

func (w *linuxWindow) emit(name string, args ...any) {
	w.mu.Lock()
	session := w.session
	live := session != nil && !session.released && !w.quitting
	w.mu.Unlock()
	if !live {
		return
	}
	command := WindowCommand{Kind: windowEvent, Name: name}
	for _, arg := range args {
		data, err := json.Marshal(arg)
		if err != nil {
			return
		}
		command.Data = append(command.Data, data)
	}
	session.control.Go("Window.Apply", command, &WindowResult{}, nil)
}

func (w *linuxWindow) cancelSuspension() {
	w.hideCycle++
	if w.suspend != nil {
		w.suspend.Stop()
		w.suspend = nil
	}
}

func (w *linuxWindow) scheduleSuspension() {
	w.cancelSuspension()
	session := w.session
	if session == nil || w.visible || w.quitting {
		return
	}
	cycle := w.hideCycle
	w.suspend = time.AfterFunc(time.Second, func() {
		w.release(session, cycle)
	})
}

func (w *linuxWindow) release(session *windowProcess, cycle uint64) {
	w.mu.Lock()
	if w.session != session || w.hideCycle != cycle || w.visible || w.quitting {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()

	result, err := session.apply(WindowCommand{Kind: windowSuspend})

	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil || w.session != session || w.hideCycle != cycle || w.visible || w.quitting {
		return
	}
	if result.Retry {
		w.scheduleSuspension()
		return
	}
	if result.Suspended {
		w.placement, w.view = result.Placement, result.View
		session.released = true
		session.quit()
	}
}

func (w *linuxWindow) launch() error {
	backend, backendFile, err := windowSocketPair()
	if err != nil {
		return err
	}
	defer backendFile.Close()
	control, controlFile, err := windowSocketPair()
	if err != nil {
		backend.Close()
		return err
	}
	defer controlFile.Close()

	cfg, _ := w.app.store.GetSettings()
	core := &desktopCore{
		app:     w.app,
		methods: desktopMethods(w.app),
		boot: WindowBoot{
			DataDir: w.app.store.DataDir(), Theme: cfg.Theme,
			Placement: w.placement, Mini: w.mini, View: w.view,
		},
	}
	server := rpc.NewServer()
	if err := server.RegisterName("Core", core); err != nil {
		backend.Close()
		control.Close()
		return err
	}
	// An installer can replace the path while the core is still running.
	// Start the window from the same executable as its RPC peer.
	cmd := exec.Command("/proc/self/exe", "--desktop-window")
	cmd.Args[0] = "copperlit"
	cmd.ExtraFiles = []*os.File{backendFile, controlFile}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		backend.Close()
		control.Close()
		return err
	}
	session := &windowProcess{cmd: cmd, control: rpc.NewClient(control), backend: backend}
	core.idle = func() {
		w.mu.Lock()
		if w.session == session && !w.visible && !session.released {
			w.scheduleSuspension()
		}
		w.mu.Unlock()
	}
	w.session = session
	go server.ServeConn(backend)
	go w.waitWindow(session)
	return nil
}

func (w *linuxWindow) waitWindow(session *windowProcess) {
	err := session.cmd.Wait()
	_ = session.control.Close()
	_ = session.backend.Close()

	w.mu.Lock()
	defer w.mu.Unlock()
	w.session = nil
	w.cancelSuspension()
	if w.quitting {
		w.done <- nil
		return
	}
	if !session.released {
		w.done <- err
		return
	}
	if w.visible {
		if err := w.launch(); err != nil {
			w.done <- err
		}
	}
}

func (p *windowProcess) apply(command WindowCommand) (WindowResult, error) {
	var result WindowResult
	err := p.control.Call("Window.Apply", command, &result)
	return result, err
}

func (p *windowProcess) quit() {
	p.control.Go("Window.Apply", WindowCommand{Kind: windowQuit}, &WindowResult{}, nil)
	time.AfterFunc(3*time.Second, func() {
		_ = p.cmd.Process.Kill()
	})
}

func windowSocketPair() (net.Conn, *os.File, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	local := os.NewFile(uintptr(fds[0]), "desktop-core")
	remote := os.NewFile(uintptr(fds[1]), "desktop-window")
	conn, err := net.FileConn(local)
	_ = local.Close()
	if err != nil {
		_ = remote.Close()
		return nil, nil, fmt.Errorf("connect desktop window: %w", err)
	}
	return conn, remote, nil
}
