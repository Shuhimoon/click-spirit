package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/click-spirit/click-spirit/core"
)

// capture runs fn with stdout and stderr sent to buffers.
func capture(t *testing.T, fn func() int) (code int, stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	os.Stdout, os.Stderr = wo, we
	outC, errC := make(chan string), make(chan string)
	go func() { b, _ := io.ReadAll(ro); outC <- string(b) }()
	go func() { b, _ := io.ReadAll(re); errC <- string(b) }()
	code = fn()
	wo.Close()
	we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	t.Cleanup(func() { core.SetLogger(nil) })
	return code, <-outC, <-errC
}

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUsageAndUnknownCommand(t *testing.T) {
	if code, _, _ := capture(t, func() int { return run([]string{"clicker"}) }); code != 2 {
		t.Fatalf("no args exit %d", code)
	}
	code, _, errOut := capture(t, func() int { return run([]string{"clicker", "nope"}) })
	if code != 2 || !strings.Contains(errOut, "nope") {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
	if code, _, _ := capture(t, func() int { return run([]string{"clicker", "help"}) }); code != 0 {
		t.Fatalf("help exit %d", code)
	}
}

func TestSampleValidateAndDryRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	if code, _, e := capture(t, func() int { return run([]string{"clicker", "sample", "-o", path}) }); code != 0 {
		t.Fatalf("sample exit %d: %s", code, e)
	}
	if code, out, _ := capture(t, func() int { return run([]string{"clicker", "validate", path}) }); code != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("validate exit %d out %q", code, out)
	}
	s, err := core.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.StartDelaySec = core.StartDelay(0)
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	code, out, e := capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", path}) })
	if code != 0 || !strings.Contains(out, "dry-run") || !strings.Contains(out, "完成") {
		t.Fatalf("run exit %d out %q err %q", code, out, e)
	}
}

func TestRunMissingRepeatClicksOnce(t *testing.T) {
	path := writeFile(t, "once.json", `{"version":1,"start_delay_s":0,"steps":[{"x":1,"y":2,"button":"left"}]}`)
	code, out, e := capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", path}) })
	if code != 0 {
		t.Fatalf("exit %d: %s", code, e)
	}
	if n := strings.Count(out, "click left"); n != 1 {
		t.Fatalf("%d clicks, want 1:\n%s", n, out)
	}
}

func TestValidateNamesTheBadField(t *testing.T) {
	path := writeFile(t, "bad.json", `{"version":1,"repeat":-1,"steps":[{"x":1,"y":2,"button":"left"}]}`)
	code, _, e := capture(t, func() int { return run([]string{"clicker", "validate", path}) })
	if code != 1 || !strings.Contains(e, "repeat") {
		t.Fatalf("exit %d stderr %q", code, e)
	}
	if code, _, _ := capture(t, func() int { return run([]string{"clicker", "validate"}) }); code != 2 {
		t.Fatalf("validate without file exit %d", code)
	}
	if code, _, _ := capture(t, func() int { return run([]string{"clicker", "validate", "/nonexistent.json"}) }); code != 1 {
		t.Fatalf("missing file exit %d", code)
	}
}

func TestMatchRefusesHugePNG(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 7000, 7000))); err != nil {
		t.Fatal(err)
	}
	huge := writeFile(t, "huge.png", buf.String())
	buf.Reset()
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	small := writeFile(t, "small.png", buf.String())
	code, _, e := capture(t, func() int { return run([]string{"clicker", "match", small, huge}) })
	if code != 1 || !strings.Contains(e, "too large") {
		t.Fatalf("exit %d stderr %q", code, e)
	}
	if code, _, _ := capture(t, func() int { return run([]string{"clicker", "match", small}) }); code != 2 {
		t.Fatalf("match with one file exit %d", code)
	}
}

func TestVerboseFlagTurnsOnLogs(t *testing.T) {
	path := writeFile(t, "once.json", `{"version":1,"start_delay_s":0,"repeat":1,"steps":[{"x":1,"y":2,"button":"left"}]}`)
	_, _, quiet := capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", path}) })
	if strings.Contains(quiet, "run started") {
		t.Fatalf("logs without -v: %q", quiet)
	}
	_, _, info := capture(t, func() int { return run([]string{"clicker", "-v", "run", "-dry-run", path}) })
	if !strings.Contains(info, "run started") || strings.Contains(info, "level=DEBUG") {
		t.Fatalf("-v stderr %q", info)
	}
	_, _, debug := capture(t, func() int { return run([]string{"clicker", "-vv", "run", "-dry-run", path}) })
	if !strings.Contains(debug, "level=DEBUG") {
		t.Fatalf("-vv stderr %q", debug)
	}
}

// L10: typos and unknown versions are reported, in Chinese.
func TestValidateCatchesTyposAndVersion(t *testing.T) {
	typo := writeFile(t, "typo.json", `{"version":1,"repeat":1,"typo_ms":5,"steps":[{"x":1,"y":1,"button":"left"}]}`)
	code, _, e := capture(t, func() int { return run([]string{"clicker", "validate", typo}) })
	if code != 1 || !strings.Contains(e, "typo_ms") || !strings.Contains(e, "不認得的欄位") {
		t.Fatalf("typo: exit %d stderr %q", code, e)
	}
	v9 := writeFile(t, "v9.json", `{"version":9,"repeat":1,"steps":[{"x":1,"y":1,"button":"left"}]}`)
	code, _, e = capture(t, func() int { return run([]string{"clicker", "validate", v9}) })
	if code != 1 || !strings.Contains(e, "version") || !strings.Contains(e, "9") {
		t.Fatalf("v9: exit %d stderr %q", code, e)
	}
}

// L11: the match threshold must be between 0 and 1.
func TestMatchThresholdRange(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	small := writeFile(t, "small.png", buf.String())
	for _, th := range []string{"2", "-1", "1.01"} {
		code, _, e := capture(t, func() int { return run([]string{"clicker", "match", "-threshold", th, small, small}) })
		if code != 2 || !strings.Contains(e, "threshold") || !strings.Contains(e, "0 到 1") {
			t.Fatalf("threshold %s: exit %d stderr %q", th, code, e)
		}
	}
	// An in-range threshold is not refused (a flat 4x4 image may still not match).
	if code, _, e := capture(t, func() int { return run([]string{"clicker", "match", "-threshold", "0.5", small, small}) }); code == 2 {
		t.Fatalf("threshold 0.5: exit %d stderr %q", code, e)
	}
}

// L14: the sample uses one start delay only.
func TestSampleHasOneStartDelay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	if code, _, e := capture(t, func() int { return run([]string{"clicker", "sample", "-o", path}) }); code != 0 {
		t.Fatalf("sample exit %d: %s", code, e)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "start_delay_ms") || !strings.Contains(string(b), `"start_delay_s": 3`) {
		t.Fatalf("sample:\n%s", b)
	}
}
