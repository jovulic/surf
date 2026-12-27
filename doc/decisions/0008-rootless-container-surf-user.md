# D-0008 Rootless container and surf user

**Status:** DECIDED
**Area:** CONTAINER

## Context

Surf must run on rootless Linux container hosts without host root, `CAP_SYS_ADMIN` or `/dev/uinput`. Inside the container, application daemons should share a single consistent non-root user and a working D-Bus session bus (C-02, T-03, EP-05).

## Decision

- Initialize `s6-overlay` as container UID 0, drop all application services including `wayvnc` to the dedicated non-root `surf:surf` user, and run a D-Bus session bus listening at `$XDG_RUNTIME_DIR/bus`, as described in [CONTAINER](../engineering/11_CONTAINER.md) and [OPERATIONS](../engineering/10_OPERATIONS.md).

## Why

- Rootless Podman and Docker map container UID 0 to the unprivileged host user, allowing `s6-overlay` initialization to succeed without granting host root privileges.
- Running every application service as `surf` enforces consistent directory ownership across Cage, PipeWire, D-Bus, `wayvnc` and the Gateway.
- Chromium expects a reachable D-Bus session bus rather than a dead `DBUS_SESSION_BUS_ADDRESS` socket path.

## Options considered

- Strict non-root UID starting from PID 1. Deselected because `s6-overlay` initialization and runtime directory setup become more fragile without container-namespace UID 0.
- Mixed UID 0 and `nomad` services (the previous implementation). Deselected because it leaves `wayvnc` running privileged inside the container and contradicts the `surf` user naming.

## Consequences

- Volumes mounted for durable Profiles must be writable by the `surf` user (`1001:1001` inside the container namespace).
- Removing unused GStreamer packages reduces container image size.
