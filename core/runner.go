package core

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"
)

// ErrStopped is returned when a run is canceled with Stop or a parent context.
// The error also wraps the context error (context.Canceled or DeadlineExceeded).
var ErrStopped = errors.New("已停止")

// ErrAlreadyRunning is returned when Start or Run is called while a run is active.
var ErrAlreadyRunning = errors.New("已經有腳本在執行")

// EventKind identifies a runner progress event.
type EventKind string

const (
	EventStarted       EventKind = "started"
	EventStep          EventKind = "step"
	EventLoopDone      EventKind = "loopDone"
	EventFinished      EventKind = "finished"
	EventStopped       EventKind = "stopped"
	EventError         EventKind = "error"
	EventEmergencyStop EventKind = "emergency_stop"
	// EventClick is emitted after a click was actually performed. Step.X and
	// Step.Y hold the clicked screen position (the drawn point for circles,
	// the match center for images). It is not emitted for skipped image steps.
	EventClick EventKind = "click"
	// EventCountdown is emitted once per second before the first click while
	// the start delay counts down. Remaining is the seconds left (N..1).
	EventCountdown EventKind = "countdown"
	// EventExcluded is emitted instead of a click when the target lies inside
	// an excluded area (the floating bubble). Step.X and Step.Y hold the point.
	EventExcluded EventKind = "excluded"
)

// ErrNoCapturer is returned when an image step runs without a ScreenCapturer.
var ErrNoCapturer = errors.New("找圖需要截圖，但這個平台不能截圖（目前只有 Linux X11 與 Android 可以）")

// ErrImageNotFound is returned when an image step misses and the step is set
// to stop, or when a wait times out.
var ErrImageNotFound = errors.New("在畫面上找不到模板圖片")

// Event is one progress notification.
// StepIndex is -1 when the event is not tied to a step.
// Repetition is the zero-based index inside a step's repeat count.
type Event struct {
	Kind       EventKind
	Loop       int
	StepIndex  int
	Repetition int
	// Repeats is the step's effective repeat count (>= 1) for step and click
	// events, and 0 otherwise.
	Repeats int
	// Remaining is the countdown seconds left for countdown events.
	Remaining int
	Step      Step
	Err       error
}

// Clicker performs pointer actions.
type Clicker interface {
	MoveTo(x, y int) error
	Click(b Button, count int, holdMs int) error
}

// Presser is implemented by clickers that can press and release a button
// separately. The runner uses it for steps with a hold, so Stop and the
// emergency hotkey end a long press at once instead of after it. n is the
// 1-based click number inside the step (macOS uses it as the click count).
type Presser interface {
	Press(b Button, n int) error
	Release(b Button, n int) error
}

// ScreenSizer is implemented by clickers that know the size of the area
// they can click. A point at or beyond it stops the run with
// ErrOutsideScreen instead of being clamped into a screen corner.
// A size of 0 (or an error) means unknown and skips the check.
type ScreenSizer interface {
	ScreenSize() (w, h int, err error)
}

// ErrOutsideScreen is returned when a step's point is outside the screen.
var ErrOutsideScreen = errors.New("座標在螢幕外")

// CursorLocator is implemented by clickers that can read the pointer position.
type CursorLocator interface {
	CursorPos() (x, y int, err error)
}

type flight struct {
	clicker  Clicker
	capturer ScreenCapturer
	sleep    func(context.Context, time.Duration) error
	onEvent  func(Event)
	rand     func() float64
	now      func() time.Time
	exclude  func(x, y int) bool
}

type runState struct {
	done chan struct{}
	err  error
}

