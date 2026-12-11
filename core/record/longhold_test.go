package record

import (
	"testing"
	"time"

	"github.com/click-spirit/click-spirit/core"
)

// A press longer than Android allows must still make a script that runs.
func TestScriptFromClicksCapsLongHold(t *testing.T) {
	s, err := ScriptFromClicks([]TimedClick{
		{X: 1, Y: 2, Button: core.ButtonLeft, AtMs: 0, HoldMs: 90_000},
		{X: 3, Y: 4, Button: core.ButtonLeft, AtMs: 95_000, HoldMs: 10},
	}, "長按", nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if s.Steps[0].HoldMs != core.MaxHoldMs {
		t.Fatalf("hold %d want %d", s.Steps[0].HoldMs, core.MaxHoldMs)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("recorded script does not validate: %v", err)
	}
}

func TestToScriptCapsLongHold(t *testing.T) {
	t0 := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	ev := []Event{
		{Kind: KindDown, Button: core.ButtonLeft, X: 5, Y: 5, Time: t0},
		{Kind: KindUp, Button: core.ButtonLeft, X: 5, Y: 5, Time: t0.Add(2 * time.Minute)},
	}
	s, err := ToScript(ev, Options{Speed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if s.Steps[0].HoldMs != core.MaxHoldMs {
		t.Fatalf("hold %d want %d", s.Steps[0].HoldMs, core.MaxHoldMs)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("recorded script does not validate: %v", err)
	}
}
