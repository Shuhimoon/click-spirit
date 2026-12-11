// Package mobile is the gomobile-bind API used by the Android app.
//
// Exported functions and interfaces use only gomobile-supported types
// (string, int, bool, error, and interfaces of those). A Kotlin
// GestureDispatcher performs the taps. MoveTo remembers the point and Click
// calls Tap.
package mobile

import (
	"errors"
	"log/slog"
	"sync"

	"github.com/click-spirit/click-spirit/core"
	"github.com/click-spirit/click-spirit/core/imagematch"
	"github.com/click-spirit/click-spirit/internal/engine"
)

// GestureDispatcher is implemented on Android by the accessibility service.
// Tap performs count gestures at (x, y). durationMs is how long each gesture is held.
// Return false when the gesture cannot be dispatched or was cancelled.
//
// Cancel ends the gesture Tap is performing now (Stop calls it so a long
// press lets go at once). ScreenWidth and ScreenHeight are the real screen
// size in the pixels Tap uses; 0 means not known, which skips the
// off-screen check.
type GestureDispatcher interface {
	Tap(x, y int, durationMs int, count int) bool
	Cancel()
	ScreenWidth() int
	ScreenHeight() int
}

// EventListener receives runner progress. step is -1 when the event is not a step.
// OnClick is called after every performed click with the clicked screen
// position, the zero-based step and repetition, and the step's repeat count.
// OnEvent also receives a "click" event for the same click.
type EventListener interface {
	OnEvent(kind string, loop int, step int, message string)
	OnClick(x, y, step, repetition, repeats int)
	// OnCountdown is called once per second during the start delay with the
	// seconds left (N..1). OnEvent also receives a "countdown" event.
	OnCountdown(remaining int)
}

// ClickOverlay draws the run-time click marker. On Android the accessibility
// service implements it with a TYPE_ACCESSIBILITY_OVERLAY window that does
// not take touches. label is e.g. "步驟 2 · 第 3/10 次".
//
// ShowCountdown draws the start-delay card ("3 秒後開始") in the screen
// centre; ShowCountdown(0) hides it. It is shown even with click marks off.
type ClickOverlay interface {
	ShowClick(x, y int, label string)
	ShowCountdown(seconds int)
}

var (
	mu       sync.Mutex
	disp     GestureDispatcher
	listener EventListener
	overlay  ClickOverlay
	showOff  bool
	counting bool
	clicker  *dispatcherClicker
	eng      *engine.Engine
)

// SetDispatcher installs the platform gesture sink. It may be called again
// to replace the sink while the process is alive.
func SetDispatcher(d GestureDispatcher) {
	mu.Lock()
	defer mu.Unlock()
	disp = d
	if clicker != nil {
		clicker.set(d)
	}
}

// SetListener installs the progress callback. A nil listener disables it.
func SetListener(l EventListener) {
	mu.Lock()
	listener = l
	mu.Unlock()
}

// SetOverlay installs the run-time click overlay. Nil removes it.
func SetOverlay(o ClickOverlay) {
	mu.Lock()
	overlay = o
	mu.Unlock()
}

// SetShowClicks turns the run-time click overlay on (the default) or off.
func SetShowClicks(on bool) {
	mu.Lock()
	showOff = !on
	mu.Unlock()
}

// ShowClicks reports whether the run-time click overlay is on.
func ShowClicks() bool {
	mu.Lock()
	defer mu.Unlock()
	return !showOff
}

// ValidateScript parses and validates script JSON.
func ValidateScript(jsonStr string) error {
	s, err := core.Unmarshal([]byte(jsonStr))
	if err != nil {
		return err
	}
	return s.Validate()
}

// SampleScript returns the built-in sample as JSON.
func SampleScript() string {
	b, err := core.NewSample().Marshal()
	if err != nil {
		return ""
	}
	return string(b)
}

// StartScript validates jsonStr and runs it. It returns an error if the
// dispatcher is missing or a script is already running.
func StartScript(jsonStr string) error {
	mu.Lock()
	e, err := ensureLocked()
	mu.Unlock()
	if err != nil {
		return err
	}
	return e.Start(jsonStr)
}

// EmergencyStop emits an emergency_stop event and ends the active script.
// Android has no global hotkey; the overlay button calls this.
func EmergencyStop() {
	mu.Lock()
	e, d := eng, disp
	mu.Unlock()
	if e != nil {
		e.EmergencyStop()
	}
	cancelGesture(d, "emergency stop")
}

