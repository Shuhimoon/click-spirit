package mobile

import (
	"bytes"
	"errors"
	"image"
	"log/slog"
	"strings"
	"testing"
)

// captureLogs sends capture logs (debug level included) to a buffer for the
// rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	capLogOverride = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	t.Cleanup(func() {
		capLogOverride = nil
		SetCapturer(nil)
	})
	return &buf
}

func TestCaptureLogsInstallAndRemove(t *testing.T) {
	buf := captureLogs(t)
	SetCapturer(&fakeCapturer{})
	SetCapturer(nil)
	out := buf.String()
	for _, want := range []string{"screen capturer installed", "screen capturer removed", "component=mobile/capture", "level=INFO"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
}

func TestCaptureLogsSuccessAtDebug(t *testing.T) {
	buf := captureLogs(t)
	screen := image.NewRGBA(image.Rect(0, 0, 3, 2))
	SetCapturer(&fakeCapturer{frame: frameBytes(screen, 3*4)})
	if _, err := (frameCapturer{}).Capture(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"level=DEBUG msg=\"capture requested\"", "capture decoded", "width=3", "height=2"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
}

func TestCaptureLogsFailures(t *testing.T) {
	buf := captureLogs(t)

	if _, err := (frameCapturer{}).Capture(); !errors.Is(err, errNoCapturer) {
		t.Fatalf("err = %v, want errNoCapturer", err)
	}
	SetCapturer(&fakeCapturer{err: errors.New("boom")})
	if _, err := (frameCapturer{}).Capture(); err == nil {
		t.Fatal("want error")
	}
	SetCapturer(&fakeCapturer{frame: []byte{1, 2, 3}})
	if _, err := (frameCapturer{}).Capture(); err == nil {
		t.Fatal("want error for a short frame")
	}

	out := buf.String()
	for _, want := range []string{
		"capture requested before a capturer was installed",
		"msg=\"capture failed\"",
		"err=boom",
		"capture frame rejected",
		"bytes=3",
		"level=WARN",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q:\n%s", want, out)
		}
	}
}

func TestCaptureDebugHiddenAtInfo(t *testing.T) {
	var buf bytes.Buffer
	capLogOverride = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	t.Cleanup(func() {
		capLogOverride = nil
		SetCapturer(nil)
	})
	screen := image.NewRGBA(image.Rect(0, 0, 1, 1))
	SetCapturer(&fakeCapturer{frame: frameBytes(screen, 4)})
	if _, err := (frameCapturer{}).Capture(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "level=DEBUG") {
		t.Errorf("debug lines written at info level:\n%s", buf.String())
	}
}
