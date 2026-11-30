package tray

import (
	"fmt"
	"runtime"
	"sync"

	"fyne.io/systray"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

type Callbacks struct {
	OnLeftClick   func()
	OnToggleShow  func()
	OnTogglePill  func()
	OnToggleFloat func()
	OnToggleTimer func()
	OnSaveTime    func()
	OnSaveSolved  func()
	OnResetTimer  func()
	OnSyncNow     func()
	OnQuit        func()
}

type Controller struct {
	cb       Callbacks
	mu       sync.Mutex
	ready    bool
	stopOnce sync.Once
	stopCh   chan struct{}

	lastSnap        model.TimerSnapshot
	lastVisible     bool
	lastPulse       bool
	lastIconKey     string
	lastTitle       string
	lastTooltip     string
	lastStatusLabel string
	lastShowLabel   string
	lastPlayLabel   string
	lastHasProblem  bool
	lastHasTime     bool
	lastCanSolve    bool
	pillEnabled     bool
	lastPillLabel   string
	initialized     bool

	mStatus    *systray.MenuItem
	mShow      *systray.MenuItem
	mPill      *systray.MenuItem
	mFloat     *systray.MenuItem
	mPlayPause *systray.MenuItem
	mSave      *systray.MenuItem
	mSolve     *systray.MenuItem
	mReset     *systray.MenuItem
	mSync      *systray.MenuItem
	mQuit      *systray.MenuItem
}

func NewController(cb Callbacks) *Controller {
	return &Controller{
		cb:          cb,
		stopCh:      make(chan struct{}),
		lastVisible: true,
	}
}

func (c *Controller) Start() {
	select {
	case <-c.stopCh:
		return
	default:
	}

	// Register SetOnTapped before startPlatform() so Linux D-Bus exports
	// ItemIsMenu=false and separates left-click (Activate) from right-click menu.
	systray.SetOnTapped(func() {
		if c.cb.OnLeftClick != nil {
			c.cb.OnLeftClick()
		} else if c.cb.OnToggleShow != nil {
			c.cb.OnToggleShow()
		}
	})
	c.startPlatform()
}

func (c *Controller) Available() bool {
	return trayRegistered(c)
}

func (c *Controller) Stop() {
	c.stopOnce.Do(func() {
		c.mu.Lock()
		close(c.stopCh)
		ready := c.ready
		c.ready = false
		c.mu.Unlock()

		if ready {
			systray.Quit()
		}
	})
}

func (c *Controller) onReady() {
	select {
	case <-c.stopCh:
		systray.Quit()
		return
	default:
	}

	c.mu.Lock()
	snap := c.lastSnap
	visible := c.lastVisible
	pulse := c.lastPulse
	c.mu.Unlock()

	systray.SetIcon(RenderIcon(snap, pulse))
	systray.SetTitle("")
	systray.SetTooltip("Copperlit")

	mStatus := systray.AddMenuItem("Copperlit · Ready", "Current watch status")
	mStatus.Disable()
	mShow := systray.AddMenuItem("Hide Window", "Show or hide Copperlit")
	mPill := systray.AddMenuItem("Glass Pill (Click-Through)", "Toggle view-only transparent glass timer pill at top of screen")
	mFloat := systray.AddMenuItem("Float Always-On-Top HUD", "Pop out interactive floating timer")
	systray.AddSeparator()
	mPlayPause := systray.AddMenuItem("▶ Start Timer", "Start, pause, or resume the timer")
	mSave := systray.AddMenuItem("Save Elapsed Time", "Add elapsed minutes to problem")
	mSolve := systray.AddMenuItem("Save & Mark Solved", "Save elapsed time and mark problem Solved")
	mReset := systray.AddMenuItem("⏹ Stop & Reset Timer", "Reset active stopwatch/countdown")
	systray.AddSeparator()
	mSync := systray.AddMenuItem("Sync Now", "Sync contests and submissions from Codeforces")
	mQuit := systray.AddMenuItem("Quit Copperlit", "Exit application completely")

	c.mu.Lock()
	select {
	case <-c.stopCh:
		c.mu.Unlock()
		// If shutdown arrived while starting, the native tray can be stopped now.
		systray.Quit()
		return
	default:
	}
	c.mStatus = mStatus
	c.mShow = mShow
	c.mPill = mPill
	c.mFloat = mFloat
	c.mPlayPause = mPlayPause
	c.mSave = mSave
	c.mSolve = mSolve
	c.mReset = mReset
	c.mSync = mSync
	c.mQuit = mQuit
	c.ready = true
	c.initialized = false
	c.mu.Unlock()

	c.Update(snap, visible, pulse)

	go c.eventLoop(mShow, mPill, mFloat, mPlayPause, mSave, mSolve, mReset, mSync, mQuit)
}

func (c *Controller) eventLoop(
	mShow, mPill, mFloat, mPlayPause, mSave, mSolve, mReset, mSync, mQuit *systray.MenuItem,
) {
	for {
		select {
		case <-c.stopCh:
			return
		case <-systray.TrayOpenedCh:
			c.refreshMenuStatus()
		case <-mShow.ClickedCh:
			if c.cb.OnToggleShow != nil {
				c.cb.OnToggleShow()
			}
		case <-mPill.ClickedCh:
			if c.cb.OnTogglePill != nil {
				c.cb.OnTogglePill()
			}
		case <-mFloat.ClickedCh:
			if c.cb.OnToggleFloat != nil {
				c.cb.OnToggleFloat()
			}
		case <-mPlayPause.ClickedCh:
			if c.cb.OnToggleTimer != nil {
				c.cb.OnToggleTimer()
			}
		case <-mSave.ClickedCh:
			if c.cb.OnSaveTime != nil {
				c.cb.OnSaveTime()
			}
		case <-mSolve.ClickedCh:
			if c.cb.OnSaveSolved != nil {
				c.cb.OnSaveSolved()
			}
		case <-mReset.ClickedCh:
			if c.cb.OnResetTimer != nil {
				c.cb.OnResetTimer()
			}
		case <-mSync.ClickedCh:
			if c.cb.OnSyncNow != nil {
				c.cb.OnSyncNow()
			}
		case <-mQuit.ClickedCh:
			if c.cb.OnQuit != nil {
				c.cb.OnQuit()
			}
			return
		}
	}
}

func (c *Controller) onExit() {}

func (c *Controller) refreshMenuStatus() {
	c.mu.Lock()
	if !c.ready {
		c.mu.Unlock()
		return
	}
	snap := c.lastSnap
	_, _, statusLine, _ := formatTrayText(snap)
	if statusLine == c.lastStatusLabel {
		c.mu.Unlock()
		return
	}
	c.lastStatusLabel = statusLine
	mStatus := c.mStatus
	c.mu.Unlock()

	mStatus.SetTitle(statusLine)
}

func pillMenuTitle(enabled bool) string {
	if enabled {
		return "✓ Glass Pill (Click-Through)"
	}
	return "Glass Pill (Click-Through)"
}

func (c *Controller) SetPillEnabled(enabled bool) {
	label := pillMenuTitle(enabled)
	c.mu.Lock()
	c.pillEnabled = enabled
	if !c.ready || c.mPill == nil || label == c.lastPillLabel {
		c.mu.Unlock()
		return
	}
	c.lastPillLabel = label
	mPill := c.mPill
	c.mu.Unlock()

	mPill.SetTitle(label)
}

func (c *Controller) Update(snap model.TimerSnapshot, windowVisible bool, pulse bool) {
	title, tooltip, statusLine, playLabel := formatTrayText(snap)
	showLabel := "Hide Window"
	if !windowVisible {
		showLabel = "Show Window"
	}
	hasProblem := snap.Key != ""
	hasTime := snap.TotalMs > 0
	hasActiveTime := hasProblem && hasTime
	canSolve := hasProblem && snap.Kind != model.TimerKindTopic

	c.mu.Lock()
	c.lastSnap = snap
	c.lastVisible = windowVisible
	c.lastPulse = pulse
	if !c.ready {
		c.mu.Unlock()
		return
	}

	firstInit := !c.initialized
	c.initialized = true

	steps := 50.0 // 2% steps keep D-Bus updates light
	if runtime.GOOS == "windows" {
		steps = 25.0 // 4% steps reduce %TEMP% icon files and HICON handles on Windows
	}
	bucket := int(snap.Progress * steps)
	iconKey := fmt.Sprintf("%t:%t:%t:%s:%d:%t",
		snap.Running, snap.ElapsedMs > 0, snap.Overtime, snap.Mode, bucket, snap.Overtime && pulse)
	needIcon := firstInit || iconKey != c.lastIconKey
	if needIcon {
		c.lastIconKey = iconKey
	}

	needTitle := firstInit || title != c.lastTitle
	if needTitle {
		c.lastTitle = title
	}

	needTooltip := firstInit || tooltip != c.lastTooltip
	if needTooltip {
		c.lastTooltip = tooltip
	}

	// Only push mStatus changes on Linux/macOS when stopped/paused/idle or on first init so
	// running ticks do NOT spam DBusMenu LayoutUpdated while user clicks menu items.
	// On Windows, TrayOpenedCh does not fire and Win32 HMENU updates safely in-memory.
	needStatus := firstInit || ((!snap.Running || runtime.GOOS == "windows") && statusLine != c.lastStatusLabel)
	if needStatus {
		c.lastStatusLabel = statusLine
	}

	needShow := firstInit || showLabel != c.lastShowLabel
	if needShow {
		c.lastShowLabel = showLabel
	}

	needPlayLabel := firstInit || playLabel != c.lastPlayLabel
	if needPlayLabel {
		c.lastPlayLabel = playLabel
	}

	needHasProblem := firstInit || hasProblem != c.lastHasProblem
	if needHasProblem {
		c.lastHasProblem = hasProblem
	}

	needHasTime := firstInit || hasActiveTime != c.lastHasTime
	if needHasTime {
		c.lastHasTime = hasActiveTime
	}

	needCanSolve := firstInit || canSolve != c.lastCanSolve
	if needCanSolve {
		c.lastCanSolve = canSolve
	}

	pillLabel := pillMenuTitle(c.pillEnabled)
	needPill := (firstInit || pillLabel != c.lastPillLabel) && c.mPill != nil
	if needPill {
		c.lastPillLabel = pillLabel
	}

	mStatus := c.mStatus
	mShow := c.mShow
	mPill := c.mPill
	mPlayPause := c.mPlayPause
	mSave := c.mSave
	mSolve := c.mSolve
	mReset := c.mReset
	c.mu.Unlock()

	if needIcon {
		systray.SetIcon(RenderIcon(snap, pulse))
	}
	if needTitle {
		systray.SetTitle(title)
	}
	if needTooltip {
		systray.SetTooltip(tooltip)
	}
	if needStatus {
		mStatus.SetTitle(statusLine)
	}
	if needShow {
		mShow.SetTitle(showLabel)
	}
	if needPill && mPill != nil {
		mPill.SetTitle(pillLabel)
	}
	if needHasProblem {
		if hasProblem {
			mPlayPause.Enable()
		} else {
			mPlayPause.Disable()
		}
	}
	if needCanSolve {
		if canSolve {
			mSolve.Enable()
		} else {
			mSolve.Disable()
		}
	}
	if needPlayLabel {
		mPlayPause.SetTitle(playLabel)
	}
	if needHasTime {
		if hasActiveTime {
			mSave.Enable()
			mReset.Enable()
		} else {
			mSave.Disable()
			mReset.Disable()
		}
	}
}

func formatTrayText(snap model.TimerSnapshot) (title, tooltip, statusLine, playLabel string) {
	if snap.Key == "" {
		return "", "Copperlit · Nothing selected", "Nothing selected", "▶ Start Timer"
	}

	name := truncate(snap.ProblemName, 30)
	if name == "" {
		name = snap.Key
	}

	if snap.Running {
		stateTag := "Running"
		if snap.Overtime {
			stateTag = "OVERTIME"
		}
		return snap.ClockText,
			truncate(fmt.Sprintf("Copperlit · %s · %s (%s)", snap.ClockText, name, stateTag), 120),
			fmt.Sprintf("%s · %s", snap.ClockText, name),
			"⏸ Pause Timer"
	}

	if snap.ElapsedMs > 0 {
		return "⏸ " + snap.ClockText,
			truncate(fmt.Sprintf("Copperlit · %s · %s (Paused)", snap.ClockText, name), 120),
			fmt.Sprintf("Paused %s · %s", snap.ClockText, name),
			"▶ Resume Timer"
	}

	return "",
		truncate(fmt.Sprintf("Copperlit · Ready · %s", name), 120),
		fmt.Sprintf("Ready · %s", name),
		"▶ Start Timer"
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
