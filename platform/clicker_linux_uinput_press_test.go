//go:build linux

package platform

import (
	"os"
	"testing"
	"unsafe"

	"github.com/click-spirit/click-spirit/core"
)

// pipeClicker returns a uinput clicker that writes into a pipe instead of
// /dev/uinput, plus a function that drains what it wrote.
func pipeClicker(t *testing.T) (*uinputClicker, func() []inputEvent) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	u := &uinputClicker{fd: int(w.Fd()), width: 640, height: 480, x: 7, y: 9}
	size := int(unsafe.Sizeof(inputEvent{}))
	read := func() []inputEvent {
		w.Close()
		buf := make([]byte, 64*size)
		n, _ := r.Read(buf)
		var out []inputEvent
		for i := 0; i+size <= n; i += size {
			out = append(out, *(*inputEvent)(unsafe.Pointer(&buf[i])))
		}
		return out
	}
	return u, read
}

func TestUinputPressAndReleaseAreSeparateEvents(t *testing.T) {
	u, read := pipeClicker(t)
	if err := u.Press(core.ButtonLeft, 1); err != nil {
		t.Fatal(err)
	}
	if err := u.Release(core.ButtonLeft, 1); err != nil {
		t.Fatal(err)
	}
	var keys []int32
	for _, ev := range read() {
		if ev.Type == evKey {
			if ev.Code != btnLeft {
				t.Fatalf("code %#x want left", ev.Code)
			}
			keys = append(keys, ev.Value)
		}
	}
	if len(keys) != 2 || keys[0] != 1 || keys[1] != 0 {
		t.Fatalf("key values %v want [1 0]", keys)
	}
}

func TestUinputPressRejectsUnknownButton(t *testing.T) {
	u, _ := pipeClicker(t)
	if err := u.Press(core.Button("bogus"), 1); err == nil {
		t.Fatal("expected error")
	}
	if err := u.Release(core.Button("bogus"), 1); err == nil {
		t.Fatal("expected error")
	}
}

func TestUinputScreenSize(t *testing.T) {
	u, _ := pipeClicker(t)
	w, h, err := u.ScreenSize()
	if err != nil || w != 640 || h != 480 {
		t.Fatalf("%d %d %v", w, h, err)
	}
}

func TestUinputPressOnClosedDevice(t *testing.T) {
	u := &uinputClicker{fd: -1}
	if err := u.Press(core.ButtonLeft, 1); err == nil {
		t.Fatal("expected error on closed device")
	}
}
