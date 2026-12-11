package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A search region that lies completely outside the screen is a miss. It must
// never turn into a whole-screen search that clicks outside the region.
func TestRegionOutsideScreenIsAMiss(t *testing.T) {
	screen, templ := scene(t)
	for _, mode := range []string{OnNotFoundSkip, OnNotFoundStop} {
		rec := &recorder{}
		r := &Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: screen}}
		s := imageScript(pngBase64(t, templ), mode, 0, 0)
		s.Steps[0].Target.Region = &Region{X: 500, Y: 400, W: 20, H: 20}
		err := r.Run(context.Background(), s)
		if got := rec.snapshot(); len(got) != 0 {
			t.Fatalf("%s: clicked outside the region: %v", mode, got)
		}
		if mode == OnNotFoundStop && !errors.Is(err, ErrImageNotFound) {
			t.Fatalf("stop mode: err = %v, want ErrImageNotFound", err)
		}
		if mode == OnNotFoundSkip && err != nil {
			t.Fatalf("skip mode: err = %v", err)
		}
	}
}

// A stop during a slow search over a big screen returns quickly instead of
// waiting for the search to end.
func TestStopDuringLongSearchReturnsQuickly(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	screen := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	for i := range screen.Pix {
		screen.Pix[i] = uint8(rng.IntN(256))
	}
	templ := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for i := range templ.Pix {
		templ.Pix[i] = uint8(rng.IntN(256))
	}
	rec := &recorder{}
	r := &Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: screen}}
	s := imageScript(pngBase64(t, templ), OnNotFoundWait, 60000, 10)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(60 * time.Millisecond); cancel() }()
	start := time.Now()
	err := r.Run(ctx, s)
	if took := time.Since(start); took > 600*time.Millisecond {
		t.Fatalf("stop took %v", took)
	}
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	if got := rec.snapshot(); len(got) != 0 {
		t.Fatalf("clicked: %v", got)
	}
}

// A relative template path is read from the script's own folder, not from
// wherever the program was started.
func TestRelativeTemplateIsReadNextToTheScript(t *testing.T) {
	screen, templ := scene(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "button.png"), pngBytes(t, templ), 0o644); err != nil {
		t.Fatal(err)
	}
	body := `{"version":1,"repeat":1,"start_delay_s":0,"steps":[{"x":0,"y":0,"button":"left","clicks":1,"interval_ms":0,"hold_ms":0,
	"target":{"kind":"image","template":"button.png","threshold":0.9,"on_not_found":"stop"}}]}`
	path := filepath.Join(dir, "script.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckTemplates(); err != nil {
		t.Fatalf("CheckTemplates: %v", err)
	}
	rec := &recorder{}
	r := &Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: screen}}
	if err := r.Run(context.Background(), s); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := rec.snapshot(); len(got) == 0 || got[0] != "move 10 8" {
		t.Fatalf("clicks = %v, want the template center 10,8", got)
	}
}

// CheckTemplates opens every image template and explains, in Chinese and with
// the step number, what is wrong.
func TestCheckTemplatesExplainsEachProblem(t *testing.T) {
	dir := t.TempDir()
	notImage := filepath.Join(dir, "notes.png")
	if err := os.WriteFile(notImage, []byte("just text"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		t    Target
		want []string
	}{
		{"missing file", Target{Kind: TargetImage, Template: filepath.Join(dir, "nope.png")}, []string{"第 2 步", "找不到"}},
		{"bad base64", Target{Kind: TargetImage, TemplateB64: "@@@not base64@@@"}, []string{"第 2 步", "base64"}},
		{"not an image", Target{Kind: TargetImage, Template: notImage}, []string{"第 2 步", "PNG 或 JPEG"}},
	}
	for _, c := range cases {
		tg := c.t
		s := &Script{Version: 1, Repeat: 1, Steps: []Step{
			{X: 1, Y: 1, Button: ButtonLeft},
			{Button: ButtonLeft, Target: &tg},
		}}
		err := s.CheckTemplates()
		if err == nil {
			t.Fatalf("%s: no error", c.name)
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Fatalf("%s: %q does not mention %q", c.name, err, w)
			}
		}
	}
}

// "Wait until found" with no time limit used to give up at once.
func TestValidateWaitNeedsATimeout(t *testing.T) {
	s := imageScript("eA==", OnNotFoundWait, 0, 0)
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), "第 1 步") || !strings.Contains(err.Error(), "timeout_ms") {
		t.Fatalf("err = %v, want a step 1 timeout_ms message", err)
	}
	s.Steps[0].Target.TimeoutMs = 5000
	if err := s.Validate(); err != nil {
		t.Fatalf("with a timeout: %v", err)
	}
}

// With no screen capture, a script with an image step fails before its first
// click, with a Chinese message.
func TestNoCapturerFailsBeforeAnyClick(t *testing.T) {
	_, templ := scene(t)
	s := imageScript(pngBase64(t, templ), OnNotFoundStop, 0, 0)
	s.Steps = append([]Step{{X: 3, Y: 4, Button: ButtonLeft, Clicks: 1}}, s.Steps...)
	rec := &recorder{}
	r := &Runner{Clicker: rec, Sleep: rec.sleep}
	err := r.Run(context.Background(), s)
	if !errors.Is(err, ErrNoCapturer) {
		t.Fatalf("err = %v, want ErrNoCapturer", err)
	}
	if !strings.Contains(err.Error(), "截圖") || !strings.Contains(err.Error(), "第 2 步") {
		t.Fatalf("err = %q, want Chinese with the step number", err)
	}
	if got := rec.snapshot(); len(got) != 0 {
		t.Fatalf("clicked before failing: %v", got)
	}
}

