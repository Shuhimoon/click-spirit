package core

import (
	"strings"
	"testing"
)

func TestParseScreenSize(t *testing.T) {
	for in, want := range map[string][2]int{"1280x800": {1280, 800}, " 1920X1080 ": {1920, 1080}} {
		w, h, err := ParseScreenSize(in)
		if err != nil || w != want[0] || h != want[1] {
			t.Fatalf("%q = %d,%d,%v", in, w, h, err)
		}
	}
	for _, bad := range []string{"", "0x10", "10x-1", "big", "1x2x3"} {
		if _, _, err := ParseScreenSize(bad); err == nil || !strings.Contains(err.Error(), "寬x高") {
			t.Fatalf("%q: err = %v, want a 寬x高 message", bad, err)
		}
	}
}
