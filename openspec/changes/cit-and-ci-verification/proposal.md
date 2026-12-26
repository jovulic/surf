## Why

`tst/` currently verifies only unauthenticated CDP and per-request `?proxy_server=` VNC and proxy tunnels, leaving the image metadata, supervision, privilege, auth, `TZ`, `SURF_PROFILES_DIR`, and default `PROXY_URL` guarantees unverified, while GitHub Actions has no pull-request check workflow ([D-0017](/doc/decisions/0017-podman-container-integration-tests.md), C-01, C-02, C-08, C-09, C-11, T-02, T-03, T-04, EP-04). Expanding `tst/` and adding `.github/workflows/ci.yml` closes those remaining verification gaps for the v1 release.

## What Changes

- Refactor `tst/orchestrate.go`, `tst/main.go`, and `tst/justfile` to build and load the Nix OCI image once across suites (`go run . all`), pass `SURF_SECRET=sk_secret` (and `TZ=America/New_York` in `core`), poll `GET /health` (`200`) instead of `HEAD /`, return errors from test runners so deferred `podman rm -f` cleanup always executes, and capture `podman logs` before removing the Container on readiness failure.
- Add `tst/main_runtime.go` and expand `tst/main_core.go` to verify `podman image inspect` metadata, ephemeral `user-init` `SURF_PROFILES_DIR` behavior, `TZ` `/etc/localtime`, `/home/surf/.config/surf/profiles` and `/run/user/surf` ownership and mode, UID `1001` across all seven application daemons, socket accessibility as `surf`, `execline` `pipeline -w` non-zero exit preservation, absent `wlrctl` and `gst-launch-1.0`, baked `pxy-config.json` (`INFO` log level, no `desktop` stanza), `INFO` default logs without secret leakage, and `SURF_SECRET` auth enforcement alongside public `GET /health`.
- Expand `tst/main_proxy.go` to verify all six proxy env files in `/run/s6/container_environment`, test container-wide `PROXY_URL` routing without `?proxy_server=`, and test explicit `?proxy_server=` override against a second mock proxy.
- Add `.github/workflows/ci.yml` running `nix develop -c just check` and `nix develop -c just test` on pull requests and pushes to `main`.
- Update `/doc/engineering/08_SOURCE.md` and `/doc/engineering/09_DELIVERY.md`, and remove `## Code to change` from `/doc/decisions/0017-podman-container-integration-tests.md`.

## Capabilities

### New Capabilities

- `cit-and-ci`: Container integration test coverage in `tst/` and automated GitHub Actions verification in `.github/workflows/ci.yml`.

### Modified Capabilities

None.

## Impact

- Harness and CI files `tst/main.go`, `tst/orchestrate.go`, `tst/main_core.go`, `tst/main_runtime.go`, `tst/main_proxy.go`, `tst/justfile`, and `.github/workflows/ci.yml`.
- Documents `/doc/engineering/08_SOURCE.md`, `/doc/engineering/09_DELIVERY.md`, and `/doc/decisions/0017-podman-container-integration-tests.md`.
- No runtime behavior changes in `pxy/`, `img/`, or `bws/`.
