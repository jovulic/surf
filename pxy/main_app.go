package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jovulic/surf/pxy/internal/browser"
	"github.com/jovulic/surf/pxy/internal/config"
	slogctx "github.com/veqryn/slog-context"
)

type App struct {
	server *http.Server
	mgr    *browser.BrowserManager
	conf   config.Config
}

// NewApp initializes a new App instance.
func NewApp(
	server *http.Server,
	mgr *browser.BrowserManager,
	conf config.Config,
) *App {
	return &App{
		server: server,
		mgr:    mgr,
		conf:   conf,
	}
}

// Start starts any background capabilities of the application.
func (a *App) Start(ctx context.Context) error {
	if err := a.mgr.ValidateProfilesDir(); err != nil {
		return fmt.Errorf("invalid profiles directory: %w", err)
	}
	slogctx.Info(ctx, "initializing lazy dynamic browser manager")
	return nil
}

// Shutdown performs a graceful cleanup.
func (a *App) Shutdown(ctx context.Context) error {
	slogctx.Info(ctx, "shutting down http server")
	if err := a.server.Shutdown(ctx); err != nil {
		slogctx.Error(ctx, "http server shutdown error", slogctx.Err(err))
	}

	slogctx.Info(ctx, "shutting down and cleaning up active browser profiles")
	a.mgr.ShutdownAll(ctx)
	return nil
}

// Serve starts the server listener.
func (a *App) Serve(ctx context.Context) {
	go func() {
		slogctx.Info(ctx, "server listening", slog.String("addr", a.server.Addr))
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slogctx.Error(ctx, "http server error", slogctx.Err(err))
		}
	}()
}
