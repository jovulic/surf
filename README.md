[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://opensource.org/licenses/MIT)

# Surf

_A containerized browser._

## 📌 Description

Surf provides a containerized, remotely accessible browser environment managed by a custom Go-based Proxy and providing access via CDP and WebRTC for browser-based access. It is designed to act and appear innocuous and consistent on a per container basis.

The repository is structured into three primary components:

- **`bws/`**: The patched browser. Contains Nix overlays and C++ patches for Chrome to handle cryptographic and hardware spoofing (WebGL noise, automation flag removal, API overrides).
- **`pxy/`**: The Proxy layer. A Go-based service that manages incoming Chrome DevTools Protocol (CDP) connections, handling orchestration, and session isolation.
- **`img/`**: The container environment. Contains Nix modules configuring the foundation (compositor, fonts, media codecs, network namespacing, system typography).

It runs the browser inside a [Cage](https://github.com/cage-kiosk/cage) Wayland compositor, exposing:

- **Proxy (Port 8080):** A slim Proxy layer that manages isolated browser contexts, WebSocket proxying, WebRTC streaming, and Prometheus telemetry.
- **Direct access (Port 9222):** Direct access to the underlying remote debugging port.

The container uses [s6-overlay](https://github.com/just-containers/s6-overlay) for process supervision and is built with [Nix](https://nixos.org/).

## 🚀 Usage

To run the containerized Chrome environment using `podman`, pull and start the image:

```bash
podman run --rm -it \
  -p 8080:8080 \
  -p 9222:9222 \
  ghcr.io/jovulic/surf:0.2.0
```

### Endpoints

- **`GET /health`**: Kubernetes Liveness/Readiness probe.
- **`GET /metrics`**: Prometheus metrics, including `surf_active_sessions`.
- **`GET /ws`**: WebSocket endpoint for proxied CDP/BiDi traffic. Each connection automatically provisions a new, isolated browser target.
- **`POST /webrtc/offer`**: WebRTC SDP offer exchange for remote graphical access.

### Environment Configuration

The container emulates a standard consumer environment globally. Language, Proxy, and Timezone should be configured on the container level:

```bash
podman run --rm -it \
  -e TZ="America/New_York" \
  -p 8080:8080 \
  -p 9222:9222 \
  ghcr.io/jovulic/surf:0.2.0
```

## 🛠️ Build

Working with this repository requires [Nix](https://nixos.org/), which handles dependency management and reproducible builds.

### Environment

A development shell is provided to encapsulate all required dependencies. You can enter it using [nix-direnv](https://github.com/nix-community/nix-direnv) for automatic activation, or manually with:

```bash
nix develop
```

### Run

To build and run the container locally, use the following command:

```bash
nix run
```

This will build the container image and start it, exposing ports:

- 8080 for the Proxy and WebRTC
- 9222 for DevTools
