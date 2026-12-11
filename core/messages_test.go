package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"
)

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func base() *Script {
	return &Script{Version: 1, Repeat: 1, StartDelaySec: StartDelay(0), Steps: []Step{{X: 1, Y: 1, Button: ButtonLeft}}}
}

// L9: every validation message is in Chinese and names the field (and the
// step, counted from 1 like the app shows it).
func TestValidateMessagesAreChineseAndNameTheField(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(s *Script)
		wants []string
	}{
		{"no steps", func(s *Script) { s.Steps = nil }, []string{"steps"}},
		{"repeat", func(s *Script) { s.Repeat = -1 }, []string{"repeat"}},
		{"default interval", func(s *Script) { s.DefaultIntervalMs = -1 }, []string{"default_interval_ms"}},
		{"loop interval", func(s *Script) { s.LoopIntervalMs = -1 }, []string{"loop_interval_ms"}},
		{"start delay ms", func(s *Script) { s.StartDelayMs = -1 }, []string{"start_delay_ms"}},
		{"start delay too long", func(s *Script) { s.StartDelaySec = StartDelay(4000) }, []string{"start_delay_s", "3600", "4000"}},
		{"start delay negative", func(s *Script) { s.StartDelaySec = StartDelay(-2) }, []string{"start_delay_s", "-2"}},
		{"hotkey", func(s *Script) { s.EmergencyHotkey = "Ctrl+Nope" }, []string{"emergency_hotkey"}},
		{"version", func(s *Script) { s.Version = 9 }, []string{"version", "9"}},
		{"xy", func(s *Script) { s.Steps[0].X = -1 }, []string{"第 1 步", "x"}},
		{"interval", func(s *Script) { s.Steps[0].IntervalMs = -1 }, []string{"第 1 步", "interval_ms"}},
		{"hold", func(s *Script) { s.Steps[0].HoldMs = -1 }, []string{"第 1 步", "hold_ms"}},
		{"hold long", func(s *Script) { s.Steps[0].HoldMs = MaxHoldMs + 1 }, []string{"第 1 步", "hold_ms", "60000"}},
		{"step repeat", func(s *Script) { s.Steps[0].Repeat = -1 }, []string{"第 1 步", "repeat"}},
		{"button", func(s *Script) { s.Steps[0].Button = "side" }, []string{"第 1 步", "button", "side"}},
		{"clicks", func(s *Script) { s.Steps[0].Clicks = 5 }, []string{"第 1 步", "clicks"}},
		{"circle", func(s *Script) { s.Steps[0].Target = &Target{Kind: "circle", R: -1} }, []string{"第 1 步", "r"}},
		{"image", func(s *Script) { s.Steps[0].Target = &Target{Kind: "image"} }, []string{"第 1 步", "template"}},
		{"threshold", func(s *Script) { s.Steps[0].Target = &Target{Kind: "image", Template: "a.png", Threshold: 2} }, []string{"第 1 步", "threshold"}},
		{"not found", func(s *Script) { s.Steps[0].Target = &Target{Kind: "image", Template: "a.png", OnNotFound: "cry"} }, []string{"第 1 步", "on_not_found"}},
		{"timeout", func(s *Script) { s.Steps[0].Target = &Target{Kind: "image", Template: "a.png", TimeoutMs: -1} }, []string{"第 1 步", "timeout_ms"}},
		{"region", func(s *Script) {
			s.Steps[0].Target = &Target{Kind: "image", Template: "a.png", Region: &Region{X: -1}}
		}, []string{"第 1 步", "region"}},
		{"kind", func(s *Script) { s.Steps[0].Target = &Target{Kind: "star"} }, []string{"第 1 步", "kind", "star"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			c.edit(s)
			err := s.Validate()
			if err == nil {
				t.Fatal("want error")
			}
			msg := err.Error()
			if !hasHan(msg) {
				t.Errorf("message is not in Chinese: %q", msg)
			}
			for _, w := range c.wants {
				if !strings.Contains(msg, w) {
					t.Errorf("message %q does not mention %q", msg, w)
				}
			}
		})
	}
}

func TestVersionZeroAndOneAreAccepted(t *testing.T) {
	for _, v := range []int{0, 1} {
		s := base()
		s.Version = v
		if err := s.Validate(); err != nil {
			t.Fatalf("version %d: %v", v, err)
		}
	}
}

// L10: a misspelt field is caught instead of silently ignored.
func TestUnmarshalRejectsUnknownFields(t *testing.T) {
	for _, js := range []string{
		`{"version":1,"repeat":1,"typo_ms":5,"steps":[{"x":1,"y":1,"button":"left"}]}`,
		`{"version":1,"repeat":1,"steps":[{"x":1,"y":1,"button":"left","hold":50}]}`,
		`{"version":1,"repeat":1,"steps":[{"x":1,"y":1,"button":"left","target":{"kind":"image","template":"a.png","treshold":0.8}}]}`,
	} {
		_, err := Unmarshal([]byte(js))
		if err == nil {
			t.Fatalf("accepted %s", js)
		}
		if !hasHan(err.Error()) || !strings.Contains(err.Error(), "不認得的欄位") {
			t.Fatalf("message %q", err)
		}
	}
	_, err := Unmarshal([]byte(`{"version":1,"repeat":1,"steps":[{"x":1,"y":1,"button":"left","hold":50}]}`))
	if !strings.Contains(err.Error(), `"hold"`) {
		t.Fatalf("field not named: %v", err)
	}
}

func TestUnmarshalBadJSONIsExplainedInChinese(t *testing.T) {
	_, err := Unmarshal([]byte(`{"version":`))
	if err == nil || !hasHan(err.Error()) {
		t.Fatalf("got %v", err)
	}
}

func TestOutsideScreenMessageIsChinese(t *testing.T) {
	c := &sizedRecorder{w: 100, h: 80}
	r := &Runner{Clicker: c, Sleep: func(context.Context, time.Duration) error { return nil }}
	s := base()
	s.Steps[0].X = 500
	err := r.Run(context.Background(), s)
	if err == nil || !errors.Is(err, ErrOutsideScreen) || !hasHan(err.Error()) || !strings.Contains(err.Error(), "第 1 步") {
		t.Fatalf("got %v", err)
	}
}
