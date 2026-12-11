package core

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"
)

// slowCapturer takes a while, like an Android screenshot (about 0.35 s).
type slowCapturer struct {
	img   image.Image
	delay time.Duration
}

func (s slowCapturer) Capture() (image.Image, error) {
	time.Sleep(s.delay)
	return s.img, nil
}

// A stop that arrives while the screen is being captured or searched must not
// be followed by a click.
func TestStopDuringImageSearchDoesNotClick(t *testing.T) {
	screen, templ := scene(t)
	rec := &recorder{}
	var kinds []EventKind
	r := &Runner{
		Clicker:  rec,
		Sleep:    rec.sleep,
		Capturer: slowCapturer{img: screen, delay: 200 * time.Millisecond},
		OnEvent:  func(ev Event) { kinds = append(kinds, ev.Kind) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	err := r.Run(ctx, imageScript(pngBase64(t, templ), OnNotFoundStop, 0, 0))
	if got := rec.snapshot(); len(got) != 0 {
		t.Fatalf("clicked after stop: %v", got)
	}
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	if kinds[len(kinds)-1] != EventStopped {
		t.Fatalf("last event %v, want stopped (%v)", kinds[len(kinds)-1], kinds)
	}
}

// cancelOnClick stops the run from inside the last click, like a user
// pressing stop at that moment.
type cancelOnClick struct {
	recorder
	cancel context.CancelFunc
}

func (c *cancelOnClick) Click(b Button, count, holdMs int) error {
	err := c.recorder.Click(b, count, holdMs)
	c.cancel()
	return err
}

func TestStopDuringLastStepReportsStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &cancelOnClick{cancel: cancel}
	var kinds []EventKind
	r := &Runner{Clicker: c, Sleep: c.sleep, OnEvent: func(ev Event) { kinds = append(kinds, ev.Kind) }}
	s := &Script{StartDelaySec: StartDelay(0), Version: 1, Repeat: 1,
		Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft, Clicks: 1}}}
	err := r.Run(ctx, s)
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	for _, k := range kinds {
		if k == EventFinished {
			t.Fatalf("stopped run reported finished: %v", kinds)
		}
	}
}
