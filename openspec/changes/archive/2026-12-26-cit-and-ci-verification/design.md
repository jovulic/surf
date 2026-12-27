## Context

Earlier changes implemented container hardening, runtime configuration and authentication, API and Session hardening, and Cockpit UI polish. `tst/` still boots the Container without `SURF_SECRET`, polls `HEAD /`, rebuilds the Nix image twice under `just cit`, omits runtime/metadata/`user-init` assertions, skips browser-side `noVNC` verification, and never tests `PROXY_URL` without `?proxy_server=`. `.github/workflows/release.yml` also handles releases only. This change completes the remaining items in [D-0017](/doc/decisions/0017-podman-container-integration-tests.md) alongside [D-0016](/doc/decisions/0016-repository-tooling-and-commits.md).

## Goals / Non-Goals

**Goals:**

- Build and load the Nix OCI image once across `core` and `proxy` suites in `just cit`, with guaranteed Container cleanup on error or interrupt and crash-log capture on early exit or timeout.
- Verify OCI image metadata, `user-init` `SURF_PROFILES_DIR` behavior, `TZ`, ownership and modes, UID `1001` across all seven application daemons, socket accessibility, `execline` `pipeline -w`, absent unused tools, baked `pxy-config.json`, `SURF_SECRET` auth enforcement, a headless CDP `noVNC` smoke test, post-request redacted `INFO`-only logs, six s6 proxy env files, default `PROXY_URL` routing, and `?proxy_server=` override routing.
- Add `pkgs.actionlint` to `flake.nix` and root `just check`, and add `.github/workflows/ci.yml` running `nix develop -c just check` on pull requests and pushes to `main`.
- Update `/doc/engineering/08_SOURCE.md`, `/doc/engineering/09_DELIVERY.md`, `/doc/decisions/0016-repository-tooling-and-commits.md`, and `/doc/decisions/0017-podman-container-integration-tests.md`.

**Non-Goals:**

- Running `just test` or `just cit` inside GitHub Actions for v1 (kept local to keep PR CI lightweight).
- Changing runtime behavior in `bws/`, `img/`, or `pxy/`.
- Merging `specs/cit-and-ci/spec.md` into `openspec/specs/` (this change archives with `--skip-specs` per `/openspec/config.yaml`).

## Decisions