// Runner executes a script.
//
// Set Clicker, Sleep, and OnEvent before Start or Run. Sleep defaults to a
// context-aware timer. Per-step IntervalMs of 0 uses Script.DefaultIntervalMs.
// The delay is applied after each repetition of a step. LoopIntervalMs is
// applied between loops, not after the final loop. Script Repeat of 0 loops
// until Stop or cancel. Step Repeat of 0 or 1 runs that step once.
//
// Rand draws circle targets. Nil uses the global math/rand/v2 generator.
// Capturer is required for image targets. Now is the clock for image-wait
// timeouts. Nil uses time.Now. These fields are copied when a run begins.
type Runner struct {
	Clicker  Clicker
	Sleep    func(ctx context.Context, d time.Duration) error
	OnEvent  func(Event)
	Rand     func() float64
	Capturer ScreenCapturer
	Now      func() time.Time
	// Exclude, when set, is asked before every click; true skips the click
	// (EventExcluded) so scripts never press the floating bubble.
	Exclude func(x, y int) bool

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	state   *runState
}

// Run executes the script on the calling goroutine.
// A stop returns an error that wraps both ErrStopped and the context error.
func (r *Runner) Run(ctx context.Context, script *Script) error {
	cp, err := normalizeScript(script)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	f, err := r.begin(cancel)
	if err != nil {
		cancel()
		return err
	}
	err = r.loop(runCtx, cp, f)
	r.finish(nil, err)
	cancel()
	return err
}

// Start executes the script on a new goroutine.
// It returns ErrAlreadyRunning if a run is already active.
func (r *Runner) Start(ctx context.Context, script *Script) error {
	cp, err := normalizeScript(script)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	st := &runState{done: make(chan struct{})}
	f, err := r.begin(cancel)
	if err != nil {
		cancel()
		return err
	}
	r.mu.Lock()
	r.state = st
	r.mu.Unlock()

	go func() {
		runErr := r.loop(runCtx, cp, f)
		r.finish(st, runErr)
		cancel()
		close(st.done)
	}()
	return nil
}

// Stop cancels the active run. It is safe to call more than once.
func (r *Runner) Stop() {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Running reports whether a run is active.
func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Wait blocks until the run started by Start finishes and returns its error.
// It returns nil if Start has not been called.
func (r *Runner) Wait() error {
	r.mu.Lock()
	st := r.state
	r.mu.Unlock()
	if st == nil {
		return nil
	}
	<-st.done
	r.mu.Lock()
	err := st.err
	r.mu.Unlock()
	return err
}

func (r *Runner) begin(cancel context.CancelFunc) (flight, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return flight{}, ErrAlreadyRunning
	}
	if r.Clicker == nil {
		return flight{}, errors.New("沒有可以點擊的後端")
	}
	f := flight{
		clicker:  r.Clicker,
		capturer: r.Capturer,
		sleep:    r.Sleep,
		onEvent:  r.OnEvent,
		rand:     r.Rand,
		now:      r.Now,
		exclude:  r.Exclude,
	}
	if f.sleep == nil {
		f.sleep = defaultSleep
	}
	if f.rand == nil {
		f.rand = rand.Float64
	}
	if f.now == nil {
		f.now = time.Now
	}
	r.running = true
	r.cancel = cancel
	return f, nil
}

func (r *Runner) finish(st *runState, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if st != nil {
		st.err = err
	}
	r.running = false
	r.cancel = nil
}

func normalizeScript(script *Script) (*Script, error) {
	if script == nil {
		return nil, errors.New("腳本是空的")
	}
	if err := script.Validate(); err != nil {
		return nil, err
	}
	cp := *script
	cp.Steps = append([]Step(nil), script.Steps...)
	return &cp, nil
}

