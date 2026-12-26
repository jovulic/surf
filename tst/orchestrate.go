package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

func orchestrate(ctx context.Context, useProxy bool) (cleanup func(), err error) {
	// Build the Surf Chrome image.
	fmt.Println("Building the Surf Chrome image with Nix...")
	buildCmd := exec.CommandContext(ctx, "nix", "build", "..#img-chrome", "--no-link", "--print-out-paths")
	var stdout, stderr bytes.Buffer
	buildCmd.Stdout = &stdout
	buildCmd.Stderr = &stderr
	if err := buildCmd.Run(); err != nil {
		return nil, fmt.Errorf("nix build failed: %w (stderr: %s)", err, stderr.String())
	}
	imagePath := strings.TrimSpace(stdout.String())
	fmt.Printf("Built image path: %s\n", imagePath)

	// Load the image into Podman.
	fmt.Println("Loading image into Podman...")
	imgGenCmd := exec.CommandContext(ctx, imagePath)
	loadCmd := exec.CommandContext(ctx, "podman", "load")

	pipe, err := imgGenCmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	loadCmd.Stdin = pipe

	var loadStdout, loadStderr bytes.Buffer
	loadCmd.Stdout = &loadStdout
	loadCmd.Stderr = &loadStderr

	if err := imgGenCmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start image generator script: %w", err)
	}
	if err := loadCmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start podman load: %w", err)
	}

	_ = imgGenCmd.Wait()
	if err := loadCmd.Wait(); err != nil {
		return nil, fmt.Errorf("podman load failed: %w (stderr: %s)", err, loadStderr.String())
	}

	loadOutput := loadStdout.String()
	fmt.Print(loadOutput)

	// Extract the loaded image tag/name.
	re := regexp.MustCompile(`localhost/surf:[a-zA-Z0-9.-]+`)
	imageTag := re.FindString(loadOutput)
	if imageTag == "" {
		reSHA := regexp.MustCompile(`[a-f0-9]{64}`)
		imageTag = reSHA.FindString(loadOutput)
	}

	if imageTag == "" {
		return nil, fmt.Errorf("failed to parse loaded image tag or ID from podman load output: %s", loadOutput)
	}
	fmt.Printf("Successfully identified image: %s\n", imageTag)

	// Define cleanup function to ensure container is stopped.
	cleanupFunc := func() {
		fmt.Println("Cleaning up: Ensuring test container is stopped...")
		_ = exec.Command("podman", "stop", "surf-cit-test").Run()
	}

	// Stop any existing test containers.
	fmt.Println("Cleaning up any old test containers...")
	_ = exec.Command("podman", "stop", "surf-cit-test").Run()

	// Start the container in detached mode.
	fmt.Println("Launching test container...")
	var runArgs []string
	if useProxy {
		runArgs = []string{
			"run",
			"--name", "surf-cit-test",
			"-e", "PROXY_URL=http://host.containers.internal:48081",
			"--add-host", "host.containers.internal:host-gateway",
			"-p", "8080:8080",
			"-p", "9222:9222",
			"-d",
			"--rm",
			imageTag,
		}
	} else {
		runArgs = []string{
			"run",
			"--name", "surf-cit-test",
			"-p", "8080:8080",
			"-p", "9222:9222",
			"-d",
			"--rm",
			imageTag,
		}
	}

	runCmd := exec.CommandContext(ctx, "podman", runArgs...)
	var runStderr bytes.Buffer
	runCmd.Stderr = &runStderr
	if err := runCmd.Run(); err != nil {
		cleanupFunc()
		return nil, fmt.Errorf("podman run failed: %w (stderr: %s)", err, runStderr.String())
	}

	// Wait for the proxy to become healthy.
	fmt.Println("Waiting for proxy to start on http://localhost:8080...")
	ready := false
	client := &http.Client{Timeout: 1 * time.Second}
	for range 30 {
		resp, err := client.Head("http://localhost:8080")
		if err == nil {
			_ = resp.Body.Close()
			ready = true
			break
		}
		time.Sleep(1 * time.Second)
	}

	if !ready {
		cleanupFunc()
		logCmd := exec.Command("podman", "logs", "surf-cit-test")
		logs, _ := logCmd.CombinedOutput()
		return nil, fmt.Errorf("proxy failed to respond within 30 seconds. Container logs:\n%s", string(logs))
	}

	fmt.Println("Proxy is up and running!")
	return cleanupFunc, nil
}
