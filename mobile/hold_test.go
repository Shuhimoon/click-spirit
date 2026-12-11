package mobile

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/click-spirit/click-spirit/core"
)

// Stopping during a long press must end the gesture right away, not after
// the press is over, and must not report the run as finished.
func TestStopDuringLongPressCancelsGesture(t *testing.T) {
	reset(t)
	f := &fakeDisp{ok: true, hold: true, release: make(chan struct{})}
	l := &fakeListener{}
	SetDispatcher(f)
	SetListener(l)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0), Version: 1, Repeat: 1,
		Steps: []core.Step{{X: 5, Y: 5, Button: core.ButtonLeft, HoldMs: 30000}}})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	Stop()
	done := make(chan error, 1)
	go func() { done <- currentEngine(t).Wait() }()
	select {
	case err := <-done:
		if !errors.Is(err, core.ErrStopped) {
			t.Fatalf("err = %v, want stopped", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run kept going for 2s after Stop during a 30s press")
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("stop took %v", took)
	}
	f.mu.Lock()
	cancels := f.cancels
	f.mu.Unlock()
	if cancels == 0 {
		t.Fatal("Stop did not cancel the gesture")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if strings.Contains(strings.Join(l.kinds, ","), "finished") {
		t.Fatalf("stopped run reported finished: %v", l.kinds)
	}
}

func TestEmergencyStopCancelsGesture(t *testing.T) {
	reset(t)
	f := &fakeDisp{ok: true, hold: true, release: make(chan struct{})}
	SetDispatcher(f)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0), Version: 1, Repeat: 1,
		Steps: []core.Step{{X: 5, Y: 5, Button: core.ButtonLeft, HoldMs: 30000}}})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	EmergencyStop()
	done := make(chan error, 1)
	go func() { done <- currentEngine(t).Wait() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("emergency stop did not end the press")
	}
}

func TestTapOutsideScreenIsRefused(t *testing.T) {
	reset(t)
	f := &fakeDisp{ok: true, w: 1080, h: 2400}
	SetDispatcher(f)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0), Version: 1, Repeat: 1,
		Steps: []core.Step{{X: 5000, Y: 10, Button: core.ButtonLeft}}})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	err := currentEngine(t).Wait()
	if !errors.Is(err, core.ErrOutsideScreen) {
		t.Fatalf("err = %v, want outside screen", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.taps) != 0 {
		t.Fatalf("tapped off screen: %v", f.taps)
	}
}

func TestUnknownScreenSizeStillTaps(t *testing.T) {
	reset(t)
	f := &fakeDisp{ok: true} // w, h = 0: size not known yet
	SetDispatcher(f)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0), Version: 1, Repeat: 1,
		Steps: []core.Step{{X: 50, Y: 60, Button: core.ButtonLeft}}})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	if err := currentEngine(t).Wait(); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.taps) != 1 {
		t.Fatalf("taps %v", f.taps)
	}
}

func TestDispatcherClickerScreenSize(t *testing.T) {
	c := &dispatcherClicker{}
	if _, _, err := c.ScreenSize(); err == nil {
		t.Fatal("expected error without a dispatcher")
	}
	c.set(&fakeDisp{w: 720, h: 1600})
	w, h, err := c.ScreenSize()
	if err != nil || w != 720 || h != 1600 {
		t.Fatalf("%d %d %v", w, h, err)
	}
	c.set(&fakeDisp{})
	if _, _, err := c.ScreenSize(); err == nil {
		t.Fatal("expected error for unknown size")
	}
}
