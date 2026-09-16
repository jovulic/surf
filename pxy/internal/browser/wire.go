package browser

import (
	"github.com/google/wire"
)

var WireSet = wire.NewSet(
	WireBrowserManager,
)

func WireBrowserManager() *BrowserManager {
	return NewBrowserManager()
}
