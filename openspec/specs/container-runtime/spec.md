# container-runtime Specification

## Purpose
TBD - created by archiving change container-runtime-cleanup. Update Purpose after archive.
## Requirements
### Requirement: Dedicated non-root surf runtime user
The Container SHALL define user and group `surf` (`1001:1001`, home `/home/surf`, XDG runtime dir `/run/user/surf`) per [/doc/engineering/11_CONTAINER.md#supervision-and-privileges](/doc/engineering/11_CONTAINER.md#supervision-and-privileges) (`C-02`). Startup initialization SHALL ensure `/home/surf`, `/home/surf/.config/surf/profiles` and `/run/user/surf` exist and are owned by `1001:1001` (non-recursively so large Profile mounts are not walked), and enforce mode `0700` on `/run/user/surf`. Every application service (the session-bus `dbus-daemon`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy`) MUST run as `surf` (`1001`).

#### Scenario: Application services run as surf user
- **WHEN** the Container boots under rootless Podman or Docker with default capabilities
- **THEN** `/home/surf/.config/surf/profiles` is owned by `1001:1001`, `/run/user/surf` is owned by `1001:1001` with mode `0700`, and the session-bus `dbus-daemon`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy` all execute as UID `1001`

#### Scenario: No elevated host privileges required
- **WHEN** the Container starts without `--privileged`, `CAP_SYS_ADMIN` or `/dev/uinput`
- **THEN** all supervised services reach ready state without permission errors

### Requirement: Failure-propagating supervision and ordered OS services
The `s6-overlay` wrappers for oneshots and longruns SHALL propagate the wrapped command's exit status rather than masking failures behind logging pipes. Startup ordering SHALL run `dbus-init`, `user-init`, `proxy-init` and `timezone` before dependent application services (`dbus-session`, `cage`, `pipewire`, `capture`, `pxy`). Dependent services SHALL wait up to 10 seconds for their required sockets and exit non-zero on timeout. Both D-Bus daemons SHALL run with `--nofork --nopidfile --config-file=...` and clear stale sockets before exec. The session bus MUST listen on `/run/user/surf/bus` (matching `DBUS_SESSION_BUS_ADDRESS`), and `cage` MUST expose `/run/user/surf/wayland-0`, per [/doc/engineering/11_CONTAINER.md#audio-bus-and-fonts](/doc/engineering/11_CONTAINER.md#audio-bus-and-fonts) (`C-02`).

#### Scenario: Wrapped oneshot or service failures preserve non-zero exit codes
- **WHEN** a command executed through the `s6` log-prefixing wrapper exits with a non-zero code (for example `9`)
- **THEN** the wrapper exits with that same non-zero code (`9`) rather than `0`

#### Scenario: D-Bus and Wayland sockets are reachable
- **WHEN** the Container finishes `s6-overlay` startup
- **THEN** `/run/dbus/system_bus_socket`, `/run/user/surf/bus` and `/run/user/surf/wayland-0` exist as active UNIX domain sockets accessible to user `surf`

#### Scenario: System font configuration and build-time cache are present
- **WHEN** the Container starts
- **THEN** `/etc/fonts/fonts.conf` references DejaVu, Noto, color emoji, Liberation and `/usr/share/fonts`, each font family sits under a distinct subdirectory of `/usr/share/fonts/` without collisions, and `/var/cache/fontconfig` holds pre-built `.cache-*` files

### Requirement: Single exposed gateway port and lean image config
The Container image SHALL expose only `8080/tcp` and MUST NOT expose `9222/tcp` ([C-01](/doc/product/01_PRODUCT.md#constraints)). Its healthcheck MUST match [/doc/engineering/10_OPERATIONS.md#observability](/doc/engineering/10_OPERATIONS.md#observability), its bundled browser MUST match [/doc/engineering/11_CONTAINER.md#browser-package](/doc/engineering/11_CONTAINER.md#browser-package) (`C-10`), and its target architecture MUST match [/doc/engineering/09_DELIVERY.md](/doc/engineering/09_DELIVERY.md) (`C-11`). The baked default Gateway config SHALL set `log.level` to `INFO`, `log.format` to `TEXT` and `service.bindAddress` to `:8080`, omit unused `desktop` fields, omit `"/run"` from OCI `Volumes` and omit GStreamer runtime packages and `wlrctl` (`T-02`).

#### Scenario: Image metadata exposes only port 8080 without runtime bloat
- **WHEN** an operator inspects the built OCI image configuration
- **THEN** `ExposedPorts` contains only `8080/tcp`, `Volumes` excludes `/run`, `GST_PLUGIN_SYSTEM_PATH_1_0` is absent from `Env`, `Healthcheck` polls `http://localhost:8080/health`, and `Architecture` is `amd64`

#### Scenario: Container passes healthcheck with INFO default logs
- **WHEN** the Container runs with default environment variables
- **THEN** `GET http://localhost:8080/health` returns HTTP `200`, `wlrctl` and `gst-launch-1.0` are absent, Gateway logs default to `INFO`, and the baked `pxy-config.json` contains no `desktop` stanza

### Requirement: Runtime timezone and proxy environment propagation
The Container SHALL apply `TZ` and `PROXY_URL` before application services start, per [/doc/engineering/11_CONTAINER.md#environment-and-proxy](/doc/engineering/11_CONTAINER.md#environment-and-proxy) (`C-08`). When `TZ` matches an installed zoneinfo file, `/etc/localtime` SHALL link to it. When `PROXY_URL` is non-empty, `proxy-init` SHALL atomically write `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `http_proxy`, `https_proxy` and `all_proxy` into `/run/s6/container_environment`.

#### Scenario: TZ and PROXY_URL propagate before application services start
- **WHEN** the Container starts with `TZ=America/New_York` and `PROXY_URL=http://proxy.example:8080`
- **THEN** `/etc/localtime` links to `/usr/share/zoneinfo/America/New_York`, all six proxy files in `/run/s6/container_environment` equal `http://proxy.example:8080`, and dependent services inherit them

### Requirement: Graceful container shutdown on SIGINT and SIGTERM

The Container SHALL shut down cleanly within 5 seconds when PID 1 (`/init`) receives `SIGINT` or `SIGTERM` without falling back to `SIGKILL`, per [/doc/engineering/11_CONTAINER.md#display-and-capture](/doc/engineering/11_CONTAINER.md#display-and-capture) and [D-0002](/doc/decisions/0002-cage-wayland-compositor.md) (C-02). The `cage` service SHALL run under `surf` with a signal-forwarding wrapper that installs its `SIGTERM` and `SIGINT` trap before spawning `cage`, sends `SIGTERM` to its process group (including its dummy `sleep infinity` child) on `SIGTERM` or `SIGINT`, exits `0` when stopped by signal, and terminates remaining children while preserving `cage`'s non-zero exit status if `cage` terminates unexpectedly.

#### Scenario: Container exits cleanly on SIGTERM without SIGKILL

- **WHEN** a running Container receives `SIGTERM` (for example via `podman stop -t 5`)
- **THEN** `s6-rc` stops `pxy`, `pipewire-pulse`, `wireplumber`, `pipewire`, `capture`, `cage`, `dbus-session`, and `dbus` cleanly (logging `service <name> successfully stopped` for each) and the Container exits with a non-`137` status within 5 seconds without requiring `SIGKILL`

#### Scenario: Container exits cleanly on SIGINT

- **WHEN** a running Container receives `SIGINT` (for example via `Ctrl+C` on foreground `podman run --rm` without `-t`)
- **THEN** `s6-overlay` runs `rc.shutdown`, all eight services (`pxy`, `pipewire-pulse`, `wireplumber`, `pipewire`, `capture`, `cage`, `dbus-session`, and `dbus`) stop cleanly, and the Container exits with a non-`137` status within 5 seconds

#### Scenario: Cage wrapper preserves unexpected exit status and cleans up its dummy child

- **WHEN** the `cage` wrapper runs in its own session with a stub `cage` spawning a dummy child that either exits `42` unexpectedly or blocks until its child exits on `SIGTERM` or `SIGINT`
- **THEN** the unexpected exit returns `42` with the dummy child terminated, and direct `SIGTERM` and `SIGINT` signals return `0` with the dummy child terminated

