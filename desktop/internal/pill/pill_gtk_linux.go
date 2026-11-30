//go:build linux && cgo

package pill

/*
#cgo pkg-config: gtk+-3.0
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "pill_gtk_linux.h"
*/
import "C"

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"sync"
	"unsafe"
)

const platformSupported = true

var (
	gtkStateMu    sync.Mutex
	gtkPending    State
	gtkHasPending bool
	gtkQuit       bool
)

//export goPillIdleTick
func goPillIdleTick() C.int {
	gtkStateMu.Lock()
	quit := gtkQuit
	has := gtkHasPending
	st := gtkPending
	gtkHasPending = false
	gtkStateMu.Unlock()

	if quit {
		return 1
	}
	if !has {
		return 0
	}

	w, h := PillDimensions(st.ClockText)
	posMode := 0
	switch normalizePosition(st.Position) {
	case PosTopLeft:
		posMode = 1
	case PosTopRight:
		posMode = 2
	}
	cText := C.CString(st.ClockText)
	defer C.free(unsafe.Pointer(cText))

	C.pill_apply_state(
		cText,
		boolToCInt(st.Running),
		boolToCInt(st.Paused),
		boolToCInt(st.Overtime),
		boolToCInt(normalizeMode(st.Mode) == "down"),
		C.double(clamp01(st.Progress)),
		boolToCInt(st.Pulse),
		boolToCInt(normalizeTheme(st.Theme) == "light"),
		C.int(posMode),
		C.int(w),
		C.int(h),
	)
	return 0
}

func boolToCInt(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

// RunProcess runs the GTK3+Cairo click-through glass pill subprocess,
// reading newline-delimited State JSON frames from inherited pipe fd 3.
func RunProcess() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	pipe := os.NewFile(3, "timer-pill-pipe")
	if pipe == nil {
		return errors.New("missing pill control pipe")
	}
	defer pipe.Close()

	if C.pill_init_window() == 0 {
		return errors.New("failed to initialize GTK timer pill window")
	}

	gtkStateMu.Lock()
	gtkHasPending = false
	gtkQuit = false
	gtkStateMu.Unlock()

	go func() {
		scanner := bufio.NewScanner(pipe)
		scanner.Buffer(make([]byte, 1024), 64*1024)
		for scanner.Scan() {
			var st State
			if err := json.Unmarshal(scanner.Bytes(), &st); err != nil {
				continue
			}
			gtkStateMu.Lock()
			gtkPending = st
			gtkHasPending = true
			gtkStateMu.Unlock()
			C.pill_schedule_idle()
		}
		gtkStateMu.Lock()
		gtkQuit = true
		gtkStateMu.Unlock()
		C.pill_schedule_idle()
	}()

	C.pill_run_main()
	return nil
}
