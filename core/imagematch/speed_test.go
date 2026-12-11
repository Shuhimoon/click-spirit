package imagematch

import (
	"context"
	"errors"
	"image"
	"math/rand/v2"
	"testing"
	"time"
)

// A template that is not on screen used to fall back to comparing every
// position at full resolution: 10 s for a 200 px template on 1280x800.
// The search must now do a small fraction of that work.
func TestMissDoesFarLessThanFullScan(t *testing.T) {
	rng := rand.New(rand.NewPCG(41, 42))
	screen := image.NewRGBA(image.Rect(0, 0, 400, 300))
	fillNoise(screen, rng)
	templ := blob(90) // not pasted
	sg, tg := FromImage(screen), FromImage(templ)
	full := int64(400-90+1) * int64(300-90+1) * int64(90*90)

	ResetWork()
	if _, err := FindBest(sg, tg, image.Rectangle{}); err != nil {
		t.Fatal(err)
	}
	if w := Work(); w*20 > full {
		t.Fatalf("one-size miss did %d pixel comparisons, more than 5%% of one full scan (%d)", w, full)
	}

	// Trying all five sizes may cost more, but still far less than one full
	// scan at the original size.
	ResetWork()
	if _, err := FindBestScaled(sg, tg, image.Rectangle{}, 0.9, nil); err != nil {
		t.Fatal(err)
	}
	if w := Work(); w*5 > full {
		t.Fatalf("all-size miss did %d pixel comparisons, more than 20%% of one full scan (%d)", w, full)
	}
}

// The pyramid must still find a large copy exactly, and a copy that sits next
// to a decoy that looks similar when shrunk.
func TestPyramidStillExactWithDecoy(t *testing.T) {
	rng := rand.New(rand.NewPCG(43, 44))
	screen := image.NewRGBA(image.Rect(0, 0, 400, 300))
	fillNoise(screen, rng)
	templ := blob(60)
	paste(screen, templ, 250, 170)
	decoy := cloneRGBA(templ)
	pasteNoisy(decoy, templ, 0, 0, rng, 60)
	paste(screen, decoy, 40, 30)
	best, err := FindBest(FromImage(screen), FromImage(templ), image.Rectangle{})
	if err != nil {
		t.Fatal(err)
	}
	if best.X != 250 || best.Y != 170 || best.Score < 0.99 {
		t.Fatalf("%+v", best)
	}
}

func TestSearchStopsWhenCancelled(t *testing.T) {
	rng := rand.New(rand.NewPCG(45, 46))
	screen := image.NewRGBA(image.Rect(0, 0, 600, 400))
	fillNoise(screen, rng)
	sg, tg := FromImage(screen), FromImage(blob(120))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	_, err := FindBestScaledContext(ctx, sg, tg, image.Rectangle{}, 0.9, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("cancelled search took %v", d)
	}
}
