package pill

import (
	"math"
	"strings"
	"sync"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

const (
	PosTopCenter = model.PillPosTopCenter
	PosTopLeft   = model.PillPosTopLeft
	PosTopRight  = model.PillPosTopRight
)

// State represents the view-only clock payload rendered in the click-through glass pill.
type State struct {
	ClockText string  `json:"clockText"`
	Running   bool    `json:"running"`
	Paused    bool    `json:"paused"`
	Overtime  bool    `json:"overtime"`
	Mode      string  `json:"mode"`     // "up" or "down"
	Progress  float64 `json:"progress"` // 0..1
	Pulse     bool    `json:"pulse"`
	Theme     string  `json:"theme"`    // "dark" or "light"
	Position  string  `json:"position"` // "top_center", "top_left", "top_right"
}

func normalizeTheme(theme string) string {
	if strings.EqualFold(strings.TrimSpace(theme), "light") {
		return "light"
	}
	return "dark"
}

func normalizePosition(position string) string {
	switch strings.TrimSpace(position) {
	case PosTopLeft:
		return PosTopLeft
	case PosTopRight:
		return PosTopRight
	default:
		return PosTopCenter
	}
}

func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "down") {
		return "down"
	}
	return "up"
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

// StateFromSnapshot builds a normalized pill State from a TimerSnapshot and appearance prefs.
func StateFromSnapshot(snap model.TimerSnapshot, pulse bool, theme, position string) State {
	clock := strings.TrimSpace(snap.ClockText)
	if clock == "" {
		clock = "00:00"
	}
	return State{
		ClockText: clock,
		Running:   snap.Running,
		Paused:    !snap.Running && snap.ElapsedMs > 0,
		Overtime:  snap.Overtime,
		Mode:      normalizeMode(snap.Mode),
		Progress:  clamp01(snap.Progress),
		Pulse:     pulse && snap.Overtime && snap.Running,
		Theme:     normalizeTheme(theme),
		Position:  normalizePosition(position),
	}
}

// Equal reports whether two rendered pill states are visually identical.
func (s State) Equal(other State) bool {
	return s.ClockText == other.ClockText &&
		s.Running == other.Running &&
		s.Paused == other.Paused &&
		s.Overtime == other.Overtime &&
		s.Mode == other.Mode &&
		int(math.Round(clamp01(s.Progress)*100)) == int(math.Round(clamp01(other.Progress)*100)) &&
		s.Pulse == other.Pulse &&
		normalizeTheme(s.Theme) == normalizeTheme(other.Theme) &&
		normalizePosition(s.Position) == normalizePosition(other.Position)
}

// PillDimensions returns the fixed height and clock-length-adaptive width of the capsule.
func PillDimensions(clockText string) (width, height int) {
	height = 28
	n := len([]rune(strings.TrimSpace(clockText)))
	switch {
	case n <= 5:
		return 104, height
	case n == 6:
		return 118, height
	default:
		return 132, height
	}
}

// PillOrigin computes the top-left screen coordinates inside a monitor work area.
func PillOrigin(workX, workY, workW, pillW int, position string) (x, y int) {
	const (
		marginTop  = 8
		marginSide = 12
	)
	switch normalizePosition(position) {
	case PosTopLeft:
		x = workX + marginSide
	case PosTopRight:
		x = workX + workW - pillW - marginSide
	default:
		x = workX + (workW-pillW)/2
	}
	y = workY + marginTop
	return x, y
}

type driver interface {
	Show(State) error
	Update(State)
	Hide()
	Stop()
}

// Controller manages the lifecycle and coalesced updates of the native glass timer pill.
type Controller struct {
	mu        sync.Mutex
	drvMu     sync.Mutex
	drv       driver
	supported bool
	started   bool
	stopped   bool
	visible   bool
	enabled   bool
	theme     string
	position  string
	snap      model.TimerSnapshot
	pulse     bool
	hasLast   bool
	lastState State
}

// NewController constructs a Controller backed by the current platform's overlay driver.
func NewController() *Controller {
	return newControllerWithDriver(newPlatformDriver(), platformSupported)
}

func newControllerWithDriver(d driver, supported bool) *Controller {
	return &Controller{
		drv:       d,
		supported: supported,
		theme:     "dark",
		position:  PosTopCenter,
	}
}

// Supported reports whether this build/platform supports the click-through overlay pill.
func (c *Controller) Supported() bool {
	return c.supported
}

// Start marks the controller active and spawns/shows the overlay if already enabled.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.stopped || c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.syncLocked()
}

// SetEnabled toggles visibility of the overlay pill.
func (c *Controller) SetEnabled(enabled bool) {
	c.mu.Lock()
	c.enabled = enabled
	c.syncLocked()
}

// SetPosition updates the overlay anchor ("top_center", "top_left", "top_right").
func (c *Controller) SetPosition(pos string) {
	c.mu.Lock()
	c.position = normalizePosition(pos)
	c.syncLocked()
}

// SetTheme updates the glass palette ("dark" or "light").
func (c *Controller) SetTheme(theme string) {
	c.mu.Lock()
	c.theme = normalizeTheme(theme)
	c.syncLocked()
}

// Update pushes a timer snapshot to the overlay pill, deduplicating unchanged frames.
func (c *Controller) Update(snap model.TimerSnapshot, pulse bool) {
	c.mu.Lock()
	c.snap = snap
	c.pulse = pulse
	c.syncLocked()
}

// Stop tears down the overlay driver permanently.
func (c *Controller) Stop() {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	c.visible = false
	c.hasLast = false
	drv := c.drv
	c.mu.Unlock()

	if drv != nil {
		c.drvMu.Lock()
		drv.Stop()
		c.drvMu.Unlock()
	}
}

// syncLocked expects c.mu held and always releases c.mu before returning.
func (c *Controller) syncLocked() {
	if !c.started || c.stopped || c.drv == nil {
		c.mu.Unlock()
		return
	}
	if !c.enabled {
		wasVisible := c.visible
		c.visible = false
		c.hasLast = false
		drv := c.drv
		c.mu.Unlock()
		if wasVisible {
			c.drvMu.Lock()
			drv.Hide()
			c.drvMu.Unlock()
		}
		return
	}

	next := StateFromSnapshot(c.snap, c.pulse, c.theme, c.position)
	if c.visible && c.hasLast && next.Equal(c.lastState) {
		c.mu.Unlock()
		return
	}
	needShow := !c.visible
	c.visible = true
	c.hasLast = true
	c.lastState = next
	drv := c.drv
	c.mu.Unlock()

	c.drvMu.Lock()
	defer c.drvMu.Unlock()
	if needShow {
		if err := drv.Show(next); err != nil {
			c.mu.Lock()
			c.visible = false
			c.hasLast = false
			c.mu.Unlock()
		}
		return
	}
	drv.Update(next)
}
