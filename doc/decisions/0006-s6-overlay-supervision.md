# D-0006 s6-overlay supervision

**Status:** DECIDED
**Area:** CONTAINER, OPERATIONS

## Context

The Container runs several cooperating daemons alongside the Gateway, including D-Bus, Cage, PipeWire, WirePlumber and optionally `wayvnc`. They must start in dependency order, reap zombie browser child processes and shut down cleanly on container signals without systemd or host root (C-02, T-03).

## Decision

- Supervise container initialization oneshots and long-running services with `s6-overlay`, as described in [CONTAINER](../engineering/11_CONTAINER.md) and [OPERATIONS](../engineering/10_OPERATIONS.md).

## Why

- `s6-overlay` handles ordered oneshot dependencies, longrun restart supervision, signal forwarding and zombie reaping with a small C footprint.

## Options considered

- `systemd`. Deselected because it requires cgroup mounts and root capabilities that break unprivileged containers.
- `tini` or `dumb-init`. Deselected because they only handle PID 1 forwarding and reaping without dependency ordering or multi-service supervision.
- `supervisord`. Deselected because it requires a Python runtime and handles sub-reaping and memory overhead less cleanly than `s6-overlay`.

## Consequences

- Each Container subsystem provides modular Nix definitions for oneshot preparation scripts and persistent daemon services.
- Log lines from each supervised service are prefixed with the service name on container stdout.
