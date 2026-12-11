package core

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func captureLogs(t *testing.T, level slog.Level) *lockedBuf {
	t.Helper()
	buf := &lockedBuf{}
	SetLogger(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { SetLogger(nil) })
	return buf
}

func TestRunnerLogsStartClickFinish(t *testing.T) {
	buf := captureLogs(t, slog.LevelDebug)
	runner := &Runner{Clicker: &recorder{}, Sleep: func(context.Context, time.Duration) error { return nil }}
	s := &Script{Name: "logme", Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 3, Y: 4, Button: ButtonLeft}}}
	if err := runner.Run(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`level=INFO msg="run started" component=core/runner name=logme`,
		`level=DEBUG msg=clicked component=core/runner loop=0 step=0 rep=0 x=3 y=4`,
		`level=INFO msg="run finished"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestRunnerDebugLinesHiddenAtInfo(t *testing.T) {
	buf := captureLogs(t, slog.LevelInfo)
	runner := &Runner{Clicker: &recorder{}, Sleep: func(context.Context, time.Duration) error { return nil }}
	s := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0), Steps: []Step{{X: 3, Y: 4, Button: ButtonLeft}}}
	if err := runner.Run(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "DEBUG") {
		t.Fatalf("debug line at info level:\n%s", buf.String())
	}
}

func TestRunnerLogsStopAndOutsideScreen(t *testing.T) {
	buf := captureLogs(t, slog.LevelDebug)
	c := &sizedRecorder{w: 10, h: 10}
	runner := &Runner{Clicker: c, Sleep: func(context.Context, time.Duration) error { return nil }}
	s := &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0), Steps: []Step{{X: 30, Y: 4, Button: ButtonLeft}}}
	_ = runner.Run(context.Background(), s)
	if !strings.Contains(buf.String(), `level=WARN msg="point outside screen"`) {
		t.Fatalf("no outside-screen warning:\n%s", buf.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = (&Runner{Clicker: &recorder{}}).Run(ctx, &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0),
		Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft}}})
	if !strings.Contains(buf.String(), `msg="run stopped"`) {
		t.Fatalf("no stop line:\n%s", buf.String())
	}
}

func TestUnmarshalLogsMissingRepeatAndBadJSON(t *testing.T) {
	buf := captureLogs(t, slog.LevelDebug)
	if _, err := Unmarshal([]byte(`{"version":1,"steps":[]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal([]byte(`{nope`)); err == nil {
		t.Fatal("bad json accepted")
	}
	out := buf.String()
	if !strings.Contains(out, `msg="script has no repeat; running it once"`) || !strings.Contains(out, `level=WARN msg="script json rejected"`) {
		t.Fatalf("logs:\n%s", out)
	}
}
