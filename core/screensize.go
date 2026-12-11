package core

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseScreenSize reads a screen size written as WxH (for example 1280x800).
// Both sides must be positive.
func ParseScreenSize(s string) (w, h int, err error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(strings.ToLower(s), "x")
	if len(parts) == 2 {
		w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
		h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
		if errW == nil && errH == nil && w > 0 && h > 0 {
			return w, h, nil
		}
	}
	Logger("core").Debug("screen size rejected", "value", s)
	return 0, 0, fmt.Errorf("螢幕大小要寫成 寬x高，例如 1280x800，而且都要大於 0；現在是 %q", s)
}