func (r *Runner) loop(ctx context.Context, s *Script, f flight) error {
	if f.capturer == nil {
		for i, st := range s.Steps {
			if st.target().KindOrPoint() == TargetImage {
				err := fmt.Errorf("第 %d 步：%w", i+1, ErrNoCapturer)
				runLog().Warn("image step without a screen capturer", "step", i)
				f.emit(Event{Kind: EventError, Loop: 0, StepIndex: i, Step: st, Err: err})
				return err
			}
		}
	}
	templates, err := prepareTemplates(s.Steps, s.BaseDir)
	if err != nil {
		runLog().Warn("image templates rejected", "err", err)
		f.emit(Event{Kind: EventError, Loop: 0, StepIndex: -1, Err: err})
		return err
	}
	runLog().Info("run started", "name", s.Name, "steps", len(s.Steps), "repeat", s.Repeat)
	f.emit(Event{Kind: EventStarted, Loop: 0, StepIndex: -1})
	// 延遲啟動: one countdown event and one 1 s sleep per second, through the
	// injectable Sleep, so Stop or the emergency hotkey cancels it with no
	// click performed.
	for left := s.EffectiveStartDelaySec(); left > 0; left-- {
		if err := ctx.Err(); err != nil {
			return f.halt(ctx, 0)
		}
		f.emit(Event{Kind: EventCountdown, Loop: 0, StepIndex: -1, Remaining: left})
		if err := f.sleep(ctx, time.Second); err != nil {
			return f.endWait(ctx, err, 0, -1, Step{})
		}
	}
	if err := f.wait(ctx, s.StartDelayMs); err != nil {
		return f.endWait(ctx, err, 0, -1, Step{})
	}
	for loop := 0; s.Repeat == 0 || loop < s.Repeat; loop++ {
		if err := ctx.Err(); err != nil {
			return f.halt(ctx, loop)
		}
		for i, step := range s.Steps {
			reps := step.EffectiveRepeat()
			for rep := 0; rep < reps; rep++ {
				if err := ctx.Err(); err != nil {
					return f.halt(ctx, loop)
				}
				x, y, skip, locErr := f.locate(ctx, step, templates[i])
				if locErr != nil {
					if isContextErr(locErr) {
						return f.endWait(ctx, locErr, loop, i, step)
					}
					wrapped := fmt.Errorf("第 %d 步：%w", i+1, locErr)
					runLog().Warn("step failed", "step", i, "err", locErr)
					f.emit(Event{Kind: EventError, Loop: loop, StepIndex: i, Repetition: rep, Step: step, Err: wrapped})
					return wrapped
				}
				// The search can take a while (an Android screenshot alone is
				// about 0.35 s). A stop that came in meanwhile wins over the
				// click that the search found.
				if err := ctx.Err(); err != nil {
					runLog().Info("stop arrived during target search; not clicking", "step", i)
					return f.halt(ctx, loop)
				}
				shown := step
				if !skip {
					shown.X, shown.Y = x, y
				}
				if !skip && f.exclude != nil && f.exclude(x, y) {
					skip = true
					f.emit(Event{Kind: EventExcluded, Loop: loop, StepIndex: i, Repetition: rep, Repeats: reps, Step: shown})
				}
				f.emit(Event{Kind: EventStep, Loop: loop, StepIndex: i, Repetition: rep, Repeats: reps, Step: shown})
				if !skip {
					if err := f.checkOnScreen(i, x, y); err != nil {
						f.emit(Event{Kind: EventError, Loop: loop, StepIndex: i, Repetition: rep, Step: shown, Err: err})
						return err
					}
					if err := f.clicker.MoveTo(x, y); err != nil {
						f.emit(Event{Kind: EventError, Loop: loop, StepIndex: i, Repetition: rep, Step: shown, Err: err})
						return err
					}
					if err := f.click(ctx, step); err != nil {
						if ctx.Err() != nil {
							runLog().Info("click ended by stop", "step", i, "err", err)
							return f.halt(ctx, loop)
						}
						runLog().Warn("click failed", "step", i, "x", x, "y", y, "err", err)
						f.emit(Event{Kind: EventError, Loop: loop, StepIndex: i, Repetition: rep, Step: shown, Err: err})
						return err
					}
					runLog().Debug("clicked", "loop", loop, "step", i, "rep", rep, "x", x, "y", y, "button", step.Button)
					f.emit(Event{Kind: EventClick, Loop: loop, StepIndex: i, Repetition: rep, Repeats: reps, Step: shown})
					if ctx.Err() != nil {
						runLog().Info("stop arrived during click", "step", i)
						return f.halt(ctx, loop)
					}
				}
				if err := f.wait(ctx, stepGap(s, step)); err != nil {
					return f.endWait(ctx, err, loop, i, step)
				}
			}
		}
		f.emit(Event{Kind: EventLoopDone, Loop: loop, StepIndex: -1})
		if s.Repeat == 0 || loop+1 < s.Repeat {
			if err := f.wait(ctx, s.LoopIntervalMs); err != nil {
				return f.endWait(ctx, err, loop, -1, Step{})
			}
		}
	}
	if ctx.Err() != nil {
		return f.halt(ctx, s.Repeat)
	}
	runLog().Info("run finished", "name", s.Name)
	f.emit(Event{Kind: EventFinished, Loop: 0, StepIndex: -1})
	return nil
}

