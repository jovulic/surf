package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type imageHealthcheck struct {
	Test     []string `json:"Test"`
	Interval int64    `json:"Interval"`
}

type imageConfig struct {
	ExposedPorts map[string]any    `json:"ExposedPorts"`
	Volumes      map[string]any    `json:"Volumes"`
	Env          []string          `json:"Env"`
	Healthcheck  *imageHealthcheck `json:"Healthcheck"`
}

type imageInspectEntry struct {
	Architecture string            `json:"Architecture"`
	Healthcheck  *imageHealthcheck `json:"Healthcheck"`
	Config       imageConfig       `json:"Config"`
}

func testImageInspect(ctx context.Context, imageTag string) error {
	fmt.Print("Inspecting OCI image metadata... ")
	out, err := exec.CommandContext(ctx, "podman", "image", "inspect", imageTag).Output()
	if err != nil {
		return fmt.Errorf("podman image inspect failed: %w", err)
	}

	var entries []imageInspectEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		return fmt.Errorf("unmarshal image inspect output: %w", err)
	}
	if len(entries) == 0 {
		return fmt.Errorf("podman image inspect returned no entries for %s", imageTag)
	}
	entry := entries[0]

	if entry.Architecture != "amd64" {
		return fmt.Errorf("expected image architecture amd64, got %q", entry.Architecture)
	}
	if len(entry.Config.ExposedPorts) != 1 {
		return fmt.Errorf("expected only 8080/tcp exposed, got %v", entry.Config.ExposedPorts)
	}
	if _, ok := entry.Config.ExposedPorts["8080/tcp"]; !ok {
		return fmt.Errorf("expected 8080/tcp in ExposedPorts, got %v", entry.Config.ExposedPorts)
	}
	if _, hasRun := entry.Config.Volumes["/run"]; hasRun {
		return fmt.Errorf("expected /run to be excluded from Volumes, got %v", entry.Config.Volumes)
	}
	for _, env := range entry.Config.Env {
		if strings.HasPrefix(env, "GST_PLUGIN_SYSTEM_PATH_1_0=") {
			return fmt.Errorf("expected GST_PLUGIN_SYSTEM_PATH_1_0 to be absent from Env, found %q", env)
		}
	}

	hc := entry.Healthcheck
	if hc == nil {
		hc = entry.Config.Healthcheck
	}
	if hc == nil || !strings.Contains(strings.Join(hc.Test, " "), "http://localhost:8080/health") {
		return fmt.Errorf("expected Healthcheck polling http://localhost:8080/health, got %+v", hc)
	}
	if hc.Interval != int64(10*time.Second) {
		return fmt.Errorf("expected Healthcheck interval 10s (%d), got %d", int64(10*time.Second), hc.Interval)
	}

	fmt.Println("OK")
	return nil
}

func testUserInitProfilesDir(ctx context.Context, imageTag string) error {
	fmt.Print("Testing user-init SURF_PROFILES_DIR handling... ")
	script := `set -eu
mkdir -p /run/s6/container_environment

mkdir -p /tmp/cit-existing/nested
touch /tmp/cit-existing/nested/keep
printf '%s' '/tmp/cit-existing' > /run/s6/container_environment/SURF_PROFILES_DIR
/etc/s6-overlay/s6-rc.d/user-init/up
existing_dir=$(stat -c '%u:%g' /tmp/cit-existing)
nested_file=$(stat -c '%u:%g' /tmp/cit-existing/nested/keep)
if [ "$existing_dir" != "1001:1001" ] || [ "$nested_file" != "0:0" ]; then
  echo "unexpected existing ownership: dir=$existing_dir nested=$nested_file" >&2
  exit 1
fi

printf '%s' '/tmp/cit-new-profiles' > /run/s6/container_environment/SURF_PROFILES_DIR
/etc/s6-overlay/s6-rc.d/user-init/up
new_dir=$(stat -c '%u:%g' /tmp/cit-new-profiles)
if [ "$new_dir" != "1001:1001" ]; then
  echo "unexpected new dir ownership: $new_dir" >&2
  exit 1
fi

cd /tmp
printf '%s' 'cit-rel-profiles' > /run/s6/container_environment/SURF_PROFILES_DIR
/etc/s6-overlay/s6-rc.d/user-init/up
if [ -e /tmp/cit-rel-profiles ]; then
  echo "relative SURF_PROFILES_DIR should not have been created" >&2
  exit 1
fi

printf '%s' ' /tmp/cit-leading-space' > /run/s6/container_environment/SURF_PROFILES_DIR
/etc/s6-overlay/s6-rc.d/user-init/up
if [ -e '/tmp/cit-leading-space' ] || [ -e ' /tmp/cit-leading-space' ]; then
  echo "leading-space SURF_PROFILES_DIR should not have been created" >&2
  exit 1
fi`

	cmd := exec.CommandContext(ctx, "podman", "run", "--rm", "--entrypoint", "/bin/sh", imageTag, "-c", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("user-init SURF_PROFILES_DIR check failed: %w\n%s", err, string(out))
	}

	fmt.Println("OK")
	return nil
}

