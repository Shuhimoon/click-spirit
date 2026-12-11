package imagematch

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func smallImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 12, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 12; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 20), uint8(y * 25), 90, 255})
		}
	}
	return img
}

// Templates and screenshots may be JPEG as well as PNG.
func TestDecodeImageAcceptsPNGAndJPEG(t *testing.T) {
	var p, j bytes.Buffer
	if err := png.Encode(&p, smallImage()); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, smallImage(), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes()} {
		img, err := DecodeImage(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != 12 || b.Dy() != 9 {
			t.Fatalf("%s: size %v", name, b)
		}
	}
}

// Anything else gets a Chinese message that names the formats.
func TestDecodeImageRejectsOtherFormatsInChinese(t *testing.T) {
	_, err := DecodeImage(strings.NewReader("hello, not an image"))
	if err == nil || !strings.Contains(err.Error(), "PNG 或 JPEG") {
		t.Fatalf("err = %v, want a message naming PNG 或 JPEG", err)
	}
}

// The size check still runs before a JPEG is decoded.
func TestDecodeImageRefusesHugeJPEGHeader(t *testing.T) {
	var j bytes.Buffer
	if err := jpeg.Encode(&j, smallImage(), nil); err != nil {
		t.Fatal(err)
	}
	data := j.Bytes()
	// Patch the SOF0 frame header to claim 30000x30000.
	for i := 0; i+8 < len(data); i++ {
		if data[i] == 0xFF && data[i+1] == 0xC0 {
			data[i+5], data[i+6] = 0x75, 0x30
			data[i+7], data[i+8] = 0x75, 0x30
			break
		}
	}
	_, err := DecodeImage(bytes.NewReader(data))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
