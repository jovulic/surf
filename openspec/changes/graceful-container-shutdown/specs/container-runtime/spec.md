## ADDED Requirements

### Requirement: Graceful container shutdown on SIGINT and SIGTERM

The Container SHALL shut down cleanly within 5 seconds when PID 1 (`/init`) receives `SIGINT` or `SIGTERM` without falling back to `SIGKILL`, per [/doc/engineering/11_CONTAINER.md#display-and-capture](/doc/engineering/11_CONTAINER.md#display-and-capture) and [D-0002](/doc/decisions/0002-cage-wayland-compositor.md) (C-02). The `cage` service SHALL run under `surf` with a signal-forwarding wrapper that sends `SIGTERM` to its process group (including its dummy `sleep infinity` child) on `SIGTERM` or `SIGINT`, exits cleanly when stopped by signal, and preserves `cage`'s non-zero exit status if `cage` terminates unexpectedly. Foreground `just run` and README `podman run` commands SHALL omit `-it` so `Ctrl+C` forwards `SIGINT` to `/init` rather than sending byte `0x03` to stdin.

#### Scenario: Container exits cleanly on SIGTERM without SIGKILL

- **WHEN** a running Container receives `SIGTERM` (for example via `podman stop -t 5`)
- **THEN** `s6-rc` stops `pxy`, `pipewire`, `capture`, `cage`, and `dbus` cleanly (logging `service cage successfully stopped`) and the Container exits within 5 seconds without requiring `SIGKILL`

#### Scenario: Container exits cleanly on SIGINT

- **WHEN** a running Container receives `SIGINT` (for example via `Ctrl+C` on foreground `podman run --rm` without `-t`)
- **THEN** `s6-overlay` runs `rc.shutdown`, `cage` terminates alongside its dummy child, and the Container exits cleanly within 5 seconds
