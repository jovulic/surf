## ADDED Requirements

### Requirement: Single-build CIT orchestration with authentication, crash logs and signal handling

`tst` SHALL expose `core`, `proxy` and `all` subcommands, with `tst/justfile` `test suite="all"` invoking `go run . all` so `just cit` builds `..#img-chrome` and loads it into Podman once across both suites while keeping `core` and `proxy` runnable standalone (including `--no-orchestrate`). Orchestrated runs SHALL omit `--rm` from `podman run`, pass `-e SURF_SECRET=sk_secret`, force-remove any stale `surf-cit-test` Container via `podman rm -f` before launch and in per-suite deferred cleanup, listen for `SIGINT` and `SIGTERM` via `signal.NotifyContext`, return errors from suite runners instead of calling `log.Fatalf` before cleanup runs, poll `GET http://localhost:8080/health` for HTTP `200`, check Container liveness inside the readiness loop to fail fast on early exit, and capture `podman logs surf-cit-test` before cleanup on early exit or timeout, per [D-0017](/doc/decisions/0017-podman-container-integration-tests.md) (C-01, C-09).

#### Scenario: just cit builds and loads the OCI image once across suites

- **WHEN** a contributor runs `just cit` (or `go run . all`)
- **THEN** `tst` builds `..#img-chrome` and runs `podman load` once, runs `core` and then `proxy` in separate scoped helpers against fresh Containers booted without `--rm` and with `SURF_SECRET=sk_secret`, waits for `GET /health` HTTP `200` on each, and removes `core`'s Container via `podman rm -f` before starting `proxy`

#### Scenario: Early exit or failed readiness captures container logs before cleanup

- **WHEN** a started `surf-cit-test` Container exits before becoming ready or does not return HTTP `200` from `GET /health` within 30 seconds
- **THEN** `tst` reads `podman logs surf-cit-test`, includes those logs in the returned error, and then removes the Container via `podman rm -f`

#### Scenario: --no-orchestrate runs endpoint checks without Podman

- **WHEN** a contributor runs `core --no-orchestrate` against a Gateway running with `SURF_SECRET=sk_secret`, or `proxy --no-orchestrate` against a Gateway running with `SURF_SECRET=sk_secret` and `PROXY_URL=http://host.containers.internal:48081`
- **THEN** `tst` skips `nix build`, `podman load`, `podman run`, image inspection, `user-init`, `podman exec`, and `podman logs` checks, and executes only the HTTP, WebSocket, browser `noVNC`, and proxy routing assertions

### Requirement: OCI image metadata, runtime supervision, user-init, auth, noVNC and log verification

