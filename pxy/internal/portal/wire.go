package portal

import (
	"github.com/google/wire"
	"github.com/jovulic/surf/pxy/internal/config"
)

// WireSet wires up the Portal instance.
var WireSet = wire.NewSet(
	WirePortal,
)

// WirePortal handles Google Wire injections.
func WirePortal(conf config.Config) *Portal {
	return NewPortal(conf)
}
