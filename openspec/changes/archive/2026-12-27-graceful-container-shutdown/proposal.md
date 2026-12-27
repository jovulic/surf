## Why

Pressing `Ctrl+C` under `just run` or sending `SIGTERM` via `podman stop` fails to stop Surf cleanly for two reasons (C-02, [D-0002](/doc/decisions/0002-cage-wayland-compositor.md), [D-0006](/doc/decisions/0006-s6-overlay-supervision.md), [D-0017](/doc/decisions/0017-podman-container-integration-tests.md)). First, `flake.nix` (`apps.default`) and `README.md` invoke `podman run --rm -it`, which routes `Ctrl+C` as PTY byte `0x03` into stdin instead of forwarding `SIGINT` to `/init`. Second, even when `SIGINT` or `SIGTERM` reaches `/init`, `cage` blocks waiting on its dummy `sleep infinity` child during `s6-rc` shutdown because `s6-supervise` signals only `cage`'s PID, so shutdown hangs until `SIGKILL`.

## What Changes

- Wrap `cage -d -m last -- sleep infinity` in `img/modules/cage.nix` under a `surf`-user `bash` wrapper that traps `TERM` and `INT`, forwards `SIGTERM` to its process group (`kill -TERM 0`), exits `0` on intentional shutdown, and cleans up children while preserving `cage`'s exit status on unexpected failure.
- Drop `-it` from foreground `podman run` in `flake.nix` (`apps.default`) and `README.md` (keeping `-it` on `apps.shell`).
- Add `SIGINT` and `SIGTERM` graceful-shutdown assertions (`<= 5` seconds, `service cage successfully stopped`, no `SIGKILL` fallback) in `tst/main_runtime.go` and `tst/main.go`.
- Update `/doc/engineering/11_CONTAINER.md#display-and-capture` and `/doc/engineering/08_SOURCE.md#testing`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `container-runtime`: Add graceful `SIGINT` and `SIGTERM` shutdown requirement for `cage` and the `s6-overlay` supervision tree.

## Impact

- Container and CLI files `img/modules/cage.nix`, `flake.nix`, and `README.md`.
- Integration harness files `tst/main.go` and `tst/main_runtime.go`.
- Documents `/doc/engineering/11_CONTAINER.md` and `/doc/engineering/08_SOURCE.md`.
