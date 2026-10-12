// Package main is the entry point for the Portal Proxy (pxy).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"syscall"
	"time"

	"github.com/alecthomas/kong"
	"github.com/skovtunenko/graterm"
	slogctx "github.com/veqryn/slog-context"

	"github.com/jovulic/surf/pxy/internal/config"
)

var Version = "dev"

var CLI struct {
	Start struct {
		Config string `help:"Path to config file. A value of \"-\" will cause it to read from stdin." name:"config" required:"" type:"path"`
	} `cmd:"" help:"Start the surf Proxy."`
}

func main() {
	ctx := context.Background()
	kongCtx := kong.Parse(&CLI,
		kong.Name("surf"),
		kong.Description("Surf Proxy manages browser instances."),
		kong.UsageOnError(),
	)

	switch kongCtx.Command() {
	case "start":
		configValue := CLI.Start.Config
		conf, err := config.BuildConfig(ctx, configValue)
		if err != nil {
			kongCtx.FatalIfErrorf(fmt.Errorf("failed to build config: %w", err))
		}

		logMode, err := mapLogMode(conf.Log.Format)
		if err != nil {
			kongCtx.FatalIfErrorf(fmt.Errorf("failed to parse log mode: %w", err))
		}
		logLevel, err := conf.Log.Level.SlogLevel()
		if err != nil {
			kongCtx.FatalIfErrorf(fmt.Errorf("failed to parse log level: %w", err))
		}

		logger := buildLogger(logMode, logLevel)
		slog.SetDefault(logger)
		ctx = slogctx.NewCtx(ctx, logger)
		ctx = slogctx.With(ctx, slog.String("version", Version))

		slogctx.Info(ctx, "application initializing", slog.Any("config", conf))

		var term *graterm.Terminator
		term, ctx = graterm.NewWithSignals(ctx, syscall.SIGINT, syscall.SIGTERM)

		app, err := WireApp(ctx, conf, term)
		if err != nil {
			slogctx.Error(ctx, "failed to wire app", slogctx.Err(err))
			os.Exit(1)
		}

		if err := app.Start(ctx); err != nil {
			slogctx.Error(ctx, "failed to sync app", slogctx.Err(err))
			_ = app.Shutdown(ctx)
			os.Exit(1)
		}

		app.Serve(ctx)

		// Register graceful shutdown.
		term.WithOrder(1).Register(10*time.Second, func(ctx context.Context) {
			if err := app.Shutdown(ctx); err != nil {
				slogctx.Error(ctx, "error during shutdown", slogctx.Err(err))
			}
		})

		if err := term.Wait(ctx, 30*time.Second); err != nil {
			slogctx.Error(ctx, "failed to gracefully terminate application", slogctx.Err(err))
			os.Exit(1)
		}
		slogctx.Info(ctx, "successfully terminated the application")
	}
}
