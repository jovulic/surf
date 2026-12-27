## ADDED Requirements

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
