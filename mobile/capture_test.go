package mobile

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	"github.com/click-spirit/click-spirit/core"
)

// frameBytes encodes img like the Kotlin capturer: header then RGBA rows
// with stride bytes each (stride >= 4*width, padding filled with junk).
func frameBytes(img *image.RGBA, stride int) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, FrameHeaderSize+stride*h)
	binary.BigEndian.PutUint32(out[0:4], uint32(w))
	binary.BigEndian.PutUint32(out[4:8], uint32(h))
	binary.BigEndian.PutUint32(out[8:12], uint32(stride))
	for i := FrameHeaderSize; i < len(out); i++ {
		out[i] = 0xAB
	}
	for y := 0; y < h; y++ {
		copy(out[FrameHeaderSize+y*stride:], img.Pix[y*img.Stride:y*img.Stride+w*4])
	}
	return out
}

type fakeCapturer struct {
	mu    sync.Mutex
	frame []byte
	err   error
	calls int
}

func (f *fakeCapturer) CaptureRGBA() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.frame, f.err
}

func TestDecodeFrame(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	for _, stride := range []int{12, 16} {
		got, err := decodeFrame(frameBytes(img, stride))
		if err != nil {
			t.Fatalf("stride %d: %v", stride, err)
		}
		if got.Rect != img.Rect || string(got.Pix) != string(img.Pix) {
			t.Fatalf("stride %d: pixels differ\n%v\n%v", stride, got.Pix, img.Pix)
		}
	}
	bad := [][]byte{
		nil,
		make([]byte, FrameHeaderSize),            // 0x0
		frameBytes(img, 8),                       // stride < 4*w
		frameBytes(img, 12)[:FrameHeaderSize+20], // truncated
	}
	for i, raw := range bad {
		if _, err := decodeFrame(raw); err == nil {
			t.Fatalf("bad[%d]: expected error", i)
		}
	}
}

func TestImageStepUsesCapturer(t *testing.T) {
	reset(t)
	defer SetCapturer(nil)
	rng := rand.New(rand.NewPCG(5, 6))
	screen := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := 0; i < len(screen.Pix); i += 4 {
		v := uint8(rng.IntN(200))
		screen.Pix[i], screen.Pix[i+1], screen.Pix[i+2], screen.Pix[i+3] = v, v, v, 255
	}
	templ := plusImage(9)
	const px, py = 30, 20
	for y := 0; y < 9; y++ {
		for x := 0; x < 9; x++ {
			screen.SetRGBA(px+x, py+y, templ.RGBAAt(x, y))
		}
	}
	capt := &fakeCapturer{frame: frameBytes(screen, 64*4+8)}
	SetCapturer(capt)
	f := &fakeDisp{ok: true}
	SetDispatcher(f)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0),
		Version: 1,
		Repeat:  1,
		Steps: []core.Step{{
			Button: core.ButtonLeft,
			Target: &core.Target{
				Kind:        core.TargetImage,
				TemplateB64: base64.StdEncoding.EncodeToString(pngBytes(t, templ)),
				OnNotFound:  core.OnNotFoundStop,
			},
		}},
	})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	if err := currentEngine(t).Wait(); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.taps) != 1 || f.taps[0].x != px+4 || f.taps[0].y != py+4 {
		t.Fatalf("taps %+v", f.taps)
	}
	if capt.calls == 0 {
		t.Fatal("capturer not called")
	}
}

func TestImageStepWithoutCapturer(t *testing.T) {
	reset(t)
	SetCapturer(nil)
	SetDispatcher(&fakeDisp{ok: true})
	templ := plusImage(5)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0),
		Version: 1,
		Repeat:  1,
		Steps: []core.Step{{
			Button: core.ButtonLeft,
			Target: &core.Target{
				Kind:        core.TargetImage,
				TemplateB64: base64.StdEncoding.EncodeToString(pngBytes(t, templ)),
				OnNotFound:  core.OnNotFoundStop,
			},
		}},
	})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	err := currentEngine(t).Wait()
	if err == nil || !strings.Contains(err.Error(), "無障礙服務") {
		t.Fatalf("err = %v", err)
	}

	reset(t)
	SetCapturer(&fakeCapturer{err: errors.New("截圖需要 Android 11 以上")})
	defer SetCapturer(nil)
	SetDispatcher(&fakeDisp{ok: true})
	if err := StartScript(raw); err != nil {
		t.Fatal(err)
	}
	err = currentEngine(t).Wait()
	if err == nil || !strings.Contains(err.Error(), "Android 11") {
		t.Fatalf("err = %v", err)
	}
}

func TestStartWithoutDispatcherSaysEnableService(t *testing.T) {
	reset(t)
	raw := mustJSON(t, &core.Script{StartDelaySec: core.StartDelay(0),
		Version: 1, Repeat: 1,
		Steps: []core.Step{{X: 1, Y: 1, Button: core.ButtonLeft}},
	})
	err := StartScript(raw)
	if err == nil || !strings.Contains(err.Error(), "無障礙服務") {
		t.Fatalf("err = %v", err)
	}
}
