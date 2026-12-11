//go:build !windows && !linux && !(darwin && cgo)

package platform

import (
	"fmt"

	"github.com/click-spirit/click-spirit/core"
)

// New returns ErrUnsupported. Desktop clicking is implemented on Windows,
// on Linux (X11 or uinput), and on darwin with cgo. Android callers should
// use the mobile package.
func New() (core.Clicker, error) {
	return nil, fmt.Errorf("%w：桌面點擊只支援 Windows、macOS 和 Linux；Android 請用手機 App", ErrUnsupported)
}

// Name reports the platform backend.
func Name() string { return "unsupported" }

// AccessibilityTrusted is true when the OS does not gate clicking on it.
func AccessibilityTrusted() bool { return true }
