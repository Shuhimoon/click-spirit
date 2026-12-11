// Package imagematch finds a grayscale template inside a screen image.
// Matching is zero-mean normalized cross-correlation (ZNCC). It tolerates a
// brightness and contrast shift. FindBestScaled also tries a few template
// sizes (0.67x to 1.5x) when the saved size is not found. Rotation is not
// handled.
package imagematch

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
)

// Gray is a row-major grayscale image. Pixels are 0..255.
type Gray struct {
	W, H int
	Pix  []float32
}

// FromImage converts img to grayscale with Rec. 601 weights.
// The result origin is the top-left of img.Bounds.
func FromImage(img image.Image) *Gray {
	if img == nil {
		return &Gray{}
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return &Gray{}
	}
	g := &Gray{W: w, H: h, Pix: make([]float32, w*h)}
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, gg, bb, _ := img.At(x, y).RGBA()
			g.Pix[i] = float32(luma8(r, gg, bb))
			i++
		}
	}
	return g
}

func luma8(r, g, b uint32) uint32 {
	// RGBA() is 16-bit. Shift to 8-bit, then apply Rec. 601.
	r8 := r >> 8
	g8 := g >> 8
	b8 := b >> 8
	return (19595*r8 + 38470*g8 + 7471*b8 + 32768) >> 16
}

// DecodePNG decodes a PNG blob.
func DecodePNG(data []byte) (image.Image, error) {
	return DecodePNGFrom(bytes.NewReader(data))
}

// MaxPixels is the largest PNG (width x height) DecodePNG accepts: a bit
// more than an 8K screen. A small file can declare a huge size; decoding it
// would exhaust memory and crash the app, so it is refused up front.
const MaxPixels = 36_000_000

// ErrTooLarge is returned for PNGs larger than MaxPixels.
var ErrTooLarge = errors.New("png too large")

// DecodePNGFrom reads a PNG from r after checking its declared size.
func DecodePNGFrom(r io.Reader) (image.Image, error) {
	var head bytes.Buffer
	cfg, err := png.DecodeConfig(io.TeeReader(r, &head))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, fmt.Errorf("%w: %dx%d (limit %d pixels)", ErrTooLarge, cfg.Width, cfg.Height, MaxPixels)
	}
	return png.Decode(io.MultiReader(&head, r))
}

func downsample(g *Gray) *Gray {
	w, h := g.W/2, g.H/2
	if w < 1 || h < 1 {
		return g
	}
	out := &Gray{W: w, H: h, Pix: make([]float32, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum float32
			var n float32
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					sum += g.Pix[(y*2+dy)*g.W+(x*2+dx)]
					n++
				}
			}
			out.Pix[y*w+x] = sum / n
		}
	}
	return out
}