func podmanExec(ctx context.Context, name string, args ...string) (string, error) {
	cmdArgs := append([]string{"exec", name}, args...)
	out, err := exec.CommandContext(ctx, "podman", cmdArgs...).CombinedOutput()
	return string(out), err
}

func testRuntimeContainer(ctx context.Context, name string) error {
	fmt.Println("Starting Container Runtime Verification...")
	fmt.Println("-----------------------------------------")

	if err := testTimezone(ctx, name); err != nil {
		return err
	}
	if err := testDirectories(ctx, name); err != nil {
		return err
	}
	pxyConfigPath, err := testDaemonsUID(ctx, name)
	if err != nil {
		return err
	}
	if err := testSockets(ctx, name); err != nil {
		return err
	}
	if err := testExeclinePipeline(ctx, name); err != nil {
		return err
	}
	if err := testCageWrapper(ctx, name); err != nil {
		return err
	}
	if err := testAbsentTools(ctx, name); err != nil {
		return err
	}
	if err := testBakedPxyConfig(ctx, name, pxyConfigPath); err != nil {
		return err
	}

	fmt.Println("-----------------------------------------")
	fmt.Println("Container Runtime Verification Complete. SUCCESS!")
	return nil
}

func testTimezone(ctx context.Context, name string) error {
	fmt.Print("Testing TZ /etc/localtime symlink... ")
	out, err := podmanExec(ctx, name, "sh", "-c", "readlink /etc/localtime && test -e /etc/localtime")
	if err != nil {
		return fmt.Errorf("timezone check failed: %w (output: %s)", err, strings.TrimSpace(out))
	}
	got := strings.TrimSpace(out)
	const want = "/usr/share/zoneinfo/America/New_York"
	if got != want {
		return fmt.Errorf("expected /etc/localtime -> %s, got %q", want, got)
	}
	fmt.Println("OK")
	return nil
}

func testDirectories(ctx context.Context, name string) error {
	fmt.Print("Testing runtime directory ownership and mode... ")
	out, err := podmanExec(ctx, name, "stat", "-c", "%u:%g", "/home/surf/.config/surf/profiles")
	if err != nil {
		return fmt.Errorf("stat profiles dir failed: %w (output: %s)", err, strings.TrimSpace(out))
	}
	if got := strings.TrimSpace(out); got != "1001:1001" {
		return fmt.Errorf("expected /home/surf/.config/surf/profiles ownership 1001:1001, got %q", got)
	}

	out, err = podmanExec(ctx, name, "stat", "-c", "%u:%g %a", "/run/user/surf")
	if err != nil {
		return fmt.Errorf("stat /run/user/surf failed: %w (output: %s)", err, strings.TrimSpace(out))
	}
	if got := strings.TrimSpace(out); got != "1001:1001 700" {
		return fmt.Errorf("expected /run/user/surf '1001:1001 700', got %q", got)
	}

	fmt.Println("OK")
	return nil
}

