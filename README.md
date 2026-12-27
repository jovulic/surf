[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://opensource.org/licenses/MIT)

# Surf

_A containerized browser._

Surf packages stock `ungoogled-chromium`, real Linux OS services (Wayland via Cage, PipeWire, D-Bus and system fonts supervised by `s6-overlay`) and a single-port Go gateway into one `x86_64-linux` OCI container image.

## Documentation

Start with the [documentation index](doc/README.md), [product overview](doc/product/01_PRODUCT.md) and [engineering overview](doc/engineering/01_OVERVIEW.md). See [CONTRIBUTING](CONTRIBUTING.md) before making changes.

## Usage

Run the container with Podman on port `8080`:

```bash
podman run --rm -it \
  -e TZ="Etc/UTC" \
  -p 8080:8080 \
  ghcr.io/jovulic/surf:0.1.0
```

Set `PROXY_URL` to route outbound browser traffic through an upstream HTTP or SOCKS proxy, and mount a writable host directory at `~/.config/surf/profiles` (for the `surf` user) to persist durable profiles across restarts.

Key gateway endpoints on port `8080`:

- `GET /health` — liveness and readiness probe.
- `GET /metrics` — Prometheus metrics including `surf_active_sessions`.
- `POST /v1/browsers`, `GET /v1/browsers`, `GET /v1/browsers/{id}` and `DELETE /v1/browsers/{id}` — create, list, inspect or stop sessions.
- `GET /v1/profiles` and `DELETE /v1/profiles/{id}` — list or delete durable profiles on disk.
- `GET /v1/browsers/{id}:connect` — WebSocket tunnel for browser-level CDP access.
- `GET /v1/browsers/{id}:vnc` — WebSocket tunnel to the container-level `wayvnc` desktop stream.

## Local development

Working with this repository requires [Nix](https://nixos.org/). Load the dev shell automatically with `direnv allow`, or enter it manually with `nix develop`.

Common `just` recipes:

- `just run` — build and run the full container image on port `8080`.
- `just pxy dev` — run the Go gateway locally against `pxy/config.json`.
- `just test` — run unit tests in `pxy/`.
- `just cit` — run Podman container integration tests in `tst/`.
- `just model sessions` — run the Alloy lifecycle model.
- `just check` — run formatting checks, linters and OpenSpec validation.
- `just format` — format Nix and Go source files.
