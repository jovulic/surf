## Why

`tst/` currently boots the Container without `SURF_SECRET` and verifies only CDP, VNC, and per-request `?proxy_server=` proxy routing, leaving the image metadata, supervision, privilege, auth, `TZ`, `SURF_PROFILES_DIR`, default `PROXY_URL`, and browser-side `noVNC` checks unverified, while GitHub Actions has no pull-request check workflow ([D-0016](/doc/decisions/0016-repository-tooling-and-commits.md), [D-0017](/doc/decisions/0017-podman-container-integration-tests.md), C-01, C-02, C-08, C-09, C-11, T-02, T-03, T-04, EP-04). Expanding `tst/` and adding a lightweight `.github/workflows/ci.yml` closes those remaining v1 verification gaps.

## What Changes

- Refactor `tst/orchestrate.go`, `tst/main.go`, and `tst/justfile` to build and load the Nix OCI image once across suites (`go run . all`), pass `SURF_SECRET=sk_secret` (and `TZ=America/New_York` in `core`), omit `--rm` so crash logs survive early exit, fail fast when the Container stops running, poll `GET /health` (`200`) instead of `HEAD /`, handle `SIGINT`/`SIGTERM`, scope deferred `podman rm -f` cleanup per suite, and return errors from test runners.
- Add `tst/main_runtime.go` and expand `tst/main_core.go` to verify `podman image inspect` metadata, ephemeral `user-init` `SURF_PROFILES_DIR` behavior, `TZ` `/etc/localtime`, directory ownership and mode, UID `1001` across all seven application daemons via `/proc`, socket accessibility as `surf`, `execline` `pipeline -w` non-zero exit preservation, absent `wlrctl` and `gst-launch-1.0`, baked `pxy-config.json`, `SURF_SECRET` auth enforcement alongside public `GET /health`, a headless CDP `noVNC` smoke test loading `/vnc?id=test-core`, and post-request `podman logs` checks confirming `INFO`-only logging, `token=REDACTED`, and zero verbatim secret leakage.
- Expand `tst/main_proxy.go` to verify all six proxy env files in `/run/s6/container_environment`, test container-wide `PROXY_URL` routing without `?proxy_server=`, and test explicit `?proxy_server=` override against a second mock proxy with mutex-protected hit slices, sequential Session cleanup, a 500 ms negative-check settle window, and bounded `Shutdown` timeouts.
- Add `pkgs.actionlint` to `flake.nix` and `actionlint` to root `justfile` `check:`, and add `.github/workflows/ci.yml` running `nix develop -c just check` on pull requests and pushes to `main`.
- Update `/doc/engineering/08_SOURCE.md`, `/doc/engineering/09_DELIVERY.md`, `/doc/decisions/0016-repository-tooling-and-commits.md`, and `/doc/decisions/0017-podman-container-integration-tests.md` (recording `.github/workflows/ci.yml` scope and rationale and removing `## Code to change`).

## Capabilities

### New Capabilities

- `cit-and-ci`: Container integration test coverage in `tst/` and automated GitHub Actions verification in `.github/workflows/ci.yml` (archived with `--skip-specs` per `/openspec/config.yaml`).

### Modified Capabilities

None.

## Impact

- Harness, flake, and CI files `tst/main.go`, `tst/orchestrate.go`, `tst/main_core.go`, `tst/main_runtime.go`, `tst/main_proxy.go`, `tst/justfile`, `flake.nix`, `justfile`, and `.github/workflows/ci.yml`.
- Documents `/doc/engineering/08_SOURCE.md`, `/doc/engineering/09_DELIVERY.md`, `/doc/decisions/0016-repository-tooling-and-commits.md`, and `/doc/decisions/0017-podman-container-integration-tests.md`.
- No runtime behavior changes in `pxy/`, `img/`, or `bws/`.
