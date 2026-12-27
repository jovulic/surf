//go:build wireinject

package main

import (
	"context"

	"github.com/google/wire"
	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	"github.com/jovulic/surf/pxy/internal/portal"
	"github.com/jovulic/surf/pxy/internal/service"
	"github.com/skovtunenko/graterm"
)

func WireApp(
	ctx context.Context,
	conf config.Config,
	term *graterm.Terminator,
) (*App, error) {
	wire.Build(
		browser.WireSet,
		portal.WireSet,
		service.WireSet,
		NewApp,
	)
	return new(App), nil
}