// MatchImage searches screenPNG for templatePNG. Both arguments are PNG bytes
// supplied by Kotlin (the screen comes from MediaProjection). threshold <= 0
// uses 0.9. The result is JSON {"found","x","y","score","error"}. x and y are
// the center of the match when found.
func MatchImage(screenPNG, templatePNG []byte, threshold float64) string {
	return imagematch.MatchPNG(screenPNG, templatePNG, threshold).JSON()
}

// Stop ends the active script. A press in progress is let go at once.
func Stop() {
	mu.Lock()
	e, d := eng, disp
	mu.Unlock()
	if e != nil {
		e.Stop()
	}
	cancelGesture(d, "stop")
}

// cancelGesture runs after the runner is cancelled, so the runner never
// starts a new tap after the gesture it was in is cut short.
func cancelGesture(d GestureDispatcher, why string) {
	if d == nil {
		return
	}
	mobileLog().Info("cancelling gesture", "why", why)
	d.Cancel()
}

// IsRunning reports whether a script is running.
func IsRunning() bool {
	mu.Lock()
	e := eng
	mu.Unlock()
	if e == nil {
		return false
	}
	return e.Running()
}

// errNoDispatcher is returned by StartScript before the accessibility
// service has connected.
var errNoDispatcher = errors.New("請先在系統設定中啟用點擊精靈的無障礙服務")

func ensureLocked() (*engine.Engine, error) {
	if disp == nil {
		return nil, errNoDispatcher
	}
	if clicker == nil {
		clicker = &dispatcherClicker{}
	}
	clicker.set(disp)
	if eng == nil {
		eng = engine.New(clicker, nil)
		eng.SetHook(forwardEvent)
		eng.SetBubble(bubble)
		eng.SetCapturer(frameCapturer{})
	}
	return eng, nil
}

func forwardEvent(ev core.Event) {
	msg := engine.Message(ev)
	mu.Lock()
	l := listener
	var o ClickOverlay
	if ev.Kind == core.EventClick && !showOff {
		o = overlay
	}
	cdOverlay := overlay
	cd := -1
	switch {
	case ev.Kind == core.EventCountdown:
		cd = ev.Remaining
		counting = true
	case counting:
		cd = 0
		counting = false
	}
	mu.Unlock()
	if cdOverlay != nil && cd >= 0 {
		cdOverlay.ShowCountdown(cd)
	}
	if o != nil {
		o.ShowClick(ev.Step.X, ev.Step.Y, engine.ClickLabel(ev))
	}
	if l != nil {
		l.OnEvent(string(ev.Kind), ev.Loop, ev.StepIndex, msg)
		switch ev.Kind {
		case core.EventClick:
			l.OnClick(ev.Step.X, ev.Step.Y, ev.StepIndex, ev.Repetition, ev.Repeats)
		case core.EventCountdown:
			l.OnCountdown(ev.Remaining)
		}
	}
}

// dispatcherClicker adapts GestureDispatcher to core.Clicker.
// MoveTo only records the position. Click calls Tap. Mouse buttons are not
// represented by Android accessibility gestures.
type dispatcherClicker struct {
	mu   sync.Mutex
	d    GestureDispatcher
	x, y int
}

func (c *dispatcherClicker) set(d GestureDispatcher) {
	c.mu.Lock()
	c.d = d
	c.mu.Unlock()
}

func (c *dispatcherClicker) MoveTo(x, y int) error {
	c.mu.Lock()
	c.x, c.y = x, y
	c.mu.Unlock()
	return nil
}

func (c *dispatcherClicker) Click(b core.Button, count, holdMs int) error {
	if count <= 0 {
		count = 1
	}
	c.mu.Lock()
	d := c.d
	x, y := c.x, c.y
	c.mu.Unlock()
	if d == nil {
		return errNoDispatcher
	}
	mobileLog().Debug("tap", "x", x, "y", y, "hold_ms", holdMs, "count", count)
	if !d.Tap(x, y, holdMs, count) {
		mobileLog().Warn("gesture dispatch failed or was cancelled", "x", x, "y", y)
		return errors.New("gesture dispatch failed")
	}
	return nil
}

// ScreenSize asks the dispatcher for the real screen size. An error makes
// the runner skip the off-screen check.
func (c *dispatcherClicker) ScreenSize() (int, int, error) {
	c.mu.Lock()
	d := c.d
	c.mu.Unlock()
	if d == nil {
		return 0, 0, errNoDispatcher
	}
	w, h := d.ScreenWidth(), d.ScreenHeight()
	if w <= 0 || h <= 0 {
		mobileLog().Debug("screen size not known yet", "w", w, "h", h)
		return 0, 0, errors.New("screen size not known")
	}
	return w, h, nil
}

var _ core.ScreenSizer = (*dispatcherClicker)(nil)

func mobileLog() *slog.Logger { return core.Logger("mobile") }