func testDaemonsUID(ctx context.Context, name string) (string, error) {
	fmt.Print("Testing all 7 application daemons run as UID 1001... ")
	const procScript = `for p in /proc/[0-9]*; do
  [ -r "$p/status" ] && [ -r "$p/comm" ] && [ -r "$p/cmdline" ] || continue
  uids=$(awk '/^Uid:/{print $2 "\t" $3; exit}' "$p/status")
  comm=$(cat "$p/comm")
  cmd=$(tr '\0' ' ' < "$p/cmdline")
  printf '%s\t%s\t%s\n' "$uids" "$comm" "$cmd"
done`

	required := []string{
		"dbus-session",
		"cage",
		"pipewire",
		"wireplumber",
		"pipewire-pulse",
		"wayvnc",
		"pxy",
	}

	deadline := time.Now().Add(15 * time.Second)
	var lastMissing []string
	var lastPxyCmd string

	for {
		out, err := podmanExec(ctx, name, "sh", "-c", procScript)
		if err != nil {
			return "", fmt.Errorf("read /proc entries failed: %w (output: %s)", err, out)
		}

		seen := make(map[string]bool, len(required))
		pxyConfigPath := ""
		for _, line := range strings.Split(out, "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 4)
			if len(parts) < 4 {
				continue
			}
			ruid, euid, comm, cmd := parts[0], parts[1], strings.TrimSpace(parts[2]), parts[3]
			if ruid != "1001" || euid != "1001" {
				continue
			}
			switch comm {
			case "dbus-daemon":
				if strings.Contains(cmd, "dbus-session.conf") {
					seen["dbus-session"] = true
				}
			case "cage", ".cage-wrapped":
				seen["cage"] = true
			case "pipewire", "wireplumber", "pipewire-pulse", "wayvnc":
				seen[comm] = true
			case "pxy":
				seen["pxy"] = true
				lastPxyCmd = cmd
				fields := strings.Fields(cmd)
				for i := 0; i < len(fields)-1; i++ {
					if fields[i] == "--config" {
						pxyConfigPath = fields[i+1]
						break
					}
				}
			}
		}

		missing := make([]string, 0)
		for _, daemon := range required {
			if !seen[daemon] {
				missing = append(missing, daemon)
			}
		}
		if len(missing) == 0 {
			if pxyConfigPath == "" {
				return "", fmt.Errorf("could not parse --config path from pxy cmdline: %q", lastPxyCmd)
			}
			fmt.Println("OK")
			return pxyConfigPath, nil
		}
		lastMissing = missing

		if time.Now().After(deadline) {
			return "", fmt.Errorf("timed out waiting for UID 1001 daemons; missing: %v", lastMissing)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func testSockets(ctx context.Context, name string) error {
	fmt.Print("Testing D-Bus and Wayland sockets as surf... ")
	sockets := []string{
		"/run/dbus/system_bus_socket",
		"/run/user/surf/bus",
		"/run/user/surf/wayland-0",
	}
	for _, sock := range sockets {
		out, err := podmanExec(ctx, name, "s6-setuidgid", "surf", "sh", "-c", `test -S "$1" && test -r "$1" && test -w "$1"`, "_", sock)
		if err != nil {
			return fmt.Errorf("socket %s not accessible as surf: %w (output: %s)", sock, err, strings.TrimSpace(out))
		}
	}
	fmt.Println("OK")
	return nil
}

func testExeclinePipeline(ctx context.Context, name string) error {
	fmt.Print("Testing execline pipeline -w exit code preservation... ")
	wrappers := []string{
		"/etc/s6-overlay/s6-rc.d/user-init/up",
		"/etc/s6-overlay/s6-rc.d/pxy/run",
	}
	var userInitContent string
	for _, wrapper := range wrappers {
		out, err := podmanExec(ctx, name, "cat", wrapper)
		if err != nil {
			return fmt.Errorf("read wrapper %s failed: %w", wrapper, err)
		}
		if !strings.Contains(out, "pipeline -w ") {
			return fmt.Errorf("wrapper %s does not contain 'pipeline -w '", wrapper)
		}
		if wrapper == wrappers[0] {
			userInitContent = out
		}
	}

	firstLine, _, _ := strings.Cut(userInitContent, "\n")
	if !strings.HasPrefix(firstLine, "#!") {
		return fmt.Errorf("unexpected shebang in %s: %q", wrappers[0], firstLine)
	}
	fields := strings.Fields(strings.TrimPrefix(firstLine, "#!"))
	if len(fields) == 0 {
		return fmt.Errorf("empty shebang in %s: %q", wrappers[0], firstLine)
	}
	execlineb := fields[0]

	probe := `pipeline -w { awk "{ print \"[probe] \" \$0; fflush() }" } fdmove -c 2 1 sh -c "echo failing; exit 9"`
	out, err := podmanExec(ctx, name, execlineb, "-P", "-c", probe)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 9 {
		return fmt.Errorf("expected execlineb probe exit code 9, got err=%v output=%q", err, out)
	}
	if !strings.Contains(out, "[probe] failing") {
		return fmt.Errorf("expected execlineb probe output to contain '[probe] failing', got %q", out)
	}

	fmt.Println("OK")
	return nil
}

func testAbsentTools(ctx context.Context, name string) error {
	fmt.Print("Testing unused tools are absent... ")
	out, err := podmanExec(ctx, name, "sh", "-c", "! command -v wlrctl >/dev/null 2>&1 && ! command -v gst-launch-1.0 >/dev/null 2>&1")
	if err != nil {
		return fmt.Errorf("unexpected tool present in PATH (wlrctl or gst-launch-1.0): %w (output: %s)", err, strings.TrimSpace(out))
	}
	fmt.Println("OK")
	return nil
}

func testBakedPxyConfig(ctx context.Context, name, configPath string) error {
	fmt.Print("Testing baked pxy-config.json defaults... ")
	out, err := podmanExec(ctx, name, "cat", configPath)
	if err != nil {
		return fmt.Errorf("read baked config %s failed: %w (output: %s)", configPath, err, strings.TrimSpace(out))
	}

	var cfg map[string]any
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		return fmt.Errorf("unmarshal baked config %s failed: %w", configPath, err)
	}
	if _, hasDesktop := cfg["desktop"]; hasDesktop {
		return fmt.Errorf("expected baked config %s to omit 'desktop' key, got %s", configPath, out)
	}
	logSection, ok := cfg["log"].(map[string]any)
	if !ok {
		return fmt.Errorf("expected baked config %s to contain 'log' object, got %s", configPath, out)
	}
	if level, _ := logSection["level"].(string); level != "INFO" {
		return fmt.Errorf("expected baked config log.level == INFO, got %q", level)
	}
	if format, _ := logSection["format"].(string); format != "TEXT" {
		return fmt.Errorf("expected baked config log.format == TEXT, got %q", format)
	}
	serviceSection, ok := cfg["service"].(map[string]any)
	if !ok {
		return fmt.Errorf("expected baked config %s to contain 'service' object, got %s", configPath, out)
	}
	if bindAddr, _ := serviceSection["bindAddress"].(string); bindAddr != ":8080" {
		return fmt.Errorf("expected baked config service.bindAddress == :8080, got %q", bindAddr)
	}

	fmt.Println("OK")
	return nil
}

func testRuntimeLogs(ctx context.Context, name string) error {
	fmt.Print("Testing container logs for INFO defaults and secret redaction... ")
	out, err := exec.CommandContext(ctx, "podman", "logs", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("podman logs %s failed: %w (output: %s)", name, err, string(out))
	}
	logs := string(out)

	sawInfo := false
	sawTokenRedacted := false
	sawSecretRedacted := false
	for _, line := range strings.Split(logs, "\n") {
		if !strings.Contains(line, "[pxy]") {
			continue
		}
		if strings.Contains(line, "level=INFO") {
			sawInfo = true
		}
		if strings.Contains(line, "level=DEBUG") {
			return fmt.Errorf("unexpected DEBUG log line from pxy: %q", line)
		}
		if strings.Contains(line, "token=REDACTED") {
			sawTokenRedacted = true
		}
		if strings.Contains(line, "secret=[REDACTED]") {
			sawSecretRedacted = true
		}
	}
	if !sawInfo {
		return fmt.Errorf("expected at least one [pxy] level=INFO log line in container logs")
	}
	if !sawTokenRedacted {
		return fmt.Errorf("expected [pxy] container logs to contain 'token=REDACTED' after authenticated requests")
	}
	if !sawSecretRedacted {
		return fmt.Errorf("expected [pxy] container logs to contain 'secret=[REDACTED]' from startup config log")
	}
	if strings.Contains(logs, secret) {
		return fmt.Errorf("container logs leaked verbatim secret")
	}

	fmt.Println("OK")
	return nil
}

func runCageWrapperCase(ctx context.Context, name, mode, sig string, wantRC int) error {
	if _, err := podmanExec(ctx, name, "rm", "-f", "/tmp/cit-cage-probe/child.pid", "/tmp/cit-cage-probe/wrapper.pid", "/tmp/cit-cage-probe/ready"); err != nil {
		return fmt.Errorf("clear probe files (%s): %w", mode, err)
	}

	caseCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Run in the foreground of podman exec (without setsid, which forks and exits 0 in BusyBox)
	// so SIGINT stays unignored and the wrapper's exact exit code propagates.
	cmd := exec.CommandContext(caseCtx, "podman", "exec", name, "sh", "-c",
		`exec env PATH="/tmp/cit-cage-probe:$PATH" STUB_MODE="$1" "$(tail -n 1 /etc/s6-overlay/s6-rc.d/cage/run)"`,
		"_", mode,
	)
	var cmdOut strings.Builder
	cmd.Stdout = &cmdOut
	cmd.Stderr = &cmdOut
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start wrapper case (%s/%s): %w", mode, sig, err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var childPID, wrapperPID string
	readyDeadline := time.Now().Add(3 * time.Second)
	for {
		out, err := podmanExec(caseCtx, name, "sh", "-c",
			`[ -s /tmp/cit-cage-probe/ready ] && [ -s /tmp/cit-cage-probe/child.pid ] && [ -s /tmp/cit-cage-probe/wrapper.pid ] && printf '%s %s' "$(cat /tmp/cit-cage-probe/child.pid)" "$(cat /tmp/cit-cage-probe/wrapper.pid)"`,
		)
		if err == nil {
			fields := strings.Fields(out)
			if len(fields) == 2 {
				childPID, wrapperPID = fields[0], fields[1]
				break
			}
		}
		if time.Now().After(readyDeadline) {
			cancel()
			<-done
			return fmt.Errorf("timed out waiting for stub cage (%s/%s); output: %s", mode, sig, cmdOut.String())
		}
		select {
		case <-caseCtx.Done():
			<-done
			return caseCtx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	if sig != "" {
		if out, err := podmanExec(caseCtx, name, "kill", "-"+sig, wrapperPID); err != nil {
			cancel()
			<-done
			return fmt.Errorf("signal -%s wrapper pid %s failed: %w (output: %s)", sig, wrapperPID, err, out)
		}
	}

	var waitErr error
	select {
	case waitErr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return fmt.Errorf("wrapper case (%s/%s) did not exit within 5s; output: %s", mode, sig, cmdOut.String())
	}

	gotRC := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(waitErr, &exitErr) {
			return fmt.Errorf("wrapper case (%s/%s) wait failed: %w", mode, sig, waitErr)
		}
		gotRC = exitErr.ExitCode()
	}
	if gotRC != wantRC {
		return fmt.Errorf("wrapper case (%s/%s) exited with %d, want %d; output: %s", mode, sig, gotRC, wantRC, cmdOut.String())
	}

	childDeadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := podmanExec(ctx, name, "kill", "-0", childPID); err != nil {
			return nil
		}
		if time.Now().After(childDeadline) {
			_, _ = podmanExec(ctx, name, "kill", "-KILL", childPID)
			return fmt.Errorf("wrapper case (%s/%s) left stub child pid %s alive", mode, sig, childPID)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func testCageWrapper(ctx context.Context, name string) error {
	fmt.Print("Testing cage wrapper exit propagation and signal cleanup... ")
	setupScript := `set -eu
probe_dir=/tmp/cit-cage-probe
rm -rf "$probe_dir"
mkdir -p "$probe_dir"
chmod 777 "$probe_dir"
cat > "$probe_dir/cage" <<'EOF'
#!/bin/sh
sleep 300 &
child_pid=$!
printf '%s' "$child_pid" > /tmp/cit-cage-probe/child.pid
printf '%s' "$PPID" > /tmp/cit-cage-probe/wrapper.pid
printf 'ready' > /tmp/cit-cage-probe/ready
if [ "${STUB_MODE:-}" = "crash" ]; then
  exit 42
fi
trap 'wait "$child_pid" 2>/dev/null || true; exit 0' TERM
wait "$child_pid"
EOF
chmod 755 "$probe_dir/cage"`

	if out, err := podmanExec(ctx, name, "sh", "-c", setupScript); err != nil {
		return fmt.Errorf("setup cage wrapper probe failed: %w (output: %s)", err, strings.TrimSpace(out))
	}
	defer func() {
		_, _ = podmanExec(context.Background(), name, "rm", "-rf", "/tmp/cit-cage-probe")
	}()

	if err := runCageWrapperCase(ctx, name, "crash", "", 42); err != nil {
		return err
	}
	if err := runCageWrapperCase(ctx, name, "wait", "TERM", 0); err != nil {
		return err
	}
	if err := runCageWrapperCase(ctx, name, "wait", "INT", 0); err != nil {
		return err
	}

	fmt.Println("OK")
	return nil
}

var shutdownServices = []string{
	"pxy",
	"pipewire-pulse",
	"wireplumber",
	"pipewire",
	"capture",
	"cage",
	"dbus-session",
	"dbus",
}

func assertAllServicesStopped(logs, sig string) error {
	for _, svc := range shutdownServices {
		marker := fmt.Sprintf("service %s successfully stopped", svc)
		if !strings.Contains(logs, marker) {
			return fmt.Errorf("expected %q after %s; logs:\n%s", marker, sig, logs)
		}
	}
	return nil
}

func testGracefulSIGINTShutdown(ctx context.Context, name string) error {
	fmt.Print("Testing graceful SIGINT shutdown (<= 5s)... ")
	start := time.Now()
	if out, err := exec.CommandContext(ctx, "podman", "kill", "--signal", "INT", name).CombinedOutput(); err != nil {
		return fmt.Errorf("podman kill --signal INT %s failed: %w (output: %s)", name, err, string(out))
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	waitOut, err := exec.CommandContext(waitCtx, "podman", "wait", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("container %s did not exit cleanly within 5s after SIGINT: %w (output: %s)", name, err, string(waitOut))
	}
	exitCode, err := strconv.Atoi(strings.TrimSpace(string(waitOut)))
	if err != nil {
		return fmt.Errorf("parse podman wait exit code %q after SIGINT: %w", string(waitOut), err)
	}
	if exitCode == 137 {
		return fmt.Errorf("container %s exited with 137 (SIGKILL) after SIGINT", name)
	}

	logs := readContainerLogs(name)
	if err := assertAllServicesStopped(logs, "SIGINT"); err != nil {
		return err
	}

	fmt.Printf("OK (%.2fs, rc=%d)\n", time.Since(start).Seconds(), exitCode)
	return nil
}

func testGracefulSIGTERMShutdown(ctx context.Context, name string) error {
	fmt.Print("Testing graceful SIGTERM shutdown (<= 5s, no SIGKILL)... ")
	start := time.Now()
	out, err := exec.CommandContext(ctx, "podman", "stop", "-t", "5", name).CombinedOutput()
	elapsed := time.Since(start)
	if err != nil {
		return fmt.Errorf("podman stop -t 5 %s failed: %w (output: %s)", name, err, string(out))
	}
	if strings.Contains(string(out), "SIGKILL") {
		return fmt.Errorf("podman stop -t 5 fell back to SIGKILL: %s", string(out))
	}
	if elapsed > 5*time.Second {
		return fmt.Errorf("podman stop -t 5 took %.2fs (> 5s)", elapsed.Seconds())
	}
	if isContainerRunning(ctx, name) {
		return fmt.Errorf("container %s is still running after podman stop -t 5", name)
	}

	codeOut, err := exec.CommandContext(ctx, "podman", "inspect", "-f", "{{.State.ExitCode}}", name).Output()
	if err != nil {
		return fmt.Errorf("inspect exit code for %s failed: %w", name, err)
	}
	exitCode, err := strconv.Atoi(strings.TrimSpace(string(codeOut)))
	if err != nil {
		return fmt.Errorf("parse ExitCode %q for %s: %w", string(codeOut), name, err)
	}
	if exitCode == 137 {
		return fmt.Errorf("container %s exited with 137 (SIGKILL) after SIGTERM", name)
	}

	logs := readContainerLogs(name)
	if err := assertAllServicesStopped(logs, "SIGTERM"); err != nil {
		return err
	}

	fmt.Printf("OK (%.2fs, rc=%d)\n", elapsed.Seconds(), exitCode)
	return nil
}
