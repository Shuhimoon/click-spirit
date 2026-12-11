package core

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"log/slog"
	"strings"
	"testing"
)

// stripes is a 20×20 pattern with uneven bands, so it only matches itself.
func stripes(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			v := uint8(40)
			if (x*7/n+y*3/n)%2 == 0 {
				v = 220
			}
			if x > n*3/4 && y < n/3 {
				v = 120
			}
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return img
}

func nearest(src *image.RGBA, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, src.At((x*sw+sw/2)/w, (y*sh+sh/2)/h))
		}
	}
	return out
}

func TestRunnerImageClickFindsResizedButton(t *testing.T) {
	templ := stripes(20)
	screen := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for i := 0; i < len(screen.Pix); i += 4 {
		v := uint8(90 + (i/4)%7*3)
		screen.Pix[i], screen.Pix[i+1], screen.Pix[i+2], screen.Pix[i+3] = v, v, v, 255
	}
	big := nearest(templ, 25, 25)
	for y := 0; y < 25; y++ {
		for x := 0; x < 25; x++ {
			screen.SetRGBA(30+x, 20+y, big.RGBAAt(x, y))
		}
	}

	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer SetLogger(nil)

	rec := &recorder{}
	runner := &Runner{Clicker: rec, Sleep: rec.sleep, Capturer: stillCap{img: screen}}
	if err := runner.Run(context.Background(), imageScript(pngBase64(t, templ), OnNotFoundStop, 0, 0)); err != nil {
		t.Fatalf("resized button not found: %v", err)
	}
	got := rec.snapshot()
	// 25×25 copy at (30, 20): its center is (42, 32).
	if len(got) == 0 || got[0] != "move 42 32" {
		t.Fatalf("%v", got)
	}
	if !strings.Contains(buf.String(), "component=core/imagematch") || !strings.Contains(buf.String(), "scale=1.25") {
		t.Fatalf("imagematch logs did not follow SetLogger:\n%s", buf.String())
	}
}
