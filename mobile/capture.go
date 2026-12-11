package mobile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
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
)

// SetCapturer installs the platform screenshot source. Nil removes it.
func SetCapturer(c ScreenCapturer) {
	capMu.Lock()
	capSrc = c
	capMu.Unlock()
}

// frameCapturer adapts ScreenCapturer to core.ScreenCapturer.
type frameCapturer struct{}

func (frameCapturer) Capture() (image.Image, error) {
	capMu.Lock()
	c := capSrc
	capMu.Unlock()
	if c == nil {
		return nil, errNoCapturer
	}
	raw, err := c.CaptureRGBA()
	if err != nil {
		return nil, err
	}
	return decodeFrame(raw)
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
