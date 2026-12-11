package main

import (
	"errors"
	"image"
	"image/png"
	"log/slog"
	"os"

	"github.com/click-spirit/click-spirit/core"
	"github.com/click-spirit/click-spirit/core/record"
	"github.com/click-spirit/click-spirit/internal/engine"
)

// These helpers hold the parts of the C exports that do real work, so they
// can be tested without cgo. They live outside exports.go on purpose.

func ffiLog() *slog.Logger { return core.Logger("ffi") }

// factories builds each platform part. A nil factory means "not on this platform".
type factories struct {
	clicker func() (core.Clicker, error)
	hotkey  func(name string) (core.HotkeySource, error)
	input   func() (record.InputSource, error)
	overlay func() (core.ClickOverlay, error)
	picker  func() (core.ScreenPicker, error)
	bubble  func() (core.Bubble, error)
	video   func() (core.VideoRecorder, error)
}

// buildEngine wires the engine. Optional parts that fail are logged with the
// reason instead of being dropped without a word.
func buildEngine(f factories) *engine.Engine {
	log := ffiLog()
	var c core.Clicker
	var err error
	if f.clicker != nil {
		c, err = f.clicker()
	} else {
		err = errors.New("no clicker for this platform")
	}
	if err != nil {
		log.Warn("clicking is not available", "err", err)
	} else {
		log.Info("clicker ready")
	}
	e := engine.New(c, err)
	if f.hotkey != nil {
		e.SetHotkeyFactory(f.hotkey)
	}
	if f.input != nil {
		e.SetInputFactory(f.input)
	}
	if c == nil {
		return e
	}
	optional(log, "click overlay", f.overlay, e.SetOverlay)
	optional(log, "screen picker", f.picker, e.SetPicker)
	optional(log, "bubble", f.bubble, e.SetBubble)
	optional(log, "video recorder", f.video, e.SetVideoRecorder)
	return e
}

func optional[T any](log *slog.Logger, what string, make func() (T, error), set func(T)) {
	if make == nil {
		log.Debug("feature not built for this platform", "feature", what)
		return
	}
	v, err := make()
	if err != nil {
		log.Info("feature not available", "feature", what, "err", err)
		return
	}
	set(v)
	log.Debug("feature ready", "feature", what)
}

// errText turns an error into the string the C caller gets ("" = ok) and logs it.
func errText(op string, err error) string {
	if err == nil {
		ffiLog().Debug("call ok", "op", op)
		return ""
	}
	ffiLog().Warn("call failed", "op", op, "err", err)
	return err.Error()
}

// writePNG saves img to path.
func writePNG(path string, img image.Image) error {
	if path == "" {
		return errors.New("empty path")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	if closeErr != nil {
		return closeErr
	}
	ffiLog().Debug("screenshot saved", "path", path, "w", img.Bounds().Dx(), "h", img.Bounds().Dy())
	return nil
}
