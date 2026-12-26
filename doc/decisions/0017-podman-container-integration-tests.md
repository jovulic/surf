# D-0017 Podman container integration tests

**Status:** DECIDED
**Area:** SOURCE, DELIVERY

## Context

Unit tests in `pxy/` verify proxy logic and local Chromium launches, but they cannot prove that the packaged OCI container image boots under `s6-overlay`, enforces runtime configuration and authentication, serves CDP, VNC and `noVNC` over port `8080`, or routes outbound requests through an Upstream Proxy (C-01, C-02, C-08, C-09, C-11, T-02, T-03). Pull requests and pushes to `main` also need an automated lightweight verification job running through the Nix dev shell (T-04, EP-04).

## Decision

- Verify built container images end to end using the Go integration harness in `tst/`, which builds and loads the Nix image derivation once across `core` and `proxy` suites in Podman and verifies OCI metadata, `user-init` `SURF_PROFILES_DIR` handling, timezone, non-root UID `1001` supervision, sockets, `execline` exit propagation, absent unused tools, baked defaults, `INFO`-only redacted logs, `SURF_SECRET` authentication, `/health`, CDP, VNC, headless `noVNC` rendering and both container-wide `PROXY_URL` and per-request `?proxy_server=` routing, as described in [SOURCE](../engineering/08_SOURCE.md) and [DELIVERY](../engineering/09_DELIVERY.md).
- Run `.github/workflows/ci.yml` on pull requests and pushes to `main` invoking `nix develop -c just check` (per [D-0016](0016-repository-tooling-and-commits.md)), leaving `just test` and `just cit` as local checks for v1.

## Why

- Building and running the real Nix image inside Podman catches supervision, permission, networking, auth and protocol bugs that unit tests miss.
- Keeping `.github/workflows/ci.yml` to `just check` gives fast pull-request feedback without paying for headless Chromium runs (used by `pxy/internal/browser/manager_test.go`) or Podman image builds on every commit.

## Consequences

- Running `just cit` requires Podman and takes longer than unit tests because it builds and boots the container image.
- Contributors run `just test` and, for container changes, `just cit` locally before merging.
