package mobile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"sync"
)

// ScreenCapturer is implemented on Android by the accessibility service
// (AccessibilityService.takeScreenshot, Android 11 and later). Image steps
// use it to look at the screen.
//
// CaptureRGBA returns one frame: a 12-byte header of width, height and row
// stride in bytes (each a big-endian uint32), then stride*height bytes of
// RGBA pixels (Bitmap.Config.ARGB_8888 memory order). The pixels are in
// physical screen pixels, the same space dispatchGesture taps use.
type ScreenCapturer interface {
	CaptureRGBA() ([]byte, error)
}

// FrameHeaderSize is the size of the CaptureRGBA header.
const FrameHeaderSize = 12

// errNoCapturer is returned by image steps before the accessibility service
// has installed a capturer.
var errNoCapturer = errors.New("找圖需要截圖：請先啟用點擊精靈的無障礙服務（Android 11 以上）")

var (
	capMu  sync.Mutex
	capSrc ScreenCapturer

	// capLogOverride replaces slog.Default in tests.
	capLogOverride *slog.Logger
)

// capLog is the logger for screenshot capture. Debug lines are only written
// when the default logger's level allows them.
func capLog() *slog.Logger {
	l := capLogOverride
	if l == nil {
		l = slog.Default()
	}
	return l.With("component", "mobile/capture")
}

// SetCapturer installs the platform screenshot source. Nil removes it.
func SetCapturer(c ScreenCapturer) {
	capMu.Lock()
	capSrc = c
	capMu.Unlock()
	if c == nil {
		capLog().Info("screen capturer removed")
	} else {
		capLog().Info("screen capturer installed")
	}
}

// frameCapturer adapts ScreenCapturer to core.ScreenCapturer.
type frameCapturer struct{}

func (frameCapturer) Capture() (image.Image, error) {
	capMu.Lock()
	c := capSrc
	capMu.Unlock()
	log := capLog()
	if c == nil {
		log.Warn("capture requested before a capturer was installed")
		return nil, errNoCapturer
	}
	log.Debug("capture requested")
	raw, err := c.CaptureRGBA()
	if err != nil {
		log.Warn("capture failed", "err", err)
		return nil, err
	}
	img, err := decodeFrame(raw)
	if err != nil {
		log.Warn("capture frame rejected", "bytes", len(raw), "err", err)
		return nil, err
	}
	log.Debug("capture decoded", "width", img.Rect.Dx(), "height", img.Rect.Dy(), "bytes", len(raw))
	return img, nil
}

// decodeFrame turns a CaptureRGBA frame into an *image.RGBA.
func decodeFrame(raw []byte) (*image.RGBA, error) {
	if len(raw) < FrameHeaderSize {
		return nil, fmt.Errorf("截圖資料太短（%d 位元組）", len(raw))
	}
	w := int(binary.BigEndian.Uint32(raw[0:4]))
	h := int(binary.BigEndian.Uint32(raw[4:8]))
	stride := int(binary.BigEndian.Uint32(raw[8:12]))
	if w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 || stride < w*4 {
		return nil, fmt.Errorf("截圖大小不正確：%dx%d，每列 %d 位元組", w, h, stride)
	}
	pix := raw[FrameHeaderSize:]
	if len(pix) < stride*(h-1)+w*4 {
		return nil, fmt.Errorf("截圖資料不完整：需要 %d 位元組，只有 %d", stride*h, len(pix))
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+w*4], pix[y*stride:y*stride+w*4])
	}
	return img, nil
}
