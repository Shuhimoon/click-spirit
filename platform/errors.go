package platform

import "errors"

// ErrUnsupported is returned by New on platforms without a desktop clicker.
// Android apps should call the mobile package instead of platform.New.
var ErrUnsupported = errors.New("這個系統不支援")
