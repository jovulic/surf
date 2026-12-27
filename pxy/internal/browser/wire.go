package browser

import (
	"github.com/google/wire"
	"github.com/jovulic/surf/pxy/internal/config"
)

var WireSet = wire.NewSet(
	WireBrowserManager,
)

func WireBrowserManager(conf config.Config) *BrowserManager {
	return NewBrowserManager(conf.Service.ProfilesDir)
}
