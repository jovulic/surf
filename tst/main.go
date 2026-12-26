package main

import (
	"context"
	"fmt"
	"log"

	"github.com/alecthomas/kong"
)

const (
	baseURL = "http://localhost:8080"
	wsURL   = "ws://localhost:8080/v1/browsers/test-core:connect"
	secret  = "sk_secret"
)

var CLI struct {
	Core struct {
		NoOrchestrate bool `help:"Skip container orchestration and run tests directly against localhost:8080" name:"no-orchestrate"`
	} `cmd:"" help:"Run standard base integration tests (CDP and WebRTC) against the Surf container"`

	Proxy struct {
		NoOrchestrate bool `help:"Skip container orchestration and run tests directly against localhost:8080" name:"no-orchestrate"`
	} `cmd:"" help:"Run unprivileged transparent proxy routing integration tests"`
}

func main() {
	ctx := context.Background()
	kongCtx := kong.Parse(&CLI,
		kong.Name("tst"),
		kong.Description("Surf Integration Testing Framework (tst)"),
		kong.UsageOnError(),
	)

	switch kongCtx.Command() {
	case "core":
		if !CLI.Core.NoOrchestrate {
			cleanup, err := orchestrate(ctx, false)
			if err != nil {
				log.Fatalf("Container orchestration failed: %v", err)
			}
			defer cleanup()
		}
		runCoreTests()

	case "proxy":
		if !CLI.Proxy.NoOrchestrate {
			cleanup, err := orchestrate(ctx, true)
			if err != nil {
				log.Fatalf("Container orchestration failed: %v", err)
			}
			defer cleanup()
		}
		runProxyTests()

	default:
		kongCtx.FatalIfErrorf(fmt.Errorf("unrecognized subcommand: %s", kongCtx.Command()))
	}
}
