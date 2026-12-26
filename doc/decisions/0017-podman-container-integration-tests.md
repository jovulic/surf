# D-0017 Podman container integration tests

**Status:** DECIDED
**Area:** SOURCE, DELIVERY

## Context

Unit tests in `pxy/` verify proxy logic and local Chromium launches, but they cannot prove that the packaged OCI container image boots under `s6-overlay`, serves CDP and VNC over port `8080` and routes outbound requests through an Upstream Proxy (C-01, C-08, T-03).

## Decision

- Verify built container images end to end using the Go integration harness in `tst/`, which builds the Nix image derivation, loads it into Podman and exercises live CDP, VNC and proxy routing, as described in [SOURCE](../engineering/08_SOURCE.md) and [DELIVERY](../engineering/09_DELIVERY.md).

## Code to change

- Stop publishing unused port `9222` in `tst/orchestrate.go`.
- Add a test case in `tst/main_proxy.go` that verifies container-wide `PROXY_URL` routing without passing `?proxy_server=`.
- Pass `SURF_SECRET` into the test container once [D-0009](0009-runtime-config-and-auth.md) is implemented, and add a CI workflow job running `nix develop -c just check`.

## Why

- Building and running the real Nix image inside Podman catches supervision, permission, networking and protocol bugs that unit tests miss.

## Consequences

- Running `just cit` requires Podman and takes longer than unit tests because it builds and boots the container image.