1. **Single build/load, no `--rm`, liveness polling, and scoped cleanup.** Split `tst/orchestrate.go` into `buildAndLoadImage` and `startContainer`, invoked via `go run . all` (`tst/justfile` `suite="all"`). Omit `--rm` from `podman run` because `--rm` deletes a crashed Container before `podman logs` can read it. Poll `GET /health` (`200`) and check `podman inspect -f {{.State.Running}}` on failed polls to fail fast with logs on early exit. Wrap `main()` in `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`, scope each suite's `defer cleanup()` (`podman rm -f surf-cit-test`) inside its own helper so `core` stops before `proxy` starts, and return errors instead of calling `log.Fatalf`.
2. **`/proc/[0-9]*` inspection instead of `ps -eo uid`.** BusyBox `ps` inside the Container rejects `-o uid`. Scanning `/proc/[0-9]*/status`, `comm`, and `cmdline` verifies real and effective UID `1001`, distinguishes session-bus `dbus-daemon` (`dbus-session.conf`) from root's system bus (`dbus-system.conf`), and matches either `cage` or `.cage-wrapped` because Nix wraps `cage`. A bounded 15-second poll tolerates parallel s6 startup after `cage`.
3. **Top-level `Healthcheck` decoding in `podman image inspect`.** Podman places `Healthcheck` at `.[0].Healthcheck` and leaves `.[0].Config.Healthcheck` as `null`, so `tst/` reads top-level `Healthcheck` with a `Config.Healthcheck` fallback.
4. **Ephemeral `user-init` run with `/run/s6/container_environment` created first.** Booting full `/init` with a relative `SURF_PROFILES_DIR` fails in `pxy`'s `BuildConfig`, and `img/modules/s6/default.nix` only creates `/run`. The ephemeral `podman run --rm --entrypoint /bin/sh` script runs `mkdir -p /run/s6/container_environment` before writing `SURF_PROFILES_DIR` and calling `/etc/s6-overlay/s6-rc.d/user-init/up`.
5. **Baked wrapper check plus `execlineb -P -c` probe.** Confirm `pipeline -w ` appears in `/etc/s6-overlay/s6-rc.d/user-init/up` and `/etc/s6-overlay/s6-rc.d/pxy/run`, extract the binary path by stripping `#!` and taking the first token (dropping `-P`), and execute `<execlineb> -P -c 'pipeline -w { awk "{ print \"[probe] \" \$0; fflush() }" } fdmove -c 2 1 sh -c "echo failing; exit 9"'` asserting exit code `9` and `[probe] failing`.
6. **Zero-dependency headless `noVNC` smoke test (`testNoVNCSmoke`).** Reuse Surf's own Gateway by dialing `test-novnc-smoke:connect?token=sk_secret&headless=true`, creating and attaching a `"page"` target, setting the `surf_token` cookie via `Network.setCookie`, and navigating to `http://localhost:8080/vnc?id=test-core`. Poll `Runtime.evaluate` up to 15 seconds for `window.RFB`, `"connected successfully"` in `#log`, and a non-empty `#vnc-target canvas`, while failing on any HTTP `>= 400`, non-canceled `Network.loadingFailed`, `Runtime.exceptionThrown`, or console `error`.
7. **Post-request `podman logs` ordering.** Run `testRuntimeLogs` after `testHealthAndAuth`, `testWebSocket`, `testVNC`, and `testNoVNCSmoke` so `podman logs` verifies both startup `config.LogValue()` redaction and live `SlogMiddleware` `token=REDACTED` output with zero `[pxy]` `level=DEBUG` lines and zero verbatim secret leakage.
8. **Mutex-protected mock proxies and bounded `Shutdown`.** Record every intercepted request in a mutex-protected slice alongside a buffered-1 non-blocking notify channel so unrelated Chromium traffic cannot drop override hits or cause false negatives. Close `test-proxy-default`'s WebSocket before starting `test-proxy-override`, wait a 500 ms settle window once `:48082` matches `192.0.2.2` before checking `:48081`, and shut down each mock server with a 3-second timeout falling back to `Close()`.
9. **Lightweight CI running `just check` only, plus `actionlint`.** Three tests in `pxy/internal/browser/manager_test.go` (`TestBrowserManager_Lifecycle`, `TestBrowserManager_ShutdownAll`, `TestBrowserManager_Terminate`) launch real `bws.chrome` four times with `--ozone-platform=wayland --headless=new --no-sandbox` without `WAYLAND_DISPLAY` in `flake.nix`. Keeping `.github/workflows/ci.yml` to a single `nix develop -c just check` invocation keeps PR CI fast and reliable while `just test` and `just cit` stay local for v1. Adding `pkgs.actionlint` to `flake.nix` and root `just check` validates both `ci.yml` and `release.yml` using the dev shell.
10. **Archive with `--skip-specs`.** OpenSpec 1.3.1's `openspec validate --all --strict` rejects active changes without a delta spec, while `/openspec/config.yaml` reserves `openspec/specs/` for Surf's own behavior. Including `specs/cit-and-ci/spec.md` satisfies strict validation and `built-specs` review, and archiving with `--skip-specs` keeps `openspec/specs/` free of tooling specs.

## Risks / Trade-offs

- **Cold Nix dev-shell fetch on `ubuntu-latest` →** Every CI run fetches `devShells.default` (`bws.chrome`, `cage`, `podman`, `alloy6`, `openspec`, `actionlint`, etc.) once in a single `nix develop -c just check` call, and keeping `just test` and `just cit` out of CI avoids Chromium/Podman runtime cost on top of that download.
- **Parallel s6 startup timing →** Bounded 15-second `/proc` polling tolerates `wireplumber`, `pipewire-pulse`, or `wayvnc` finishing `exec` shortly after `GET /health` returns `200`.
- **Host firewall or port conflicts on `48081`/`48082` →** Both ports bind `0.0.0.0` only during the `proxy` suite and shut down with a 3-second timeout plus `Close()` fallback.
- **Headless `noVNC` smoke test flakiness →** If Chromium or `noVNC` timing proves messy in `just cit`, stop and re-plan rather than adding fragile workarounds.

## Migration Plan

No runtime migration is required. Once merged, `just cit` runs the expanded harness, `just check` runs `actionlint`, and `.github/workflows/ci.yml` runs on pull requests and pushes to `main`.
