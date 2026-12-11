package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- H1: a missing repeat must not mean "loop forever" ---

func TestUnmarshalMissingRepeatRunsOnce(t *testing.T) {
	s, err := Unmarshal([]byte(`{"version":1,"steps":[{"x":1,"y":2,"button":"left","clicks":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Repeat != 1 {
		t.Fatalf("missing repeat: got %d, want 1", s.Repeat)
	}
}

func TestUnmarshalExplicitZeroRepeatStaysInfinite(t *testing.T) {
	s, err := Unmarshal([]byte(`{"version":1,"repeat":0,"steps":[{"x":1,"y":2,"button":"left","clicks":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Repeat != 0 {
		t.Fatalf("explicit repeat 0: got %d, want 0", s.Repeat)
	}
}

// waitLog records every sleep and cancels the run after enough clicks.
type waitLog struct {
	mu     sync.Mutex
	sleeps []time.Duration
}

func (w *waitLog) sleep(ctx context.Context, d time.Duration) error {
	w.mu.Lock()
	w.sleeps = append(w.sleeps, d)
	w.mu.Unlock()
	return ctx.Err()
}

func TestInfiniteLoopNeverClicksWithoutAGap(t *testing.T) {
	rec := &recorder{}
	wl := &waitLog{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clicks := 0
	runner := &Runner{Clicker: rec, Sleep: wl.sleep, OnEvent: func(ev Event) {
		if ev.Kind == EventClick {
			clicks++
			if clicks >= 50 {
				cancel()
			}
		}
	}}
	script := &Script{Version: 1, Repeat: 0, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft, Clicks: 1}, {X: 2, Y: 2, Button: ButtonLeft, Clicks: 1}}}
	err := runner.Run(ctx, script)
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	wl.mu.Lock()
	defer wl.mu.Unlock()
	// Every click must be followed by a wait of at least MinInfiniteGapMs.
	if len(wl.sleeps) < clicks-1 {
		t.Fatalf("only %d waits for %d clicks", len(wl.sleeps), clicks)
	}
	for i, d := range wl.sleeps {
		if d < MinInfiniteGapMs*time.Millisecond {
			t.Fatalf("wait %d is %v, want >= %dms", i, d, MinInfiniteGapMs)
		}
	}
}

func TestFiniteScriptKeepsZeroInterval(t *testing.T) {
	rec := &recorder{}
	wl := &waitLog{}
	runner := &Runner{Clicker: rec, Sleep: wl.sleep}
	script := &Script{Version: 1, Repeat: 2, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft, Clicks: 1}}}
	if err := runner.Run(context.Background(), script); err != nil {
		t.Fatal(err)
	}
	if len(wl.sleeps) != 0 {
		t.Fatalf("finite script with 0 intervals slept %v", wl.sleeps)
	}
}

// --- H3: holds longer than Android allows are rejected ---

func TestValidateRejectsHoldOverMax(t *testing.T) {
	s := &Script{Version: 1, Repeat: 1, Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft, HoldMs: MaxHoldMs + 1}}}
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), "hold_ms") {
		t.Fatalf("err = %v, want a hold_ms error", err)
	}
	s.Steps[0].HoldMs = MaxHoldMs
	if err := s.Validate(); err != nil {
		t.Fatalf("hold of exactly MaxHoldMs: %v", err)
	}
}

// Validation errors name the field that is wrong.
func TestValidateErrorsNameTheField(t *testing.T) {
	step := []Step{{X: 1, Y: 1, Button: ButtonLeft}}
	cases := map[string]*Script{
		"repeat":              {Version: 1, Repeat: -1, Steps: step},
		"default_interval_ms": {Version: 1, DefaultIntervalMs: -1, Steps: step},
		"loop_interval_ms":    {Version: 1, LoopIntervalMs: -1, Steps: step},
		"start_delay_ms":      {Version: 1, StartDelayMs: -1, Steps: step},
		"start_delay_s":       {Version: 1, StartDelaySec: StartDelay(MaxStartDelaySec + 1), Steps: step},
		"interval_ms":         {Version: 1, Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft, IntervalMs: -1}}},
	}
	for field, s := range cases {
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("%s: err = %v", field, err)
		}
	}
}

// --- H2: a stop during a long hold releases at once ---

type pressRecorder struct {
	recorder
}

func (p *pressRecorder) Press(b Button, n int) error {
	p.add("press " + string(b))
	return nil
}

func (p *pressRecorder) Release(b Button, n int) error {
	p.add("release " + string(b))
	return nil
}

