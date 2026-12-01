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
	OnTogglePill  func()
	OnToggleTimer func()
	OnSaveTime    func()
	OnSaveSolved  func()
	OnResetTimer  func()
	OnQuit        func()
}

type Controller struct {
	cb       Callbacks
	mu       sync.Mutex
	ready    bool
	stopOnce sync.Once
	stopCh   chan struct{}
	idleIcon []byte

	lastSnap        model.TimerSnapshot
	lastPulse       bool
	lastIconKey     string
	lastTitle       string
	lastTooltip     string
	lastStatusLabel string
	lastPlayLabel   string
	pillEnabled     bool
	lastPillLabel   string
	initialized     bool

	mStatus    *systray.MenuItem
	mPlayPause *systray.MenuItem
	mSave      *systray.MenuItem
	mSolve     *systray.MenuItem
	mReset     *systray.MenuItem
	mPill      *systray.MenuItem
	mQuit      *systray.MenuItem
}

func NewController(cb Callbacks, appIcon []byte) *Controller {
	return &Controller{
		cb:       cb,
		stopCh:   make(chan struct{}),
		idleIcon: platformAppIcon(appIcon),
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

	mStatus := systray.AddMenuItem("Copperlit · Ready", "Current watch status")
	mStatus.Disable()
	systray.AddSeparator()
	mPlayPause := systray.AddMenuItem("▶ Start Timer", "Start, pause, or resume the timer")
	mSave := systray.AddMenuItem("Save Time", "Save study time after at least 30 seconds")
	mSolve := systray.AddMenuItem("Save & Mark Solved", "Save elapsed time and mark problem Solved")
	mReset := systray.AddMenuItem("⏹ Reset Timer", "Reset active stopwatch/countdown")
	var mPill *systray.MenuItem
	if c.cb.OnTogglePill != nil {
		mPill = systray.AddMenuItem("Glass Pill", "Toggle transparent click-through glass timer pill")
	}
	systray.AddSeparator()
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
	c.mPlayPause = mPlayPause
	c.mSave = mSave
	c.mSolve = mSolve
	c.mReset = mReset
	c.mPill = mPill
	c.mQuit = mQuit
	c.ready = true
	c.initialized = false
	snap, pulse := c.lastSnap, c.lastPulse
	c.mu.Unlock()

	c.Update(snap, pulse)

	go c.eventLoop(mPlayPause, mSave, mSolve, mReset, mPill, mQuit)
}

func (c *Controller) eventLoop(
	mPlayPause, mSave, mSolve, mReset, mPill, mQuit *systray.MenuItem,
) {
	var pillCh <-chan struct{}
	if mPill != nil {
		pillCh = mPill.ClickedCh
	}
	for {
		select {
		case <-c.stopCh:
			return
		case <-systray.TrayOpenedCh:
			c.refreshMenuStatus()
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
		case <-pillCh:
			if c.cb.OnTogglePill != nil {
				c.cb.OnTogglePill()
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
		return "✓ Glass Pill"
	}
	return "Glass Pill"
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

func (c *Controller) Update(snap model.TimerSnapshot, pulse bool) {
	title, tooltip, statusLine, playLabel := formatTrayText(snap)
	actions := availableTimerActions(snap)

	c.mu.Lock()
	previous := c.lastSnap
	c.lastSnap = snap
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

	// Refresh the running clock on menu open or when the timer changes state.
	// On Windows, TrayOpenedCh does not fire and Win32 HMENU updates in memory.
	changedState := snap.Running != previous.Running || snap.Overtime != previous.Overtime ||
		snap.Kind != previous.Kind || snap.Key != previous.Key
	needStatus := firstInit || ((!snap.Running || changedState || runtime.GOOS == "windows") && statusLine != c.lastStatusLabel)
	if needStatus {
		c.lastStatusLabel = statusLine
	}

	needPlayLabel := firstInit || playLabel != c.lastPlayLabel
	if needPlayLabel {
		c.lastPlayLabel = playLabel
	}

	previousActions := availableTimerActions(previous)
	pillLabel := pillMenuTitle(c.pillEnabled)
	needPill := (firstInit || pillLabel != c.lastPillLabel) && c.mPill != nil
	if needPill {
		c.lastPillLabel = pillLabel
	}

	mStatus := c.mStatus
	mPill := c.mPill
	mPlayPause := c.mPlayPause
	mSave := c.mSave
	mSolve := c.mSolve
	mReset := c.mReset
	c.mu.Unlock()

	if needIcon {
		icon := c.idleIcon
		if snap.Running || snap.ElapsedMs > 0 || len(icon) == 0 {
			icon = RenderIcon(snap, pulse)
		}
		systray.SetIcon(icon)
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
	if needPill && mPill != nil {
		mPill.SetTitle(pillLabel)
	}
	if firstInit || actions.toggle != previousActions.toggle {
		setMenuEnabled(mPlayPause, actions.toggle)
	}
	if firstInit || actions.solve != previousActions.solve {
		setMenuEnabled(mSolve, actions.solve)
	}
	if needPlayLabel {
		mPlayPause.SetTitle(playLabel)
	}
	if firstInit || actions.save != previousActions.save {
		setMenuEnabled(mSave, actions.save)
	}
	if firstInit || actions.reset != previousActions.reset {
		setMenuEnabled(mReset, actions.reset)
	}
}

type timerActions struct {
	toggle bool
	save   bool
	solve  bool
	reset  bool
}

func availableTimerActions(snap model.TimerSnapshot) timerActions {
	if snap.Key == "" {
		return timerActions{}
	}
	return timerActions{
		toggle: true,
		save:   snap.TotalMs >= model.MinTimerSaveMs,
		solve:  snap.Kind == model.TimerKindProblem,
		reset:  snap.Running || snap.TotalMs > 0,
	}
}

func setMenuEnabled(item *systray.MenuItem, enabled bool) {
	if enabled {
		item.Enable()
	} else {
		item.Disable()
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
