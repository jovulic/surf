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

const (
	containerName   = "surf-cit-test"
	defaultProxyURL = "http://host.containers.internal:48081"
)

type containerOptions struct {
	Env       []string
	ExtraArgs []string
}

func buildAndLoadImage(ctx context.Context) (string, error) {
	fmt.Println("Building the Surf Chrome image with Nix...")
	buildCmd := exec.CommandContext(ctx, "nix", "build", "..#img-chrome", "--no-link", "--print-out-paths")
	var stdout, stderr bytes.Buffer
	buildCmd.Stdout = &stdout
	buildCmd.Stderr = &stderr
	if err := buildCmd.Run(); err != nil {
		return "", fmt.Errorf("nix build failed: %w (stderr: %s)", err, stderr.String())
	}
	imagePath := strings.TrimSpace(stdout.String())
	fmt.Printf("Built image path: %s\n", imagePath)

	fmt.Println("Loading image into Podman...")
	imgGenCmd := exec.CommandContext(ctx, imagePath)
	loadCmd := exec.CommandContext(ctx, "podman", "load")

	pipe, err := imgGenCmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	loadCmd.Stdin = pipe

	var loadStdout, loadStderr bytes.Buffer
	loadCmd.Stdout = &loadStdout
	loadCmd.Stderr = &loadStderr

	if err := imgGenCmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start image generator script: %w", err)
	}
	if err := loadCmd.Start(); err != nil {
		_ = imgGenCmd.Process.Kill()
		_ = imgGenCmd.Wait()
		return "", fmt.Errorf("failed to start podman load: %w", err)
	}

	genErr := imgGenCmd.Wait()
	loadErr := loadCmd.Wait()
	if genErr != nil {
		return "", fmt.Errorf("image generator script failed: %w", genErr)
	}
	if loadErr != nil {
		return "", fmt.Errorf("podman load failed: %w (stderr: %s)", loadErr, loadStderr.String())
	}

	loadOutput := loadStdout.String()
	fmt.Print(loadOutput)

	re := regexp.MustCompile(`localhost/surf:[a-zA-Z0-9.-]+`)
	imageTag := re.FindString(loadOutput)
	if imageTag == "" {
		reSHA := regexp.MustCompile(`[a-f0-9]{64}`)
		imageTag = reSHA.FindString(loadOutput)
	}
	if imageTag == "" {
		return "", fmt.Errorf("failed to parse loaded image tag or ID from podman load output: %s", loadOutput)
	}
	fmt.Printf("Successfully identified image: %s\n", imageTag)
	return imageTag, nil
}

func removeContainer(name string) {
	_ = exec.Command("podman", "rm", "-f", name).Run()
}

func readContainerLogs(name string) string {
	out, err := exec.Command("podman", "logs", name).CombinedOutput()
	if err != nil {
		return fmt.Sprintf("(failed to read logs: %v)\n%s", err, string(out))
	}
	return string(out)
}

func isContainerRunning(ctx context.Context, name string) bool {
	out, err := exec.CommandContext(ctx, "podman", "inspect", "-f", "{{.State.Running}}", name).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

func startContainer(ctx context.Context, imageTag string, opts containerOptions) (cleanup func(), err error) {
	cleanupFunc := func() {
		fmt.Println("Cleaning up: Removing test container...")
		removeContainer(containerName)
	}

	fmt.Println("Cleaning up any old test containers...")
	removeContainer(containerName)

	// Omit --rm so podman logs remains readable if the container exits before readiness.
	runArgs := []string{
		"run",
		"--name", containerName,
		"-d",
		"-p", "8080:8080",
		"-e", "SURF_SECRET=" + secret,
	}
	for _, env := range opts.Env {
		runArgs = append(runArgs, "-e", env)
	}
	runArgs = append(runArgs, opts.ExtraArgs...)
	runArgs = append(runArgs, imageTag)

	fmt.Println("Launching test container...")
	runCmd := exec.CommandContext(ctx, "podman", runArgs...)
	var runStderr bytes.Buffer
	runCmd.Stderr = &runStderr
	if err := runCmd.Run(); err != nil {
		cleanupFunc()
		return nil, fmt.Errorf("podman run failed: %w (stderr: %s)", err, runStderr.String())
	}

	fmt.Println("Waiting for gateway to become ready on http://localhost:8080/health...")
	client := &http.Client{Timeout: 1 * time.Second}
	for range 30 {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
		if reqErr != nil {
			logs := readContainerLogs(containerName)
			cleanupFunc()
			return nil, fmt.Errorf("build health request: %w\nContainer logs:\n%s", reqErr, logs)
		}
		resp, err := client.Do(req)
		if err == nil {
			status := resp.StatusCode
			_ = resp.Body.Close()
			if status == http.StatusOK {
				fmt.Println("Gateway is up and healthy!")
				return cleanupFunc, nil
			}
		}

		if ctx.Err() != nil {
			logs := readContainerLogs(containerName)
			cleanupFunc()
			return nil, fmt.Errorf("interrupted while waiting for gateway: %w\nContainer logs:\n%s", ctx.Err(), logs)
		}
		if !isContainerRunning(ctx, containerName) {
			logs := readContainerLogs(containerName)
			cleanupFunc()
			return nil, fmt.Errorf("container exited before becoming healthy.\nContainer logs:\n%s", logs)
		}

		select {
		case <-ctx.Done():
			logs := readContainerLogs(containerName)
			cleanupFunc()
			return nil, fmt.Errorf("interrupted while waiting for gateway: %w\nContainer logs:\n%s", ctx.Err(), logs)
		case <-time.After(1 * time.Second):
		}
	}

	logs := readContainerLogs(containerName)
	cleanupFunc()
	return nil, fmt.Errorf("gateway did not return HTTP 200 on /health within 30 seconds.\nContainer logs:\n%s", logs)
}
