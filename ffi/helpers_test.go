package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/click-spirit/click-spirit/core"
)

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *logBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func captureLogs(t *testing.T) *logBuf {
	t.Helper()
	b := &logBuf{}
	core.SetLogger(slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { core.SetLogger(nil) })
	return b
}

type nopClicker struct{}

func (nopClicker) MoveTo(int, int) error             { return nil }
func (nopClicker) Click(core.Button, int, int) error { return nil }

func TestErrTextLogsFailures(t *testing.T) {
	logs := captureLogs(t)
	if got := errText("start", nil); got != "" {
		t.Fatalf("nil error gave %q", got)
	}
	if got := errText("start", errors.New("boom")); got != "boom" {
		t.Fatalf("got %q", got)
	}
	out := logs.String()
	if !strings.Contains(out, "op=start") || !strings.Contains(out, "level=WARN") || !strings.Contains(out, "boom") {
		t.Fatalf("logs %q", out)
	}
	if !strings.Contains(out, "level=DEBUG") {
		t.Fatalf("success not logged at debug: %q", out)
	}
}

func TestBuildEngineLogsMissingFeatures(t *testing.T) {
	logs := captureLogs(t)
	e := buildEngine(factories{
		clicker: func() (core.Clicker, error) { return nopClicker{}, nil },
		overlay: func() (core.ClickOverlay, error) { return nil, errors.New("no overlay here") },
	})
	if e == nil {
		t.Fatal("nil engine")
	}
	out := logs.String()
	if !strings.Contains(out, "no overlay here") {
		t.Fatalf("missing overlay not logged: %q", out)
	}
}

func TestBuildEngineWithoutClicker(t *testing.T) {
	logs := captureLogs(t)
	e := buildEngine(factories{clicker: func() (core.Clicker, error) { return nil, errors.New("no display") }})
	if e == nil {
		t.Fatal("nil engine")
	}
	if err := e.Start(`{"version":1,"repeat":1,"start_delay_s":0,"steps":[{"x":1,"y":1,"button":"left"}]}`); err == nil {
		t.Fatal("start without a clicker should fail")
	}
	if !strings.Contains(logs.String(), "no display") {
		t.Fatalf("logs %q", logs.String())
	}
}

func TestWritePNG(t *testing.T) {
	captureLogs(t)
	p := filepath.Join(t.TempDir(), "shot.png")
	if err := writePNG(p, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 3 {
		t.Fatalf("%v %v", img, err)
	}
	if err := writePNG("", image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Fatal("empty path should fail")
	}
	if err := writePNG(filepath.Join(t.TempDir(), "no", "dir", "x.png"), image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Fatal("missing folder should fail")
	}
}
