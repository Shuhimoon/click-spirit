package imagematch

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"log/slog"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

// blob draws a smooth, non-symmetric pattern of size n×n. Smooth patterns
// survive resizing, like real button icons do.
func blob(n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx := float64(x) / float64(n)
			fy := float64(y) / float64(n)
			v := 128 + 70*math.Sin(fx*19.3)*math.Cos(fy*14.1) + 40*math.Sin(fx*fy*9) + 20*fx
			img.Set(x, y, color.RGBA{R: clamp8(int(v)), G: clamp8(int(v)), B: clamp8(int(v)), A: 255})
		}
	}
	return img
}

// scaleNearest resizes src to w×h by sampling pixel centers.
func scaleNearest(src *image.RGBA, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx := (x*sw + sw/2) / w
			sy := (y*sh + sh/2) / h
			out.Set(x, y, src.At(sx, sy))
		}
	}
	return out
}

func TestResizeKeepsSizeAndAverage(t *testing.T) {
	g := &Gray{W: 4, H: 2, Pix: []float32{10, 10, 30, 30, 10, 10, 30, 30}}
	half := Resize(g, 2, 1)
	if half.W != 2 || half.H != 1 || len(half.Pix) != 2 {
		t.Fatalf("size %dx%d len %d", half.W, half.H, len(half.Pix))
	}
	if math.Abs(float64(half.Pix[0])-10) > 0.5 || math.Abs(float64(half.Pix[1])-30) > 0.5 {
		t.Fatalf("pix %v", half.Pix)
	}
	same := Resize(g, 4, 2)
	for i := range g.Pix {
		if same.Pix[i] != g.Pix[i] {
			t.Fatalf("same size changed pixel %d: %v", i, same.Pix)
		}
	}
	if Resize(g, 0, 3).W != 0 {
		t.Fatal("zero width should give an empty image")
	}
}

func TestFindBestScaledFindsBiggerAndSmallerCopies(t *testing.T) {
	templ := blob(40)
	for _, tc := range []struct {
		name  string
		size  int
		scale float64
	}{
		{"bigger", 50, 1.25},
		{"smaller", 32, 0.8},
		{"much bigger", 60, 1.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(21, 22))
			screen := image.NewRGBA(image.Rect(0, 0, 200, 150))
			fillNoise(screen, rng)
			const px, py = 70, 40
			paste(screen, scaleNearest(templ, tc.size, tc.size), px, py)

			plain, err := FindBest(FromImage(screen), FromImage(templ), image.Rectangle{})
			if err != nil {
				t.Fatal(err)
			}
			if plain.Score >= 0.9 {
				t.Fatalf("test setup: scale 1 already matches (%f)", plain.Score)
			}

			got, err := FindBestScaled(FromImage(screen), FromImage(templ), image.Rectangle{}, 0.9, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Score < 0.9 {
				t.Fatalf("score %f at scale %v", got.Score, got.Scale)
			}
			if got.Scale != tc.scale {
				t.Fatalf("scale %v, want %v", got.Scale, tc.scale)
			}
			cx, cy := got.X+got.W/2, got.Y+got.H/2
			wantX, wantY := px+tc.size/2, py+tc.size/2
			if abs(cx-wantX) > 2 || abs(cy-wantY) > 2 {
				t.Fatalf("center %d,%d want about %d,%d", cx, cy, wantX, wantY)
			}
		})
	}
}

func TestFindBestScaledStopsAtScaleOne(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 24))
	screen := image.NewRGBA(image.Rect(0, 0, 120, 90))
	fillNoise(screen, rng)
	templ := blob(30)
	paste(screen, templ, 15, 20)
	got, err := FindBestScaled(FromImage(screen), FromImage(templ), image.Rectangle{}, 0.9, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Scale != 1 || got.X != 15 || got.Y != 20 || got.W != 30 || got.H != 30 {
		t.Fatalf("%+v", got)
	}
}

func TestFindBestScaledMissAndBadTemplate(t *testing.T) {
	rng := rand.New(rand.NewPCG(25, 26))
	screen := image.NewRGBA(image.Rect(0, 0, 120, 90))
	fillNoise(screen, rng)
	got, err := FindBestScaled(FromImage(screen), FromImage(blob(30)), image.Rectangle{}, 0.9, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Score >= 0.9 {
		t.Fatalf("noise matched: %+v", got)
	}
	flat := image.NewRGBA(image.Rect(0, 0, 10, 10))
	if _, err := FindBestScaled(FromImage(screen), FromImage(flat), image.Rectangle{}, 0.9, nil); err == nil {
		t.Fatal("flat template should fail")
	}
	// A template a bit bigger than the screen can still match once shrunk.
	small := image.NewRGBA(image.Rect(0, 0, 36, 36))
	fillNoise(small, rng)
	paste(small, scaleNearest(blob(40), 32, 32), 2, 2)
	got, err = FindBestScaled(FromImage(small), FromImage(blob(40)), image.Rectangle{}, 0.9, nil)
	if err != nil {
		t.Fatalf("shrunk template should fit: %v", err)
	}
	if got.Scale != 0.8 || got.Score < 0.9 {
		t.Fatalf("%+v", got)
	}
}

func TestMatchImagesReportsScale(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 28))
	screen := image.NewRGBA(image.Rect(0, 0, 200, 150))
	fillNoise(screen, rng)
	paste(screen, scaleNearest(blob(40), 50, 50), 70, 40)
	hit := MatchImages(screen, blob(40), 0.9)
	if !hit.Found || hit.Scale != 1.25 {
		t.Fatalf("%+v", hit)
	}
	if abs(hit.X-95) > 2 || abs(hit.Y-65) > 2 {
		t.Fatalf("center %d,%d", hit.X, hit.Y)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(hit.JSON()), &back); err != nil {
		t.Fatal(err)
	}
	if back["scale"] != 1.25 {
		t.Fatalf("json %s", hit.JSON())
	}
}

func TestScaledSearchLogs(t *testing.T) {
	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer SetLogger(nil)
	rng := rand.New(rand.NewPCG(29, 30))
	screen := image.NewRGBA(image.Rect(0, 0, 200, 150))
	fillNoise(screen, rng)
	paste(screen, scaleNearest(blob(40), 50, 50), 70, 40)
	if _, err := FindBestScaled(FromImage(screen), FromImage(blob(40)), image.Rectangle{}, 0.9, nil); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"component=core/imagematch", "level=DEBUG", "scale=1.25", "level=INFO"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log lacks %q:\n%s", want, out)
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
