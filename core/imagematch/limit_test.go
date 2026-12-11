package imagematch

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
)

func encodeGray(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodePNGRefusesHugeImages(t *testing.T) {
	_, err := DecodePNG(encodeGray(t, 7000, 7000))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestDecodePNGKeepsNormalImages(t *testing.T) {
	img, err := DecodePNG(encodeGray(t, 1920, 1080))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("bounds %v", b)
	}
}

func TestMatchPNGReportsHugeScreen(t *testing.T) {
	h := MatchPNG(encodeGray(t, 7000, 7000), encodeGray(t, 4, 4), 0.9)
	if h.Found || h.Error == "" {
		t.Fatalf("hit %+v, want an error", h)
	}
}
