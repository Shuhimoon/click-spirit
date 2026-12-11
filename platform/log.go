package platform

import (
	"log/slog"

	"github.com/click-spirit/click-spirit/core"
)

func platformLog() *slog.Logger { return core.Logger("platform") }
