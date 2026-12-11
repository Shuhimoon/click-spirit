package core

import (
	"log/slog"
	"sync/atomic"

	"github.com/click-spirit/click-spirit/core/imagematch"
)

// logBase replaces slog.Default for this module's packages when set.
var logBase atomic.Pointer[slog.Logger]

// SetLogger sends the logs of core (and of packages that use core.Logger) to
// l. Nil goes back to slog.Default. Debug lines show only when l's handler
// enables slog.LevelDebug.
func SetLogger(l *slog.Logger) {
	logBase.Store(l)
	imagematch.SetLogger(l)
}

// Logger returns the shared logger tagged with component, for example
// "core/runner". Packages in this module log through it so one SetLogger
// call (or slog.SetDefault) controls every log line.
func Logger(component string) *slog.Logger {
	base := logBase.Load()
	if base == nil {
		base = slog.Default()
	}
	return base.With("component", component)
}

func scriptLog() *slog.Logger { return Logger("core/script") }
func runLog() *slog.Logger    { return Logger("core/runner") }
