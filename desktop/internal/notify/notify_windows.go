//go:build windows

package notify

import (
	"runtime"
	"sync"
	"unsafe"

	"git.sr.ht/~jackmordaunt/go-toast/v2"
	"golang.org/x/sys/windows"
)

var (
	appDataOnce sync.Once

	winmm         = windows.NewLazySystemDLL("winmm.dll")
	procPlaySound = winmm.NewProc("PlaySoundW")

	user32          = windows.NewLazySystemDLL("user32.dll")
	procMessageBeep = user32.NewProc("MessageBeep")
)

const (
	sndAsync       = 0x0001
	sndNoDefault   = 0x0002
	sndMemory      = 0x0004
	sndAlias       = 0x00010000
	mbIconAsterisk = 0x00000040
)

func ensureAppData() {
	appDataOnce.Do(func() {
		_ = toast.SetAppData(toast.AppData{
			AppID: "Copperlit",
			GUID:  "{A6E1C745-8B8D-4497-9B2B-7EDEFDAF08BB}",
		})
	})
}

func sendPlatform(title, body string) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		ensureAppData()
		n := toast.Notification{
			AppID:    "Copperlit",
			Title:    title,
			Body:     body,
			Audio:    toast.Silent,
			Duration: toast.Short,
		}
		_ = n.Push()
	}()
}

func playSoundPlatform(kind SoundKind) bool {
	if wav := wavBytes(kind); len(wav) > 0 {
		if err := procPlaySound.Find(); err == nil {
			r, _, _ := procPlaySound.Call(
				uintptr(unsafe.Pointer(&wav[0])),
				0,
				uintptr(sndMemory|sndAsync|sndNoDefault),
			)
			runtime.KeepAlive(wav)
			if r != 0 {
				return true
			}
		}
	}
	if alias, err := windows.UTF16PtrFromString("SystemNotification"); err == nil {
		if err := procPlaySound.Find(); err == nil {
			r, _, _ := procPlaySound.Call(
				uintptr(unsafe.Pointer(alias)),
				0,
				uintptr(sndAlias|sndAsync|sndNoDefault),
			)
			if r != 0 {
				return true
			}
		}
	}
	if err := procMessageBeep.Find(); err == nil {
		r, _, _ := procMessageBeep.Call(uintptr(mbIconAsterisk))
		return r != 0
	}
	return false
}