// Run-time errors read in Chinese and count steps from 1, like the app.
func TestRunErrorsAreChineseAndCountFromOne(t *testing.T) {
	screen, templ := scene(t)
	blank := image.NewRGBA(screen.Bounds())
	big := image.NewRGBA(image.Rect(0, 0, 60, 60))
	cases := []struct {
		name   string
		screen image.Image
		templ  image.Image
		want   string
	}{
		{"not found", blank, templ, "找不到"},
		{"template too big", screen, big, "比搜尋範圍大"},
	}
	for _, c := range cases {
		rec := &recorder{}
		r := &Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: c.screen}}
		err := r.Run(context.Background(), imageScript(pngBase64(t, c.templ), OnNotFoundStop, 0, 0))
		if err == nil {
			t.Fatalf("%s: no error", c.name)
		}
		msg := err.Error()
		if !strings.Contains(msg, "第 1 步") || !strings.Contains(msg, c.want) {
			t.Fatalf("%s: %q, want 第 1 步 and %q", c.name, msg, c.want)
		}
		for _, english := range []string{"step 0", "template not found", "does not fit"} {
			if strings.Contains(msg, english) {
				t.Fatalf("%s: %q still has English %q", c.name, msg, english)
			}
		}
	}
	// A template file that cannot be opened.
	s := imageScript("", OnNotFoundStop, 0, 0)
	s.Steps[0].Target.Template = filepath.Join(t.TempDir(), "gone.png")
	err := (&Runner{Clicker: &recorder{}, Capturer: stillCap{img: screen}}).Run(context.Background(), s)
	if err == nil || !strings.Contains(err.Error(), "第 1 步") || !strings.Contains(err.Error(), "找不到模板檔") {
		t.Fatalf("missing file: %v", err)
	}
}

// A JPEG template works like a PNG one.
func TestJPEGTemplateMatches(t *testing.T) {
	screen := image.NewRGBA(image.Rect(0, 0, 80, 60))
	templ := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			v := uint8((x*37 + y*91) % 256)
			templ.SetRGBA(x, y, color.RGBA{v, 255 - v, v / 2, 255})
		}
	}
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			screen.Set(30+x, 20+y, templ.At(x, y))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, templ, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "t.jpg")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	s := imageScript("", OnNotFoundStop, 0, 0)
	s.Steps[0].Target.Template = path
	rec := &recorder{}
	if err := (&Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: screen}}).Run(context.Background(), s); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := rec.snapshot(); len(got) == 0 || got[0] != "move 40 30" {
		t.Fatalf("clicks = %v, want move 40 30", got)
	}
}

func TestUnmarshalAcceptsUTF8BOM(t *testing.T) {
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"version":1,"repeat":1,"steps":[{"x":1,"y":2,"button":"left"}]}`)...)
	s, err := Unmarshal(data)
	if err != nil {
		t.Fatalf("BOM rejected: %v", err)
	}
	if len(s.Steps) != 1 || s.Steps[0].Y != 2 {
		t.Fatalf("parsed %+v", s)
	}
}

func TestUnmarshalRejectsTrailingAndDuplicateKeys(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"trailing":       {`{"repeat":1,"steps":[]} {"x":1}`, "多出"},
		"duplicate":      {`{"repeat":1,"repeat":2,"steps":[]}`, "repeat"},
		"duplicate step": {`{"repeat":1,"steps":[{"x":1,"x":2,"button":"left"}]}`, "第 1 步"},
	}
	for name, c := range cases {
		_, err := Unmarshal([]byte(c.body))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: err = %v, want mention of %q", name, err, c.want)
		}
		if name != "trailing" && !strings.Contains(err.Error(), "重複") {
			t.Fatalf("%s: err = %v, want 重複", name, err)
		}
	}
}

func TestValidateCapsStartDelayMs(t *testing.T) {
	s := NewSample()
	s.StartDelayMs = MaxStartDelayMs + 1
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), "start_delay_ms") {
		t.Fatalf("err = %v, want start_delay_ms limit", err)
	}
	s.StartDelayMs = MaxStartDelayMs
	if err := s.Validate(); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
}

// Type errors name the step and the field and use plain Chinese type names.
func TestTypeErrorsArePlainChinese(t *testing.T) {
	cases := map[string]struct {
		body string
		want []string
	}{
		"step field": {`{"repeat":1,"steps":[{"x":1,"button":"left"},{"x":"far","button":"left"}]}`, []string{"第 2 步", "x", "數字"}},
		"top field":  {`{"repeat":1,"name":5,"steps":[]}`, []string{"name", "文字"}},
		"not object": {`[1,2]`, []string{"最外層", "物件"}},
		"steps type": {`{"repeat":1,"steps":{"x":1}}`, []string{"steps", "陣列"}},
	}
	for name, c := range cases {
		_, err := Unmarshal([]byte(c.body))
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Fatalf("%s: %q, want %q", name, err, w)
			}
		}
		for _, goName := range []string{"core.", "Go struct", "json:", "of type"} {
			if strings.Contains(err.Error(), goName) {
				t.Fatalf("%s: %q shows Go internals %q", name, err, goName)
			}
		}
		var typeErr *json.UnmarshalTypeError
		if name != "not object" && !errors.As(err, &typeErr) {
			t.Fatalf("%s: the json error is no longer wrapped: %v", name, err)
		}
	}
}
