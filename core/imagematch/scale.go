package imagematch

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"math"
	"sync/atomic"
)

// DefaultScales are the template sizes tried when the template is not found
// at its saved size. They cover a screen captured at a different resolution
// or zoom: 0.67x to 1.5x. Scale 1 is always tried first.
var DefaultScales = []float64{1, 0.8, 1.25, 0.67, 1.5}

// minScaledSide is the smallest template side worth matching. Smaller
// templates match almost anything.
const minScaledSide = 4

var logBase atomic.Pointer[slog.Logger]

// SetLogger sends this package's logs to l. Nil goes back to slog.Default.
// core.SetLogger calls it, so apps only need that one call.
func SetLogger(l *slog.Logger) { logBase.Store(l) }

func logger() *slog.Logger {
	base := logBase.Load()
	if base == nil {
		base = slog.Default()
	}
	return base.With("component", "core/imagematch")
}

// ScaledResult is a placement of a resized template. W and H are the size of
// the template at Scale, so the center is X+W/2, Y+H/2.
type ScaledResult struct {
	Result
	Scale float64
	W, H  int
}

// FindBestScaled finds templ at its saved size first. When that scores below
// threshold, it also tries every other scale in scales (DefaultScales when
// nil) and returns the best-scoring one. A template with no contrast is an
// error at any scale. When no scale fits in the region, the scale-1 error is
// returned.
func FindBestScaled(screen, templ *Gray, region image.Rectangle, threshold float64, scales []float64) (ScaledResult, error) {
	return FindBestScaledContext(context.Background(), screen, templ, region, threshold, scales)
}

// FindBestScaledContext is FindBestScaled that stops with ctx.Err() as soon as
// ctx is cancelled.
func FindBestScaledContext(ctx context.Context, screen, templ *Gray, region image.Rectangle, threshold float64, scales []float64) (ScaledResult, error) {
	if threshold <= 0 {
		threshold = DefaultThreshold
	}
	if len(scales) == 0 {
		scales = DefaultScales
	}
	log := logger()
	var firstErr error
	best := ScaledResult{Result: Result{Score: -2}}
	try := func(s float64) error {
		t := templ
		if s != 1 {
			if templ == nil {
				return errors.New("模板圖片是空的")
			}
			w := int(math.Round(float64(templ.W) * s))
			h := int(math.Round(float64(templ.H) * s))
			if w < minScaledSide || h < minScaledSide {
				log.Debug("scale skipped: template too small", "scale", s, "w", w, "h", h)
				return nil
			}
			t = Resize(templ, w, h)
		}
		r, err := FindBestContext(ctx, screen, t, region)
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			log.Debug("search cancelled", "scale", s)
			return err
		}
		if err != nil {
			log.Debug("scale skipped", "scale", s, "err", err)
			if firstErr == nil {
				firstErr = err
			}
			if err.Error() == "template has no contrast" || err.Error() == "empty screen" || err.Error() == "empty template" {
				return err
			}
			return nil
		}
		log.Debug("scale tried", "scale", s, "w", t.W, "h", t.H, "score", r.Score, "x", r.X, "y", r.Y)
		if r.Score > best.Score {
			best = ScaledResult{Result: r, Scale: s, W: t.W, H: t.H}
		}
		return nil
	}

	if err := try(1); err != nil {
		return ScaledResult{}, err
	}
	if best.Scale == 1 && best.Score >= threshold {
		return best, nil
	}
	for _, s := range scales {
		if s == 1 || s <= 0 {
			continue
		}
		if err := try(s); err != nil {
			return ScaledResult{}, err
		}
	}
	if best.Score < -1 {
		if firstErr == nil {
			firstErr = ErrTemplateTooBig
		}
		return ScaledResult{}, firstErr
	}
	if best.Score >= threshold && best.Scale != 1 {
		log.Info("template found at another size", "scale", best.Scale, "score", best.Score, "x", best.X, "y", best.Y)
	} else if best.Score < threshold {
		log.Debug("template not found at any size", "best_scale", best.Scale, "best_score", best.Score)
	}
	return best, nil
}

// Resize returns g resampled to w×h with bilinear filtering. A non-positive
// size gives an empty image. The same size returns a copy.
func Resize(g *Gray, w, h int) *Gray {
	if g == nil || w <= 0 || h <= 0 || g.W <= 0 || g.H <= 0 {
		return &Gray{}
	}
	out := &Gray{W: w, H: h, Pix: make([]float32, w*h)}
	if w == g.W && h == g.H {
		copy(out.Pix, g.Pix)
		return out
	}
	sx := float64(g.W) / float64(w)
	sy := float64(g.H) / float64(h)
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*sy - 0.5
		y0, wy := splitCoord(fy, g.H)
		y1 := y0 + 1
		if y1 >= g.H {
			y1 = g.H - 1
		}
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*sx - 0.5
			x0, wx := splitCoord(fx, g.W)
			x1 := x0 + 1
			if x1 >= g.W {
				x1 = g.W - 1
			}
			a := float64(g.Pix[y0*g.W+x0])
			b := float64(g.Pix[y0*g.W+x1])
			c := float64(g.Pix[y1*g.W+x0])
			d := float64(g.Pix[y1*g.W+x1])
			top := a + (b-a)*wx
			bot := c + (d-c)*wx
			out.Pix[y*w+x] = float32(top + (bot-top)*wy)
		}
	}
	return out
}

// splitCoord clamps f to [0, n-1] and splits it into a whole pixel and a
// weight toward the next pixel.
func splitCoord(f float64, n int) (int, float64) {
	if f < 0 {
		f = 0
	}
	maxF := float64(n - 1)
	if f > maxF {
		f = maxF
	}
	i := int(f)
	return i, f - float64(i)
}
