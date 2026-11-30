//go:build windows

package pill

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const platformSupported = true

// RunProcess is unused on Windows because the glass pill runs in-process.
func RunProcess() error {
	return nil
}

const (
	wsPopup = 0x80000000

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swHide           = 0
	swShowNoActivate = 4

	hwndTopMost    = ^uintptr(0) // (HWND)-1
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
	swpNoActivate  = 0x0010
	swpShowWindow  = 0x0040
	swpHideWindow  = 0x0080
	spiGetWorkArea = 0x0030

	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmApp         = 0x8000
	wmPillUpdate  = wmApp + 1
	wmPillHide    = wmApp + 2
	ulwAlpha      = 0x00000002
	acSrcOver     = 0x00
	acSrcAlpha    = 0x01
	dibRGBColors  = 0
	biRGB         = 0
)

type winPoint struct {
	X int32
	Y int32
}

type winSize struct {
	CX int32
	CY int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type blendFunction struct {
	BlendOp             uint8
	BlendFlags          uint8
	SourceConstantAlpha uint8
	AlphaFormat         uint8
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procShowWindow           = user32.NewProc("ShowWindow")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procUpdateLayeredWindow  = user32.NewProc("UpdateLayeredWindow")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")

	gdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")

	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

type windowsDriver struct {
	mu      sync.Mutex
	started bool
	stopped bool
	hwnd    uintptr
	state   State
	doneCh  chan struct{}
	visible atomic.Bool
}

var pillWndProc = syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}
})

func newPlatformDriver() driver {
	return &windowsDriver{}
}

func (d *windowsDriver) Show(st State) error {
	d.mu.Lock()
	d.state = st
	if d.stopped {
		d.mu.Unlock()
		return nil
	}
	if !d.started {
		ready := make(chan error, 1)
		done := make(chan struct{})
		d.started = true
		d.doneCh = done
		d.mu.Unlock()

		go d.runLoop(ready, done)
		if err := <-ready; err != nil {
			d.mu.Lock()
			d.started = false
			d.hwnd = 0
			d.doneCh = nil
			d.mu.Unlock()
			return err
		}
	} else {
		d.mu.Unlock()
	}
	d.visible.Store(true)
	d.post(wmPillUpdate)
	return nil
}

func (d *windowsDriver) Update(st State) {
	d.mu.Lock()
	d.state = st
	hwnd := d.hwnd
	d.mu.Unlock()
	if hwnd != 0 && d.visible.Load() {
		_, _, _ = procPostMessageW.Call(hwnd, wmPillUpdate, 0, 0)
	}
}

func (d *windowsDriver) Hide() {
	d.visible.Store(false)
	d.post(wmPillHide)
}

func (d *windowsDriver) Stop() {
	d.visible.Store(false)
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		return
	}
	d.stopped = true
	hwnd := d.hwnd
	done := d.doneCh
	d.mu.Unlock()

	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	if done != nil {
		<-done
	}
}

func (d *windowsDriver) post(msg uint32) {
	d.mu.Lock()
	hwnd := d.hwnd
	d.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, uintptr(msg), 0, 0)
	}
}

func (d *windowsDriver) runLoop(ready chan<- error, done chan struct{}) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString("CopperlitGlassPillWindow")
	title, _ := windows.UTF16PtrFromString("Copperlit Timer Pill")

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   pillWndProc,
		HInstance:     hInst,
		LpszClassName: className,
	}
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		// Ignore ERROR_CLASS_ALREADY_EXISTS across repeated initializations if any.
		if err := windows.GetLastError(); err != windows.ERROR_CLASS_ALREADY_EXISTS {
			ready <- err
			return
		}
	}

	exStyle := uintptr(wsExLayered | wsExTransparent | wsExTopmost | wsExNoActivate | wsExToolWindow)
	hwnd, _, createErr := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 104, 28,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		if createErr == nil {
			createErr = errors.New("CreateWindowExW failed")
		}
		ready <- createErr
		return
	}

	d.mu.Lock()
	d.hwnd = hwnd
	d.mu.Unlock()
	ready <- nil

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		switch msg.Message {
		case wmPillUpdate:
			if d.visible.Load() {
				d.mu.Lock()
				st := d.state
				d.mu.Unlock()
				d.paintLayered(hwnd, st)
			}
		case wmPillHide:
			_, _, _ = procShowWindow.Call(hwnd, swHide)
		default:
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}

	d.mu.Lock()
	if d.hwnd == hwnd {
		d.hwnd = 0
	}
	d.mu.Unlock()
}

func (d *windowsDriver) paintLayered(hwnd uintptr, st State) {
	pixels, w, h := RenderBGRA(st)
	if w <= 0 || h <= 0 || len(pixels) < w*h*4 {
		return
	}

	var wa winRect
	if ok, _, _ := procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0); ok == 0 {
		wa = winRect{Left: 0, Top: 0, Right: 1280, Bottom: 720}
	}
	x, y := PillOrigin(int(wa.Left), int(wa.Top), int(wa.Right-wa.Left), w, st.Position)

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return
	}
	defer procDeleteDC.Call(memDC)

	bmi := bitmapInfo{
		BmiHeader: bitmapInfoHeader{
			BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			BiWidth:       int32(w),
			BiHeight:      -int32(h), // top-down
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: biRGB,
		},
	}

	var bitsPtr unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		screenDC,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bitsPtr)),
		0,
		0,
	)
	if hbmp == 0 || bitsPtr == nil {
		return
	}
	defer procDeleteObject.Call(hbmp)

	dst := unsafe.Slice((*byte)(bitsPtr), len(pixels))
	copy(dst, pixels)

	oldBmp, _, _ := procSelectObject.Call(memDC, hbmp)
	defer procSelectObject.Call(memDC, oldBmp)

	dstPt := winPoint{X: int32(x), Y: int32(y)}
	winSz := winSize{CX: int32(w), CY: int32(h)}
	srcPt := winPoint{X: 0, Y: 0}
	blend := blendFunction{
		BlendOp:             acSrcOver,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}

	_, _, _ = procUpdateLayeredWindow.Call(
		hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&dstPt)),
		uintptr(unsafe.Pointer(&winSz)),
		memDC,
		uintptr(unsafe.Pointer(&srcPt)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		hwndTopMost,
		0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate|swpShowWindow,
	)
}
