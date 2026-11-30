//go:build linux

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/rpc"
	"os"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2"
)

// WindowBridge is bound only inside the Linux window process. Its connection
// goes to the owning desktop process over an inherited, private socket.
type WindowBridge struct {
	core *rpc.Client
	busy atomic.Int32
	mini atomic.Bool

	mu        sync.Mutex
	protected bool
	view      json.RawMessage
}

type DesktopView struct {
	Mini bool            `json:"mini"`
	View json.RawMessage `json:"view"`
}

func (b *WindowBridge) Call(method string, args []json.RawMessage) (json.RawMessage, error) {
	// A read-only status check can wait on the OS keyring in the core.
	if method != "GetCloudSyncStatus" {
		b.busy.Add(1)
		defer b.busy.Add(-1)
	}
	var result json.RawMessage
	err := b.core.Call("Core.Call", DesktopCall{Method: method, Args: args}, &result)
	return result, err
}

func (b *WindowBridge) GetView() DesktopView {
	b.mu.Lock()
	defer b.mu.Unlock()
	return DesktopView{Mini: b.mini.Load(), View: b.view}
}

func (b *WindowBridge) SaveView(view json.RawMessage) {
	b.mu.Lock()
	b.view = view
	b.mu.Unlock()
}

func (b *WindowBridge) Protect(protected bool) {
	b.mu.Lock()
	becameIdle := b.protected && !protected
	b.protected = protected
	b.mu.Unlock()
	if becameIdle {
		b.core.Go("Core.WindowIdle", struct{}{}, &struct{}{}, nil)
	}
}

type windowControl struct {
	ready   chan struct{}
	window  *wailsWindow
	bridge  *WindowBridge
	closing atomic.Bool
}

func (c *windowControl) Apply(command WindowCommand, result *WindowResult) error {
	<-c.ready
	switch command.Kind {
	case windowQuit:
		if !c.closing.CompareAndSwap(false, true) {
			return nil
		}
	case windowSetMini, windowShow:
		c.bridge.mini.Store(command.Mini)
	case windowSuspend:
		*result = c.suspend()
		return nil
	}
	var err error
	*result, err = c.window.apply(command)
	return err
}

func (c *windowControl) suspend() WindowResult {
	if c.bridge.busy.Load() != 0 {
		return WindowResult{Retry: true}
	}
	c.bridge.mu.Lock()
	protected, view := c.bridge.protected, c.bridge.view
	c.bridge.mu.Unlock()
	if protected {
		return WindowResult{}
	}

	c.window.mu.Lock()
	defer c.window.mu.Unlock()
	if !c.bridge.mini.Load() {
		c.window.rememberPlacement()
	}
	return WindowResult{Suspended: true, Placement: c.window.placement, View: view}
}

func runWindowProcess() error {
	backend, err := inheritedWindowSocket(3, "desktop-backend")
	if err != nil {
		return err
	}
	core := rpc.NewClient(backend)
	defer core.Close()
	control, err := inheritedWindowSocket(4, "desktop-control")
	if err != nil {
		return err
	}
	defer control.Close()

	var boot WindowBoot
	if err := core.Call("Core.Boot", struct{}{}, &boot); err != nil {
		return err
	}
	opts, err := desktopOptions(boot.DataDir, boot.Theme, boot.Placement)
	if err != nil {
		return err
	}
	bridge := &WindowBridge{core: core, view: boot.View, protected: true}
	bridge.mini.Store(boot.Mini)
	controller := &windowControl{ready: make(chan struct{}), bridge: bridge}
	opts.OnStartup = func(ctx context.Context) {
		controller.window = &wailsWindow{
			ctx:       ctx,
			placement: WindowPlacement{Width: opts.Width, Height: opts.Height, Maximized: boot.Placement.Maximized},
		}
		if boot.Mini {
			_, _ = controller.window.apply(WindowCommand{Kind: windowSetMini, Mini: true})
		}
		close(controller.ready)
	}
	opts.OnBeforeClose = func(context.Context) bool {
		if controller.closing.Load() {
			return false
		}
		core.Go("Core.Close", struct{}{}, &struct{}{}, nil)
		return true
	}
	opts.Bind = []any{bridge}

	server := rpc.NewServer()
	if err := server.RegisterName("Window", controller); err != nil {
		return err
	}
	go func() {
		server.ServeConn(control)
		// The core can disappear at logout or after an unexpected exit.
		_ = controller.Apply(WindowCommand{Kind: windowQuit}, &WindowResult{})
	}()
	return wails.Run(opts)
}

func inheritedWindowSocket(fd uintptr, name string) (net.Conn, error) {
	file := os.NewFile(fd, name)
	defer file.Close()
	return net.FileConn(file)
}
