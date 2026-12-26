This file describes how Surf runs once deployed. It covers deployments, runtime configuration, environments, rolling out releases and observability.

## At a glance

Surf runs as a single self-hosted `x86_64-linux` OCI container managed by the Container Operator on a rootless Linux runtime such as Podman or Docker (P-02, C-02, C-11, J-06).

| Deployment | Serves | Runtime |
| --- | --- | --- |
| Local dev (`just pxy dev`) | Developer testing of Gateway API and UI | Local Go process using `pxy/config.json` |
| Self-hosted Container | Automation Callers and operators | Rootless Podman, Docker or Kubernetes pod |

## Deployments

An operator pulls a versioned tag such as `ghcr.io/jovulic/surf:0.1.0`, publishes port `8080` (C-01) and optionally mounts a persistent host directory at `/home/surf/.config/surf/profiles` so durable Profiles such as `shopping` survive restarts (C-04). No host root, `CAP_SYS_ADMIN` or `/dev/uinput` mounts are needed (C-02).

## Infrastructure

Runtime behavior is driven by environment variables or an optional mounted JSON config file (C-08, C-09, [D-0009](../decisions/0009-runtime-config-and-auth.md)). `s6-overlay` copies container environment variables into `/run/s6/container_environment` so every supervised service inherits them consistently ([D-0006](../decisions/0006-s6-overlay-supervision.md)).

| Variable | Effect |
| --- | --- |
| `TZ` | Symlinks `/etc/localtime` to matching zoneinfo entry |
| `SURF_CONFIG` | Overrides the JSON config file path (or `-` for stdin) |
| `PROXY_URL` | Sets default Upstream Proxy env vars and default Gateway proxy (C-08) |
| `SURF_SECRET` | Enables shared-secret auth across non-public endpoints (C-09) |
| `SURF_LOG_LEVEL` | Overrides log level (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `SURF_LOG_FORMAT` | Overrides log output format (`JSON`, `TEXT`) |
| `SURF_HEADLESS` | Sets default headless mode for newly started Sessions |
| `SURF_PROFILES_DIR` | Overrides base directory for durable Profiles |

## Environments

Local development runs `pxy` against host Chromium with `pxy/config.json` (defaulting to headless mode with `TEXT` logs and optional secret `sk_secret`), so Desktop View is unavailable unless `wayvnc` runs separately. Containerized runs execute the full `s6-overlay` service tree defaulting to headful mode on Cage Wayland with PipeWire, D-Bus session bus, fonts, `wayvnc` and `pxy` ([CONTAINER](11_CONTAINER.md)).

## Releasing

Operators upgrade by pulling a new immutable image tag and recreating the container while keeping the mounted Profiles volume intact. Rolling back means restarting the container with the previous version tag.

## Observability

The image declares a container `HEALTHCHECK` polling `GET http://localhost:8080/health` every 10 seconds. Prometheus scrapes `GET /metrics` for `surf_active_sessions`. Structured `log/slog` records write to stdout, and `s6-overlay` prefixes each line with its supervising service name such as `[pxy]` or `[cage]`. Startup config logs redact `service.secret` and proxy URL credentials, and request logs redact `token` query parameters.

## Decisions

These decisions govern runtime supervision, privileges, configuration and observability.

- [D-0006 s6-overlay supervision](../decisions/0006-s6-overlay-supervision.md)
- [D-0008 Rootless container and surf user](../decisions/0008-rootless-container-surf-user.md)
- [D-0009 Runtime configuration and authentication](../decisions/0009-runtime-config-and-auth.md)
