package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sample -o does not overwrite a file unless -f is given.
func TestSampleKeepsExistingFile(t *testing.T) {
	path := writeFile(t, "keep.json", "my own script")
	code, _, e := capture(t, func() int { return run([]string{"clicker", "sample", "-o", path}) })
	if code != 1 || !strings.Contains(e, "已存在") {
		t.Fatalf("exit %d stderr %q", code, e)
	}
	if b, _ := os.ReadFile(path); string(b) != "my own script" {
		t.Fatalf("file changed: %q", b)
	}
	if code, _, e := capture(t, func() int { return run([]string{"clicker", "sample", "-f", "-o", path}) }); code != 0 {
		t.Fatalf("-f exit %d: %s", code, e)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "steps") {
		t.Fatalf("-f did not write the sample: %q", b)
	}
}

// validate opens image templates too.
func TestValidateOpensTemplates(t *testing.T) {
	path := writeFile(t, "img.json", `{"version":1,"repeat":1,"steps":[{"x":0,"y":0,"button":"left",
	"target":{"kind":"image","template":"missing.png","on_not_found":"stop"}}]}`)
	code, out, e := capture(t, func() int { return run([]string{"clicker", "validate", path}) })
	if code != 1 || strings.Contains(out, "ok") || !strings.Contains(e, "找不到") || !strings.Contains(e, "第 1 步") {
		t.Fatalf("exit %d out %q stderr %q", code, out, e)
	}
}

// -dry-run with a known screen size reports a point off the screen.
func TestDryRunChecksScreenSize(t *testing.T) {
	path := writeFile(t, "far.json", `{"version":1,"repeat":1,"start_delay_s":0,"steps":[{"x":500,"y":20,"button":"left"}]}`)
	code, out, e := capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", "-screen", "320x240", path}) })
	if code != 1 || !strings.Contains(e, "螢幕") || strings.Contains(out, "完成") {
		t.Fatalf("exit %d out %q stderr %q", code, out, e)
	}
	code, _, e = capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", "-screen", "big", path}) })
	if code != 2 || !strings.Contains(e, "-screen") {
		t.Fatalf("bad -screen: exit %d stderr %q", code, e)
	}
}

// Without -v the command prints only its own Chinese messages, no log lines.
// With -vv the start line names the level once.
func TestQuietWithoutVerbose(t *testing.T) {
	bad := writeFile(t, "bad.json", `{"version":1,`)
	code, _, e := capture(t, func() int { return run([]string{"clicker", "validate", bad}) })
	if code != 1 || strings.Contains(e, "level=") {
		t.Fatalf("exit %d stderr %q", code, e)
	}
	_, _, e = capture(t, func() int { return run([]string{"clicker", "-vv", "validate", bad}) })
	for _, line := range strings.Split(e, "\n") {
		if strings.Contains(line, "cli start") && strings.Count(line, " level=") != 1 {
			t.Fatalf("cli start line has the level twice: %q", line)
		}
	}
}

// match reads JPEG files as well as PNG.
func TestMatchReadsJPEG(t *testing.T) {
	screen := image.NewRGBA(image.Rect(0, 0, 60, 40))
	templ := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			v := uint8((x*53 + y*29) % 256)
			templ.SetRGBA(x, y, color.RGBA{v, v, 255 - v, 255})
			screen.SetRGBA(20+x, 10+y, color.RGBA{v, v, 255 - v, 255})
		}
	}
	dir := t.TempDir()
	write := func(name string, img image.Image) string {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 98}); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tp, sp := write("t.jpg", templ), write("s.jpg", screen)
	code, out, e := capture(t, func() int { return run([]string{"clicker", "match", tp, sp}) })
	if code != 0 || !strings.Contains(out, `"found":true`) {
		t.Fatalf("exit %d out %q err %q", code, out, e)
	}
}
