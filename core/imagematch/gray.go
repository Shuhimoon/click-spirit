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
	_ "image/jpeg" // templates and screenshots may be JPEG
	_ "image/png"  // PNG decoder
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

// DecodePNG decodes a PNG or JPEG blob. The name is kept for older callers.
func DecodePNG(data []byte) (image.Image, error) {
	return DecodeImage(bytes.NewReader(data))
}

// MaxPixels is the largest PNG (width x height) DecodePNG accepts: a bit
// more than an 8K screen. A small file can declare a huge size; decoding it
// would exhaust memory and crash the app, so it is refused up front.
const MaxPixels = 36_000_000

// ErrTooLarge is returned for PNGs larger than MaxPixels.
var ErrTooLarge = errors.New("圖片太大")

// ErrNotImage is returned for data that is neither PNG nor JPEG.
var ErrNotImage = errors.New("不是 PNG 或 JPEG 圖片")

// DecodePNGFrom reads a PNG or JPEG from r. The name is kept for older callers.
func DecodePNGFrom(r io.Reader) (image.Image, error) {
	return DecodeImage(r)
}

// DecodeImage reads a PNG or JPEG from r after checking its declared size.
func DecodeImage(r io.Reader) (image.Image, error) {
	var head bytes.Buffer
	cfg, format, err := image.DecodeConfig(io.TeeReader(r, &head))
	if errors.Is(err, image.ErrFormat) {
		logger().Debug("image format not recognized")
		return nil, ErrNotImage
	}
	if err != nil {
		logger().Debug("image header unreadable", "err", err)
		return nil, fmt.Errorf("%w：%v", ErrNotImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		logger().Warn("image refused as too large", "w", cfg.Width, "h", cfg.Height)
		return nil, fmt.Errorf("%w：%dx%d（上限 %d 像素）", ErrTooLarge, cfg.Width, cfg.Height, MaxPixels)
	}
	img, _, err := image.Decode(io.MultiReader(&head, r))
	if err != nil {
		return nil, fmt.Errorf("%s 圖片壞掉了：%w", format, err)
	}
	logger().Debug("image decoded", "format", format, "w", cfg.Width, "h", cfg.Height)
	return img, nil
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
