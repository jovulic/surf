package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/alecthomas/kong"
)

const (
	baseURL = "http://localhost:8080"
	wsURL   = "ws://localhost:8080/v1/browsers/test-core:connect"
	secret  = "sk_secret"
)

var CLI struct {
	All struct {
	} `cmd:"" help:"Build the image once and run both core and proxy integration suites"`

	Core struct {
		NoOrchestrate bool `help:"Skip container orchestration and run tests directly against localhost:8080" name:"no-orchestrate"`
	} `cmd:"" help:"Run core runtime, auth, CDP, VNC and noVNC integration tests against the Surf container"`

	Proxy struct {
		NoOrchestrate bool `help:"Skip container orchestration and run tests directly against localhost:8080" name:"no-orchestrate"`
	} `cmd:"" help:"Run container-wide PROXY_URL and per-request proxy_server routing integration tests"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	kongCtx := kong.Parse(&CLI,
		kong.Name("tst"),
		kong.Description("Surf Integration Testing Framework (tst)"),
		kong.UsageOnError(),
	)

	var err error
	switch kongCtx.Command() {
	case "all":
		err = runAll(ctx)
	case "core":
		if CLI.Core.NoOrchestrate {
			err = runCoreTests(ctx)
		} else {
			err = runOrchestratedSuite(ctx, runOrchestratedCore)
		}
	case "proxy":
		if CLI.Proxy.NoOrchestrate {
			err = runProxyTests(ctx)
		} else {
			err = runOrchestratedSuite(ctx, runOrchestratedProxy)
		}
	default:
		err = fmt.Errorf("unrecognized subcommand: %s", kongCtx.Command())
	}

	if err != nil {
		stop()
		log.Printf("FAILED: %v", err)
		os.Exit(1)
	}
}

func runAll(ctx context.Context) error {
	imageTag, err := buildAndLoadImage(ctx)
	if err != nil {
		return err
	}
	if err := runOrchestratedCore(ctx, imageTag); err != nil {
		return err
	}
	return runOrchestratedProxy(ctx, imageTag)
}

func runOrchestratedSuite(ctx context.Context, fn func(context.Context, string) error) error {
	imageTag, err := buildAndLoadImage(ctx)
	if err != nil {
		return err
	}
	return fn(ctx, imageTag)
}

func runOrchestratedCore(ctx context.Context, imageTag string) error {
	if err := testImageInspect(ctx, imageTag); err != nil {
		return err
	}
	if err := testUserInitProfilesDir(ctx, imageTag); err != nil {
		return err
	}

	cleanup, err := startContainer(ctx, imageTag, containerOptions{
		Env: []string{"TZ=America/New_York"},
	})
	if err != nil {
		return err
	}
	defer cleanup()

	if err := testRuntimeContainer(ctx, containerName); err != nil {
		return err
	}
	if err := runCoreTests(ctx); err != nil {
		return err
	}
	if err := testRuntimeLogs(ctx, containerName); err != nil {
		return err
	}
	return testGracefulSIGINTShutdown(ctx, containerName)
}

func runOrchestratedProxy(ctx context.Context, imageTag string) error {
	cleanup, err := startContainer(ctx, imageTag, containerOptions{
		Env:       []string{"PROXY_URL=" + defaultProxyURL},
		ExtraArgs: []string{"--add-host", "host.containers.internal:host-gateway"},
	})
	if err != nil {
		return err
	}
	defer cleanup()

	if err := testProxyEnvFiles(ctx, containerName, defaultProxyURL); err != nil {
		return err
	}
	if err := runProxyTests(ctx); err != nil {
		return err
	}
	return testGracefulSIGTERMShutdown(ctx, containerName)
}
