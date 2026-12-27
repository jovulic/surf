This file describes the Container runtime mechanism built from `img/` and `bws/`. It covers process supervision, privilege dropping, display and audio services, fonts, runtime environment and the browser package.

## At a glance

The Container runs authentic Linux desktop services beneath the Gateway so stock `ungoogled-chromium` passes native OS probes without root host access (C-02, C-08, C-10, T-01, T-03, EP-01, EP-05). This diagram shows the `s6-overlay` startup dependency graph.

```mermaid
flowchart LR
  Init["s6 init oneshots"] --> DBus["dbus"]
  Init --> TZ["timezone and proxy"]
  TZ --> DBus
  DBus --> Cage["cage (Wayland)"]
  TZ --> Cage
  Cage --> PipeWire["pipewire, wireplumber and pipewire-pulse"]
  Cage --> Capture["capture (wayvnc :5900)"]
  Cage --> Pxy["pxy (Gateway :8080)"]
```

Each Nix module under `img/modules/` and `bws/` contributes one isolated piece of the image.

| Module | Role |
| --- | --- |
| `s6/` | Installs `s6-overlay` and defines reusable oneshot and longrun builders |
| `user.nix` | Creates the unprivileged `surf:surf` user (`1001:1001`), home and XDG runtime dir |
| `timezone.nix` | Links `/etc/localtime` from `TZ` and provides `tzdata` |
| `proxy.nix` | Propagates `PROXY_URL` into upper and lower case s6 proxy env vars |
| `dbus.nix` | Runs system bus and session bus listening on `$XDG_RUNTIME_DIR/bus` |
| `cage.nix` | Starts headless `cage` Wayland compositor on `wayland-0` |
| `pipewire.nix` | Runs `pipewire`, `wireplumber` and `pipewire-pulse` virtual audio graph |
| `fonts.nix` | Installs `fontconfig`, DejaVu, Noto, Noto emoji and Liberation fonts |
| `capture.nix` | Runs `wayvnc` on `127.0.0.1:5900` attached to `wayland-0` |
| `pxy.nix` | Bundles the Gateway binary, Chromium and default Gateway config |
| `bws/chrome/` | Provides stock `pkgs.ungoogled-chromium` without custom patches |

## Supervision and privileges

`s6-overlay` enters at `/init` as container-namespace UID 0 so it can prepare `/run` and `$XDG_RUNTIME_DIR` permissions before dropping every application daemon (`dbus` session, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy`) to `surf:surf` via `s6-setuidgid` (C-02, [D-0006](../decisions/0006-s6-overlay-supervision.md), [D-0008](../decisions/0008-rootless-container-surf-user.md)). Under rootless Podman or Docker, container UID 0 maps to the unprivileged host user.

## Display and capture

`cage` launches with `WLR_BACKENDS=headless` and `WLR_LIBINPUT_NO_DEVICES=1`, keeping a single kiosk Wayland compositor socket alive for browsers spawned by the Gateway ([D-0002](../decisions/0002-cage-wayland-compositor.md)). It runs under a `surf` signal-forwarding wrapper so `SIGTERM` and `SIGINT` terminate both `cage` and its dummy child for clean `s6-overlay` shutdown. `wayvnc` waits for `wayland-0` and serves RFB on `127.0.0.1:5900` with cursor rendering enabled, giving Desktop View a container-wide stream of that compositor ([D-0005](../decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0011](../decisions/0011-cockpit-and-vnc-scope.md)).

## Audio, bus and fonts

`pipewire`, `wireplumber` and `pipewire-pulse` start after D-Bus and Cage to present an authentic multimedia graph ([D-0004](../decisions/0004-pipewire-audio-subsystem.md)). D-Bus provides a working session bus at `$XDG_RUNTIME_DIR/bus` alongside machine-id initialization ([D-0008](../decisions/0008-rootless-container-surf-user.md)). `fonts.nix` links `fontconfig` rules and DejaVu, Noto, color emoji and Liberation font families into `/usr/share/fonts`.

## Environment and proxy

The `timezone` oneshot updates `/etc/localtime` when `TZ` matches an installed zoneinfo file. The `proxy` oneshot writes `PROXY_URL` into `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY` and their lowercase equivalents in `/run/s6/container_environment`, giving every supervised service portable application-level proxy defaults without routing-table capabilities (C-08).

## Browser package

`bws/chrome/default.nix` exports stock `pkgs.ungoogled-chromium` with no custom C++ patches (C-10, [D-0007](../decisions/0007-stock-ungoogled-chromium.md)). The Container bundles that single binary and passes its name into the Gateway configuration so every Session runs the exact pinned build ([D-0001](../decisions/0001-nix-container-packaging.md)).

## Decisions

These decisions govern the Container environment and browser package.

- [D-0001 Nix container packaging](../decisions/0001-nix-container-packaging.md)
- [D-0002 Cage Wayland compositor](../decisions/0002-cage-wayland-compositor.md)
- [D-0004 PipeWire audio subsystem](../decisions/0004-pipewire-audio-subsystem.md)
- [D-0005 Dual VNC and CDP viewing](../decisions/0005-dual-vnc-and-cdp-viewing.md)
- [D-0006 s6-overlay supervision](../decisions/0006-s6-overlay-supervision.md)
- [D-0007 Stock ungoogled-chromium](../decisions/0007-stock-ungoogled-chromium.md)
- [D-0008 Rootless container and surf user](../decisions/0008-rootless-container-surf-user.md)
- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md)
