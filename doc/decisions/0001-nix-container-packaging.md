# D-0001 Nix container packaging

**Status:** DECIDED
**Area:** DELIVERY, CONTAINER

## Context

Surf ships a self-contained Linux container image holding desktop services, a browser binary and the Go Gateway. Builds must stay deterministic across developer workstations and CI without relying on mutable upstream package repositories (T-04, EP-04).

## Decision

- Build layered OCI container images with Nix `dockerTools.streamLayeredImage`, as described in [DELIVERY](../engineering/09_DELIVERY.md) and [CONTAINER](../engineering/11_CONTAINER.md).

## Why

- Nix produces reproducible, minimal OCI images directly from declarative expressions with deterministic layer caching and no Docker daemon requirement.
- Unused packages are omitted from the resulting image layers.

## Options considered

- Dockerfile on Debian or Ubuntu. Deselected because imperative package updates drift over time and produce heavier base layers.
- Alpine Linux. Deselected because `musl` libc introduces compatibility and performance problems with Chromium binaries.
- Distroless. Deselected because it lacks the Wayland, D-Bus, PipeWire and supervision stack required by authentic browser probing.

## Consequences

- Every image build depends on pinned `nixpkgs` inputs in `flake.lock`.
- Contributors need Nix to build container images locally.
