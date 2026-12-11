//go:build unix

package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A run stopped with Ctrl+C exits 130, like other command-line tools, so a
// calling script can tell it apart from a finished run.
func TestStoppedRunExits130(t *testing.T) {
	path := writeFile(t, "slow.json", `{"version":1,"repeat":1,"start_delay_s":5,"steps":[{"x":1,"y":2,"button":"left"}]}`)
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
	}()
	code, out, e := capture(t, func() int { return run([]string{"clicker", "run", "-dry-run", path}) })
	if code != exitStopped || !strings.Contains(out, "已停止") {
		t.Fatalf("exit %d out %q err %q, want %d and 已停止", code, out, e, exitStopped)
	}
	if strings.Contains(out, "click left") {
		t.Fatalf("clicked during the countdown: %q", out)
	}
}
