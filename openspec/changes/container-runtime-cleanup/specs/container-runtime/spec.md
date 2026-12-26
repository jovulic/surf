## ADDED Requirements

### Requirement: Dedicated non-root surf runtime user
The Container SHALL define a non-root user and group named `surf` with UID `1001`, GID `1001`, home directory `/home/surf` and XDG runtime directory `/run/user/surf`, as described in [/doc/engineering/11_CONTAINER.md#supervision-and-privileges](/doc/engineering/11_CONTAINER.md#supervision-and-privileges) (`C-02`). Startup initialization SHALL ensure `/home/surf`, `/home/surf/.config/surf/profiles` and `/run/user/surf` exist, are owned by `surf:surf` and enforce mode `0700` on `/run/user/surf`. Every application service (`dbus-session`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy`) MUST run as `surf:surf` rather than container UID 0.

#### Scenario: Application services run as surf user
- **WHEN** the Container boots under rootless Podman or Docker with default capabilities
- **THEN** `/home/surf/.config/surf/profiles` and `/run/user/surf` (mode `0700`) are owned by UID/GID `1001:1001`, and `dbus-daemon --session`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy` all execute under user `surf` (`1001`)

#### Scenario: No elevated host privileges required
- **WHEN** the Container starts without `--privileged`, `CAP_SYS_ADMIN` or `/dev/uinput`
- **THEN** all supervised services reach ready state without permission errors

### Requirement: Authentic OS subsystem services
The Container SHALL run real D-Bus system and session buses, a headless `cage` Wayland compositor, PipeWire with WirePlumber and `pipewire-pulse`, and fontconfig with system fonts, as described in [/doc/engineering/11_CONTAINER.md](/doc/engineering/11_CONTAINER.md) (`C-02`). The D-Bus session bus MUST listen on `/run/user/surf/bus`, matching `DBUS_SESSION_BUS_ADDRESS`. The `cage` compositor MUST expose `wayland-0` under `/run/user/surf` using the headless `wlroots` backend with `WLR_LIBINPUT_NO_DEVICES=1`.

#### Scenario: D-Bus session bus and Wayland sockets are reachable
- **WHEN** the Container finishes `s6-overlay` startup
- **THEN** `/run/dbus/system_bus_socket`, `/run/user/surf/bus` and `/run/user/surf/wayland-0` exist as active UNIX domain sockets owned appropriately and accessible to user `surf`

#### Scenario: System font configuration and cache are present
- **WHEN** the Container starts
- **THEN** `/etc/fonts/fonts.conf` resolves to valid fontconfig rules with DejaVu, Noto, color emoji and Liberation fonts installed under `/usr/share/fonts` and a populated font cache

### Requirement: Single exposed gateway port and lean image config
The Container image SHALL expose only `8080/tcp` and MUST NOT expose `9222/tcp` (`C-01`). Its `HEALTHCHECK` SHALL poll `http://localhost:8080/health`. The baked default Gateway configuration in the image SHALL set `log.level` to `INFO`, `log.format` to `TEXT`, `service.bindAddress` to `:8080`, omit unused `desktop` fields and avoid bundling unused GStreamer runtime packages or `wlrctl` (`T-02`). The Container SHALL bundle stock `ungoogled-chromium` with no custom C++ patches (`C-10`) and target `x86_64-linux` only (`C-11`).

#### Scenario: Image metadata exposes only port 8080
- **WHEN** an operator inspects the built OCI image configuration
- **THEN** `ExposedPorts` contains only `8080/tcp`, `GST_PLUGIN_SYSTEM_PATH_1_0` is absent from `Env`, and the architecture is `amd64` (`x86_64-linux`)

#### Scenario: Container passes healthcheck with INFO default logs
- **WHEN** the Container runs with default environment variables
- **THEN** `GET http://localhost:8080/health` returns HTTP `200`, and Gateway startup logs default to `INFO` level with no unused `desktop` config stanza

### Requirement: Runtime timezone and proxy environment propagation
The Container SHALL read `TZ` and `PROXY_URL` during `s6-overlay` initialization and apply them before application services start, as described in [/doc/engineering/11_CONTAINER.md#environment-and-proxy](/doc/engineering/11_CONTAINER.md#environment-and-proxy) (`C-08`). When `TZ` matches an installed zoneinfo file, `/etc/localtime` SHALL link to it. When `PROXY_URL` is non-empty, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `http_proxy`, `https_proxy` and `all_proxy` SHALL be written to `/run/s6/container_environment`.

#### Scenario: TZ and PROXY_URL propagate to supervised services
- **WHEN** the Container starts with `TZ=America/New_York` and `PROXY_URL=http://proxy.example:8080`
- **THEN** `/etc/localtime` links to `/usr/share/zoneinfo/America/New_York` and supervised services inherit all six upper- and lower-case proxy variables set to `http://proxy.example:8080`
