## ADDED Requirements

### Requirement: Single-build CIT orchestration with authentication and health readiness

`tst` SHALL expose `core`, `proxy` and `all` subcommands, with `tst/justfile` `test suite="all"` invoking `go run . all` so `just cit` builds `..#img-chrome` and loads it into Podman once across both suites while keeping `core` and `proxy` runnable standalone (including `--no-orchestrate` on `core` and `proxy`). Orchestrated runs SHALL pass `-e SURF_SECRET=sk_secret`, force-remove any stale `surf-cit-test` Container (`podman rm -f`) before launch and during deferred cleanup, return errors from suite runners instead of calling `log.Fatalf` before cleanup executes, poll `GET http://localhost:8080/health` for HTTP `200` rather than `HEAD /`, and capture `podman logs surf-cit-test` before Container cleanup if readiness times out, per [D-0017](/doc/decisions/0017-podman-container-integration-tests.md) (C-01, C-09).

#### Scenario: just cit builds and loads the OCI image once across suites

- **WHEN** a contributor runs `just cit` (or `go run . all`)
- **THEN** `tst` builds `..#img-chrome` and runs `podman load` once, runs the `core` suite and then the `proxy` suite against fresh Containers booted from that loaded image tag with `SURF_SECRET=sk_secret`, waits for `GET /health` HTTP `200` on each, and removes each `surf-cit-test` Container via `podman rm -f` when the suite finishes or fails

#### Scenario: Failed readiness captures container logs before cleanup

- **WHEN** a started `surf-cit-test` Container does not return HTTP `200` from `GET http://localhost:8080/health` within 30 seconds
- **THEN** `tst` reads `podman logs surf-cit-test`, includes those logs in the returned error, and then removes the Container via `podman rm -f`

#### Scenario: --no-orchestrate runs endpoint checks without Podman

- **WHEN** a contributor runs `go run . core --no-orchestrate` or `go run . proxy --no-orchestrate` against an already running Gateway on `localhost:8080`
- **THEN** `tst` skips `nix build`, `podman load`, `podman run`, image inspection, `user-init`, `podman exec`, and `podman logs` checks, and executes only the HTTP, WebSocket, and proxy routing assertions

### Requirement: OCI image metadata, runtime supervision, user-init and auth verification

