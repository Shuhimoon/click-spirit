package engine

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/click-spirit/click-spirit/core"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func engineLogs(t *testing.T) *syncBuf {
	t.Helper()
	b := &syncBuf{}
	core.SetLogger(slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { core.SetLogger(nil) })
	return b
}

func TestEngineLogsRunAndStop(t *testing.T) {
	logs := engineLogs(t)
	e := New(&fakeClicker{}, nil)
	e.Sleep = instant
	s := core.NewSample()
	s.StartDelaySec = core.StartDelay(0)
	if err := e.Start(scriptJSON(t, s)); err != nil {
		t.Fatal(err)
	}
	if err := e.Wait(); err != nil {
		t.Fatal(err)
	}
	e.Stop()
	e.EmergencyStop()
	out := logs.String()
	for _, want := range []string{"component=engine", "run starting", "stop asked", "emergency stop"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in logs:\n%s", want, out)
		}
	}
}

func TestEngineLogsRefusedStart(t *testing.T) {
	logs := engineLogs(t)
	e := New(nil, errors.New("no display here"))
	if err := e.Start(`{"version":1,"repeat":1,"start_delay_s":0,"steps":[{"x":1,"y":1,"button":"left"}]}`); err == nil {
		t.Fatal("want error")
	}
	if err := e.Start(`not json`); err == nil {
		t.Fatal("want error")
	}
	out := logs.String()
	if !strings.Contains(out, "no display here") || !strings.Contains(out, "script refused") {
		t.Fatalf("logs:\n%s", out)
	}
}

func TestEngineLogsCursorAndRecordingProblems(t *testing.T) {
	logs := engineLogs(t)
	e := New(&fakeClicker{}, nil)
	if _, _, ok := e.CursorPos(); ok {
		t.Fatal("cursor should be unavailable")
	}
	if err := e.StartRecording(); err == nil {
		t.Fatal("recording without input source should fail")
	}
	if _, err := e.StopRecording(); err == nil {
		t.Fatal("stop without recording should fail")
	}
	out := logs.String()
	for _, want := range []string{"cursor position unavailable", "recording could not start", "no cursor"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in logs:\n%s", want, out)
		}
	}
}