func TestStopDuringHoldReleasesAndStops(t *testing.T) {
	p := &pressRecorder{}
	var kinds []EventKind
	var mu sync.Mutex
	runner := &Runner{Clicker: p, OnEvent: func(ev Event) {
		mu.Lock()
		kinds = append(kinds, ev.Kind)
		mu.Unlock()
	}}
	script := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 5, Y: 5, Button: ButtonLeft, Clicks: 1, HoldMs: 60000}}}
	if err := runner.Start(context.Background(), script); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	runner.Stop()
	err := runner.Wait()
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("stop took %v during a hold", took)
	}
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	log := strings.Join(p.snapshot(), "|")
	if !strings.Contains(log, "press left|release left") {
		t.Fatalf("log = %s, want press then release", log)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, k := range kinds {
		if k == EventFinished || k == EventClick {
			t.Fatalf("events %v: a stopped hold must not report finished or click", kinds)
		}
	}
	if kinds[len(kinds)-1] != EventStopped {
		t.Fatalf("last event %v, want stopped", kinds[len(kinds)-1])
	}
}

func TestHoldWithPresserPressesEveryClick(t *testing.T) {
	p := &pressRecorder{}
	wl := &waitLog{}
	runner := &Runner{Clicker: p, Sleep: wl.sleep}
	script := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 5, Y: 5, Button: ButtonRight, Clicks: 2, HoldMs: 30}}}
	if err := runner.Run(context.Background(), script); err != nil {
		t.Fatal(err)
	}
	log := strings.Join(p.snapshot(), "|")
	want := "move 5 5|press right|release right|press right|release right"
	if log != want {
		t.Fatalf("log = %s\nwant  %s", log, want)
	}
}

// A clicker error caused by the stop itself is a stop, not a failure.
type stopFailClicker struct {
	recorder
	cancel context.CancelFunc
}

func (s *stopFailClicker) Click(b Button, count, holdMs int) error {
	s.cancel()
	return errors.New("gesture dispatch failed")
}

func TestClickErrorAfterStopCountsAsStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &stopFailClicker{cancel: cancel}
	var last EventKind
	runner := &Runner{Clicker: c, Sleep: func(context.Context, time.Duration) error { return nil },
		OnEvent: func(ev Event) { last = ev.Kind }}
	script := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 5, Y: 5, Button: ButtonLeft, Clicks: 1, HoldMs: 5000}}}
	err := runner.Run(ctx, script)
	if !errors.Is(err, ErrStopped) || last != EventStopped {
		t.Fatalf("err=%v last=%v, want stopped", err, last)
	}
}

// --- M5: points outside the screen stop the run instead of clicking a corner ---

type sizedRecorder struct {
	recorder
	w, h int
}

func (s *sizedRecorder) ScreenSize() (int, int, error) { return s.w, s.h, nil }

func TestPointOutsideScreenStopsWithError(t *testing.T) {
	c := &sizedRecorder{w: 100, h: 80}
	var errEv *Event
	runner := &Runner{Clicker: c, Sleep: func(context.Context, time.Duration) error { return nil },
		OnEvent: func(ev Event) {
			if ev.Kind == EventError {
				e := ev
				errEv = &e
			}
		}}
	script := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 10, Y: 10, Button: ButtonLeft}, {X: 100, Y: 10, Button: ButtonLeft}}}
	err := runner.Run(context.Background(), script)
	if !errors.Is(err, ErrOutsideScreen) {
		t.Fatalf("err = %v, want ErrOutsideScreen", err)
	}
	if !strings.Contains(err.Error(), "100,10") || !strings.Contains(err.Error(), "100x80") {
		t.Fatalf("err %q should name the point and the screen", err)
	}
	if errEv == nil || errEv.StepIndex != 1 {
		t.Fatalf("error event = %+v, want step 1", errEv)
	}
	log := strings.Join(c.snapshot(), "|")
	if strings.Count(log, "click") != 1 || strings.Contains(log, "move 100 10") {
		t.Fatalf("log = %s: only the first step may click", log)
	}
}

func TestScreenSizeErrorDoesNotBlockClicks(t *testing.T) {
	c := &sizedRecorder{w: 0, h: 0}
	runner := &Runner{Clicker: c, Sleep: func(context.Context, time.Duration) error { return nil }}
	script := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 5000, Y: 5000, Button: ButtonLeft}}}
	if err := runner.Run(context.Background(), script); err != nil {
		t.Fatalf("unknown screen size must not stop the run: %v", err)
	}
}

// --- M4: oversized template PNGs are refused before decoding ---

func TestHugeTemplateIsRefused(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 9000, 9000))); err != nil {
		t.Fatal(err)
	}
	s := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0), Steps: []Step{{
		X: 1, Y: 1, Button: ButtonLeft,
		Target: &Target{Kind: TargetImage, TemplateB64: base64.StdEncoding.EncodeToString(buf.Bytes())},
	}}}
	runner := &Runner{Clicker: &recorder{}, Capturer: stillCap{img: image.NewRGBA(image.Rect(0, 0, 10, 10))}, Sleep: func(context.Context, time.Duration) error { return nil }}
	err := runner.Run(context.Background(), s)
	if err == nil || !strings.Contains(err.Error(), "太大") {
		t.Fatalf("err = %v, want a too large error", err)
	}
}
