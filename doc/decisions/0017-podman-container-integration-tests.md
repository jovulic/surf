# D-0017 Podman container integration tests

**Status:** DECIDED
**Area:** SOURCE, DELIVERY

## Context

Unit tests in `pxy/` verify proxy logic and local Chromium launches, but they cannot prove that the packaged OCI container image boots under `s6-overlay`, serves CDP and VNC over port `8080` and routes outbound requests through an Upstream Proxy (C-01, C-08, T-03).

## Decision

- Verify built container images end to end using the Go integration harness in `tst/`, which builds the Nix image derivation, loads it into Podman and exercises live CDP, VNC and proxy routing, as described in [SOURCE](../engineering/08_SOURCE.md) and [DELIVERY](../engineering/09_DELIVERY.md).

## Code to change

- Add a test case in `tst/main_proxy.go` that verifies container-wide `PROXY_URL` routing without passing `?proxy_server=`.
- Verify `TZ` (`/etc/localtime`) and the six proxy env files in `/run/s6/container_environment`.
- Verify `/home/surf/.config/surf/profiles` (`1001:1001`), `/run/user/surf` (`1001:1001`, `0700`), UID `1001` across all seven application daemons, and `/run/dbus/system_bus_socket`, `/run/user/surf/bus` and `/run/user/surf/wayland-0` socket accessibility as `surf`.
- Verify `execline` `pipeline -w` non-zero exit preservation, `podman image inspect` metadata (`8080/tcp`, `/run` excluded from `Volumes`, `GST_PLUGIN_SYSTEM_PATH_1_0` absent, `HEALTHCHECK`, `amd64`), absent `wlrctl` and `gst-launch-1.0`, `INFO` default logs and `GET /health` HTTP `200`.
- Verify Container `user-init` creates and owns an absolute `SURF_PROFILES_DIR` as `1001:1001` non-recursively and skips relative paths.
- Pass `SURF_SECRET` into the test container once [D-0009](0009-runtime-config-and-auth.md) is implemented, and add a CI workflow job running `nix develop -c just check`.

## Why

- Building and running the real Nix image inside Podman catches supervision, permission, networking and protocol bugs that unit tests miss.

## Consequences

- Running `just cit` requires Podman and takes longer than unit tests because it builds and boots the container image.