Orchestrated `core` SHALL verify the image metadata contract in [/openspec/specs/container-runtime/spec.md](/openspec/specs/container-runtime/spec.md) and [/doc/engineering/10_OPERATIONS.md#observability](/doc/engineering/10_OPERATIONS.md#observability) via `podman image inspect`, reading top-level `Healthcheck` with a `Config.Healthcheck` fallback (C-01, C-11, T-02). Orchestrated `core` SHALL run an ephemeral `podman run --rm --entrypoint /bin/sh` check that creates `/run/s6/container_environment` (`mkdir -p`) and invokes `/etc/s6-overlay/s6-rc.d/user-init/up` to verify `SURF_PROFILES_DIR` behavior in [/openspec/specs/runtime-config-and-auth/spec.md](/openspec/specs/runtime-config-and-auth/spec.md) ([D-0009](/doc/decisions/0009-runtime-config-and-auth.md)). Against the running `core` Container booted with `SURF_SECRET=sk_secret` and `TZ=America/New_York`, orchestrated `core` SHALL verify via `podman exec` the timezone, directory ownership and mode, bounded 15-second `/proc/[0-9]*` UID `1001` checks across all seven application daemons (not BusyBox `ps -eo uid`), UNIX socket access as `surf`, absent `wlrctl` and `gst-launch-1.0`, and baked `pxy-config.json` defaults defined in [/openspec/specs/container-runtime/spec.md](/openspec/specs/container-runtime/spec.md) and [/doc/engineering/11_CONTAINER.md#supervision-and-privileges](/doc/engineering/11_CONTAINER.md#supervision-and-privileges) (C-02, T-02). It SHALL confirm `/etc/s6-overlay/s6-rc.d/user-init/up` and `/etc/s6-overlay/s6-rc.d/pxy/run` contain `pipeline -w `, extract the `execlineb` path by stripping `#!` and taking the first token (dropping `-P`), and execute `<execlineb> -P -c 'pipeline -w { awk "{ print \"[probe] \" \$0; fflush() }" } fdmove -c 2 1 sh -c "echo failing; exit 9"'` verifying exit code `9` and output containing `[probe] failing`. Both orchestrated and `--no-orchestrate` `core` SHALL verify [/doc/engineering/04_API.md#access](/doc/engineering/04_API.md#access) and [/doc/engineering/07_AUTH.md#authentication](/doc/engineering/07_AUTH.md#authentication) (public `GET /health` `200`, unauthenticated and invalid Bearer `GET /v1/browsers` `401`, valid Bearer `200`, unauthenticated `:connect` `401`, authenticated CDP `Browser.getVersion`, authenticated VNC binary `RFB` handshake), and run a headless CDP `noVNC` smoke test loading `/vnc?id=test-core` with the `surf_token` cookie per [/openspec/specs/cockpit-ui/spec.md](/openspec/specs/cockpit-ui/spec.md), asserting `window.RFB`, `#log` text containing `"connected successfully"`, a non-empty `#vnc-target canvas`, zero HTTP `>= 400` responses, zero non-canceled load failures, and zero JS or console errors. After all `core` HTTP, WebSocket, and `noVNC` checks finish, orchestrated `core` SHALL inspect `podman logs surf-cit-test` and assert `[pxy]` `level=INFO` output, zero `[pxy]` `level=DEBUG` lines, presence of `token=REDACTED`, and zero verbatim secret leakage (C-09).

#### Scenario: Image metadata, user-init and runtime assertions pass

- **WHEN** orchestrated `core` inspects the image, runs the ephemeral `user-init/up` check with `/run/s6/container_environment` created first, and inspects the running Container booted with `TZ=America/New_York`
- **THEN** image metadata, non-recursive absolute `SURF_PROFILES_DIR` ownership, relative-path skip, timezone link, directory ownership and mode, all seven UID `1001` daemons, socket access as `surf`, `execlineb -P -c` exit code `9` with `[probe] failing`, absent unused tools, and baked `pxy-config.json` defaults all pass

#### Scenario: Auth, CDP, VNC and headless noVNC smoke checks pass

- **WHEN** `core` probes `/health`, `/v1/browsers`, `:connect`, `:vnc`, and loads `/vnc?id=test-core` through a headless CDP Session with the `surf_token` cookie
- **THEN** auth enforcement and protocol handshakes pass, `noVNC` renders a non-empty `<canvas>` with `"connected successfully"`, and zero HTTP `>= 400` responses, non-canceled load failures, or console/JS errors occur

#### Scenario: Post-request container logs confirm INFO defaults and token redaction

- **WHEN** orchestrated `core` inspects `podman logs surf-cit-test` after all `core` HTTP, WebSocket, and `noVNC` requests finish
- **THEN** logs include `[pxy]` `level=INFO` and `token=REDACTED`, contain no `[pxy]` `level=DEBUG` lines, and never contain the configured secret verbatim

### Requirement: Container-wide PROXY_URL and per-request proxy_server routing verification

Orchestrated `proxy` SHALL boot the Container with `SURF_SECRET` and `PROXY_URL` targeting the default mock proxy and verify all six s6 proxy env files defined in [/doc/engineering/11_CONTAINER.md#environment-and-proxy](/doc/engineering/11_CONTAINER.md#environment-and-proxy) match that URL (C-08, T-03). `proxy` SHALL run two mock HTTP proxies (default and override) recording every intercepted request in a mutex-protected slice alongside a non-blocking notify channel, with bounded `Shutdown` timeouts falling back to `Close()`. It SHALL close the default routing Session WebSocket before starting the override routing Session, and wait a 500 ms settle window after the override proxy matches before asserting the default proxy slice did not record the override target.

#### Scenario: Container-wide PROXY_URL populates six env files and routes without ?proxy_server=

- **WHEN** orchestrated `proxy` inspects `/run/s6/container_environment`, opens a Session omitting `proxy_server`, and navigates to the first RFC 5737 test IP
- **THEN** all six proxy env files equal `PROXY_URL` and the default mock proxy records the request within 15 seconds

#### Scenario: Explicit ?proxy_server= overrides container-wide PROXY_URL

- **WHEN** `proxy` closes the default routing Session, opens a second Session with explicit `?proxy_server=` targeting the override mock proxy, and navigates to the second RFC 5737 test IP
- **THEN** the override mock proxy records that request within 15 seconds and the default mock proxy slice still contains no match after a 500 ms settle window

### Requirement: Automated GitHub Actions check workflow and actionlint

`flake.nix` SHALL include `actionlint` in `devShells.default`, and root `justfile` `check` SHALL run `actionlint`. `.github/workflows/ci.yml` SHALL trigger on `pull_request` and `push` to `main`, declare read-only `contents` permission, cancel superseded runs on the same ref via `concurrency`, install Nix on `ubuntu-latest` matching `.github/workflows/release.yml`, and run `nix develop -c just check`, per [/doc/engineering/09_DELIVERY.md#checks](/doc/engineering/09_DELIVERY.md#checks), [D-0016](/doc/decisions/0016-repository-tooling-and-commits.md), and [D-0017](/doc/decisions/0017-podman-container-integration-tests.md) (T-04, EP-04).

#### Scenario: Pull requests and main pushes run just check with actionlint

- **WHEN** a pull request opens or updates, or a commit pushes to `main`
- **THEN** `.github/workflows/ci.yml` runs `nix develop -c just check` (including `actionlint` over `.github/workflows/*.yml`) with read-only `contents` permission and cancels superseded runs on the same ref
