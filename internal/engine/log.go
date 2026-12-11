package engine

import (
	"log/slog"

	"github.com/click-spirit/click-spirit/core"
)

func engineLog() *slog.Logger { return core.Logger("engine") }
