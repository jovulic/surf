# D-0010 Target x86_64-linux only

**Status:** DECIDED
**Area:** DELIVERY

## Context

Surf's container packaging currently pulls `x86_64` `s6-overlay` archives directly while the flake previously declared four host systems across Linux and Darwin. Supporting additional architectures adds maintenance overhead without serving the immediate release target (C-11, T-02).

## Decision

- Build and publish the Nix flake and OCI container image for `x86_64-linux` only, as described in [DELIVERY](../engineering/09_DELIVERY.md).

## Why

- Keeping one Linux architecture avoids multi-arch `s6-overlay` branching, duplicate CI builds and Darwin evaluation mismatches.

## Options considered

- Dual `x86_64-linux` and `aarch64-linux` container builds. Deselected to keep the initial release simple and focused.

## Consequences

- Hosts running `aarch64-linux` or non-Linux systems cannot build or run the native image without emulation.