// stepGap is the wait after one repetition of step. An endless script never
// waits less than MinInfiniteGapMs, so it cannot flood clicks.
func stepGap(s *Script, step Step) int {
	ms := step.EffectiveIntervalMs(s.DefaultIntervalMs)
	if s.Repeat == 0 && ms < MinInfiniteGapMs {
		return MinInfiniteGapMs
	}
	return ms
}

// checkOnScreen returns ErrOutsideScreen when the clicker knows its screen
// size and (x, y) is not inside it.
func (f flight) checkOnScreen(step, x, y int) error {
	sizer, ok := f.clicker.(ScreenSizer)
	if !ok {
		return nil
	}
	w, h, err := sizer.ScreenSize()
	if err != nil || w <= 0 || h <= 0 {
		runLog().Debug("screen size unknown; skipping bounds check", "err", err)
		return nil
	}
	if x >= w || y >= h {
		err := fmt.Errorf("第 %d 步：%w：%d,%d 不在螢幕 %dx%d 內", step+1, ErrOutsideScreen, x, y, w, h)
		runLog().Warn("point outside screen", "step", step, "x", x, "y", y, "w", w, "h", h)
		return err
	}
	return nil
}

// click performs one step's clicks. A hold on a Presser waits through the
// cancellable sleep and always releases the button, so a stop during a
// long press lets go at once.
func (f flight) click(ctx context.Context, step Step) error {
	p, ok := f.clicker.(Presser)
	if !ok || step.HoldMs <= 0 {
		return f.clicker.Click(step.Button, step.EffectiveClicks(), step.HoldMs)
	}
	for n := 1; n <= step.EffectiveClicks(); n++ {
		if err := p.Press(step.Button, n); err != nil {
			return err
		}
		waitErr := f.sleep(ctx, time.Duration(step.HoldMs)*time.Millisecond)
		if err := p.Release(step.Button, n); err != nil {
			return err
		}
		if waitErr != nil {
			runLog().Info("hold cut short", "button", step.Button, "hold_ms", step.HoldMs, "err", waitErr)
			return waitErr
		}
	}
	return nil
}

func isContextErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (f flight) emit(ev Event) {
	if f.onEvent != nil {
		f.onEvent(ev)
	}
}

func (f flight) wait(ctx context.Context, ms int) error {
	if ms <= 0 {
		return nil
	}
	return f.sleep(ctx, time.Duration(ms)*time.Millisecond)
}

func (f flight) endWait(ctx context.Context, err error, loop, index int, step Step) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return f.halt(ctx, loop)
	}
	runLog().Warn("wait failed", "loop", loop, "step", index, "err", err)
	f.emit(Event{Kind: EventError, Loop: loop, StepIndex: index, Step: step, Err: err})
	return err
}

func (f flight) halt(ctx context.Context, loop int) error {
	runLog().Info("run stopped", "loop", loop)
	f.emit(Event{Kind: EventStopped, Loop: loop, StepIndex: -1})
	return stopError(ctx)
}

func stopError(ctx context.Context) error {
	cause := context.Canceled
	if ctx != nil && ctx.Err() != nil {
		cause = ctx.Err()
	}
	return fmt.Errorf("%w: %w", ErrStopped, cause)
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
