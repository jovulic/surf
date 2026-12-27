## Context

Live probes on `localhost/surf:0.1.0-3ae22e4-dirty-chrome` confirmed two bugs preventing clean shutdown. First, `flake.nix` (`apps.default`) and `README.md` pass `-it`, placing the host terminal in raw mode so `Ctrl+C` becomes byte `0x03` on stdin instead of `SIGINT` to `/init`. Second, when `SIGINT` or `SIGTERM` does reach `/init`, `s6-rc -bda change` stops `pxy`, `pipewire-pulse`, `capture`, `wireplumber`, and `pipewire` in under a second, then hangs indefinitely on `service cage: stopping` because `cage 0.3.0` blocks in `waitpid` on `sleep infinity` while `s6-supervise` signals only `cage`'s PID.

## Goals / Non-Goals

**Goals:**

- Ensure `Ctrl+C` under `just run` and `podman stop -t 5` both shut the Container down cleanly within 5 seconds without `SIGKILL`.
- Preserve `cage`'s non-zero exit status if `cage` exits unexpectedly, and avoid leaving `sleep infinity` orphaned.
- Verify both `SIGINT` and `SIGTERM` shutdown in `tst/` without adding extra Container boots.

**Non-Goals:**

- Dropping `-it` from `just shell` (`apps.shell` runs interactive `/bin/sh` and requires a TTY).
- Changing `s6-overlay` shutdown scripts or adding new runtime dependencies.

## Decisions

1. **`bash` process-group signal wrapper in `img/modules/cage.nix`.** Replace `exec s6-setuidgid surf cage -d -m last -- sleep infinity` with `exec s6-setuidgid surf bash -c '...'` launching `cage -d -m last -- sleep infinity &` and trapping `TERM` and `INT`. Because `s6-supervise` runs `./run` in its own session, `bash` leads the process group, so `kill -TERM 0` signals both `cage` and `sleep infinity`. Because the wrapper runs as UID `1001`, it cannot signal `root`'s `awk` log prefixer (which exits on pipe EOF after `cage` and `bash` finish). A `stopping` flag distinguishes intentional shutdown (`exit 0`) from unexpected `cage` exit (signals remaining children in the group and propagates `$status`).
2. **Drop `-it` from `flake.nix` (`apps.default`) and `README.md`.** Without `-t`, Podman keeps `--sig-proxy=true` active and forwards `SIGINT` from `Ctrl+C` straight to container PID 1. `just 1.51.0` waits for `podman` to exit before returning `130`. `apps.shell` keeps `-it` for interactive debugging.
3. **Reuse `core` and `proxy` Containers in `tst/` for shutdown assertions.** Run `testGracefulSIGINTShutdown` (`podman kill --signal INT` + 5-second `podman wait` + log check for `service cage successfully stopped`) at the end of `runOrchestratedCore`, and `testGracefulSIGTERMShutdown` (`podman stop -t 5` + no `SIGKILL` warning + not running + log check) at the end of `runOrchestratedProxy`.

## Risks / Trade-offs

- **No stdin TTY on `just run` →** `just run` is a headless daemon server whose output streams to stdout/stderr, so no interactive TTY is needed. Operators wanting a shell still use `just shell`.
- **`bash` subshell overhead in `cage` →** Negligible (one extra tiny `bash` parent waiting on `cage_pid`), and `bash` is already inside the image from `s6/service.nix`.
- **`cage` process name check in `tst/` →** `cage` still runs as `.cage-wrapped` under UID `1001`, so `testDaemonsUID` continues matching it unchanged.

## Migration Plan

Rebuild the image via `just run` or `just cit`. No configuration or volume changes are required.