Orchestrated `core` SHALL verify `podman image inspect <imageTag>` metadata where `Architecture` equals `"amd64"`, `Config.ExposedPorts` contains only `"8080/tcp"`, `Config.Volumes` omits `"/run"`, `Config.Env` omits `GST_PLUGIN_SYSTEM_PATH_1_0`, and `Healthcheck.Test` (reading top-level `Healthcheck` with `Config.Healthcheck` fallback) polls `http://localhost:8080/health` (C-01, C-11, T-02). Orchestrated `core` SHALL run an ephemeral `podman run --rm --entrypoint /bin/sh <imageTag>` check invoking `/etc/s6-overlay/s6-rc.d/user-init/up` with `/run/s6/container_environment/SURF_PROFILES_DIR` to verify non-recursive ownership on existing and new absolute directories and skipping of relative paths ([D-0009](/doc/decisions/0009-runtime-config-and-auth.md), [D-0017](/doc/decisions/0017-podman-container-integration-tests.md)). Against the running `core` Container launched with `SURF_SECRET=sk_secret` and `TZ=America/New_York`, orchestrated `core` SHALL verify via `podman exec` and `podman logs` that `/etc/localtime` links to `/usr/share/zoneinfo/America/New_York` and resolves to an existing file, `/home/surf/.config/surf/profiles` is owned by `1001:1001`, `/run/user/surf` is owned by `1001:1001` with mode `700`, bounded polling (up to 15 seconds) of `/proc/[0-9]*` (`status`, `comm`, `cmdline`, not BusyBox `ps -eo uid`) finds all seven application daemons (`dbus-daemon` with `dbus-session.conf`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc`, `pxy`) running with real and effective UID `1001` (C-02), `/run/dbus/system_bus_socket`, `/run/user/surf/bus` and `/run/user/surf/wayland-0` exist as UNIX domain sockets (`-S`) readable and writable (`-r`, `-w`) as user `surf` via `s6-setuidgid surf`, baked wrappers `/etc/s6-overlay/s6-rc.d/user-init/up` and `/etc/s6-overlay/s6-rc.d/pxy/run` contain `pipeline -w `, running the wrapper's `execlineb` binary with `pipeline -w { awk ... } fdmove -c 2 1 sh -c "echo failing; exit 9"` returns exit code `9` with prefixed output, `wlrctl` and `gst-launch-1.0` are absent from `PATH`, the baked `pxy-config.json` parsed from `pxy`'s `/proc/<pid>/cmdline` sets `log.level` to `"INFO"` and omits any `"desktop"` key, and `podman logs` contains `[pxy]` `level=INFO` output, no `[pxy]` `level=DEBUG` output, and never prints `sk_secret` verbatim (C-09, T-02). Both orchestrated and `--no-orchestrate` `core` SHALL verify that unauthenticated `GET /health` returns HTTP `200`, unauthenticated `GET /v1/browsers` returns HTTP `401`, an invalid Bearer token returns HTTP `401`, valid `Authorization: Bearer sk_secret` returns HTTP `200`, unauthenticated WebSocket dial to `/v1/browsers/test-core:connect` fails with HTTP `401`, authenticated CDP `:connect` completes `Browser.getVersion`, and authenticated VNC `:vnc` receives a binary `RFB` handshake header (C-01, C-09).

#### Scenario: Image metadata and user-init SURF_PROFILES_DIR checks pass

- **WHEN** orchestrated `core` inspects the loaded image and executes `user-init/up` inside an ephemeral Container
- **THEN** `Architecture` is `"amd64"`, `Config.ExposedPorts` has only `"8080/tcp"`, `Config.Volumes` omits `"/run"`, `Config.Env` omits `GST_PLUGIN_SYSTEM_PATH_1_0`, `Healthcheck.Test` polls `http://localhost:8080/health`, an existing root-owned absolute `SURF_PROFILES_DIR` becomes `1001:1001` while a pre-existing root-owned nested file stays `0:0`, a non-existent absolute directory is created as `1001:1001`, and a relative path exits `0` without creating the directory

#### Scenario: Container supervision, privileges, sockets, execline and log defaults pass

- **WHEN** orchestrated `core` inspects the running Container booted with `SURF_SECRET=sk_secret` and `TZ=America/New_York`
- **THEN** `/etc/localtime` links to `/usr/share/zoneinfo/America/New_York`, `/home/surf/.config/surf/profiles` is `1001:1001`, `/run/user/surf` is `1001:1001` mode `700`, all seven application daemons report real and effective UID `1001` in `/proc`, all three sockets are accessible (`-S`, `-r`, `-w`) as `surf`, baked wrappers contain `pipeline -w ` and `execlineb` preserves exit code `9` with prefixed output, `wlrctl` and `gst-launch-1.0` are absent from `PATH`, baked `pxy-config.json` has `log.level == "INFO"` and no `"desktop"` key, and `podman logs` contains `[pxy]` `level=INFO` with no `level=DEBUG` and no verbatim `sk_secret`

#### Scenario: Gateway enforces SURF_SECRET while keeping /health public

- **WHEN** `core` probes `/health`, `/v1/browsers`, `:connect`, and `:vnc` on `http://localhost:8080`
- **THEN** unauthenticated `GET /health` returns `200`, unauthenticated and invalid-token `GET /v1/browsers` return `401`, valid `Authorization: Bearer sk_secret` returns `200`, unauthenticated `:connect` dial fails with HTTP `401`, authenticated `:connect` returns a `Browser.getVersion` result, and authenticated `:vnc` returns a binary frame starting with `RFB`

### Requirement: Container-wide PROXY_URL and per-request proxy_server routing verification

Orchestrated `proxy` SHALL start the Container with `SURF_SECRET=sk_secret`, `PROXY_URL=http://host.containers.internal:48081` and `--add-host host.containers.internal:host-gateway`, and verify all six files in `/run/s6/container_environment/{HTTP_PROXY,HTTPS_PROXY,ALL_PROXY,http_proxy,https_proxy,all_proxy}` exist with exact content `http://host.containers.internal:48081` (C-08, T-03). `proxy` SHALL run two mock HTTP proxies on `0.0.0.0:48081` (default) and `0.0.0.0:48082` (override) using non-blocking buffered channels to test container-wide `PROXY_URL` routing without `?proxy_server=` and explicit `?proxy_server=` override against distinct Session IDs and RFC 5737 test IPs.

#### Scenario: Container-wide PROXY_URL populates six s6 env files and routes without ?proxy_server=

- **WHEN** orchestrated `proxy` inspects `/run/s6/container_environment`, dials `ws://localhost:8080/v1/browsers/test-proxy-default:connect?token=sk_secret` without `proxy_server`, and sends `Target.createTarget` for `http://192.0.2.1`
- **THEN** all six proxy env files equal `http://host.containers.internal:48081` and the mock proxy on `:48081` intercepts a request matching `192.0.2.1` within 15 seconds

#### Scenario: Explicit ?proxy_server= overrides container-wide PROXY_URL

- **WHEN** `proxy` dials `ws://localhost:8080/v1/browsers/test-proxy-override:connect?token=sk_secret&proxy_server=http%3A%2F%2Fhost.containers.internal%3A48082` and sends `Target.createTarget` for `http://192.0.2.2`
- **THEN** the mock proxy on `:48082` intercepts a request matching `192.0.2.2` within 15 seconds and the mock proxy on `:48081` does not receive `192.0.2.2`

### Requirement: Automated GitHub Actions check and test workflow

`.github/workflows/ci.yml` SHALL trigger on `pull_request` and `push` to `main`, declare `permissions` with `contents: read`, cancel superseded runs on the same ref via `concurrency`, run on `ubuntu-latest` with `actions/checkout@v4` and `cachix/install-nix-action@v31` (`github_access_token: ${{ secrets.GITHUB_TOKEN }}`), and run `nix develop -c just check` and `nix develop -c just test`, matching [/doc/engineering/09_DELIVERY.md#checks](/doc/engineering/09_DELIVERY.md#checks) and [D-0017](/doc/decisions/0017-podman-container-integration-tests.md) (T-04, EP-04).

#### Scenario: Pull requests and main pushes execute check and test through the Nix dev shell

- **WHEN** a pull request is opened or updated, or a commit is pushed to `main`
- **THEN** GitHub Actions runs `.github/workflows/ci.yml` with read-only `contents` permission, installs Nix, executes `nix develop -c just check` and `nix develop -c just test`, and cancels superseded runs on the same ref
