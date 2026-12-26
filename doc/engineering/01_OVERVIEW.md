This file gives a brief look at the whole of Surf. It covers what surrounds it, the parts it is made of and what it is built with.

Surf packages authentic Linux browser services, stock `ungoogled-chromium` and a Go control plane into one `x86_64-linux` OCI container image. Product scope and commitments live in [PRODUCT](../product/01_PRODUCT.md), and design rules of thumb live in [PRINCIPLES](02_PRINCIPLES.md).

## Context

Callers and operators interact with Surf over one gateway port while outbound web requests flow through optional Upstream Proxies. This diagram shows the external actors and systems around a Surf Container.

```mermaid
flowchart LR
  Caller["Automation Caller (P-01)"] -- "HTTP and CDP" --- Surf["Surf Container (:8080)"]
  Operator["Container Operator (P-02)"] -- "Cockpit, VNC, probes" --- Surf
  Host["Host OCI Runtime"] -- "Rootless run and volumes" --- Surf
  Surf -- "HTTP or SOCKS" --- Proxy["Upstream Proxy"]
  Proxy -- "Web traffic" --- Web["Target Websites"]
```

This table summarizes each external system and what crosses the boundary.

| Outside Surf | Owned by | What is exchanged |
| --- | --- | --- |
| Automation Caller | Caller team or scripts | HTTP API requests and CDP WebSocket frames over port `8080` |
| Container Operator | Infrastructure owner | Cockpit UI interactions, VNC frames, environment variables, health checks and metrics scrapes |
| Host OCI Runtime | Container host | Rootless Podman or Docker process lifecycle, port mapping and mounted Profile volumes |
| Upstream Proxy | Operator or proxy provider | Outbound HTTP or SOCKS traffic from browser Sessions |
| Target Websites | Third parties | Page requests and responses routed through the browser |

## Building blocks

Surf divides cleanly into a declarative container environment, a single-port Go Gateway and subsystem modules. This diagram shows how the major building blocks connect.

```mermaid
flowchart LR
  API["API (04_API)"] --- Auth["Auth (07_AUTH)"]
  App["App (05_APP)"] --- API
  API --- Sessions["Sessions (12_SESSIONS)"]
  Sessions --- Storage["Storage (06_STORAGE)"]
  Sessions --- Container["Container (11_CONTAINER)"]
  App --- Container
```

Each block owns one focused responsibility.

| Block | Responsible for |
| --- | --- |
| [API](04_API.md) | Routes HTTP requests, rewrites AIP custom methods and upgrades CDP and VNC WebSockets on one port |
| [App](05_APP.md) | Serves the embedded Cockpit UI plus standalone Page View and Desktop View inspection pages |
| [Storage](06_STORAGE.md) | Separates disposable Ephemeral Session scratch directories from durable on-disk Profiles |
| [Auth](07_AUTH.md) | Enforces optional shared-secret checks across API, WebSocket and browser Cockpit requests |
| [Container](11_CONTAINER.md) | Provides `s6-overlay` supervision, Cage Wayland, PipeWire, D-Bus, fonts, `wayvnc` and `ungoogled-chromium` |
| [Sessions](12_SESSIONS.md) | Manages lazy Chromium startup, reference counting, pinning, exclusive Profile checks and CDP proxying |

## How it works

A typical request for Ephemeral Session `job-42` moves through the blocks in five steps.

1. **Authenticate.** The Gateway verifies the optional shared secret from query token, bearer header or session cookie, as described in [AUTH](07_AUTH.md).
2. **Route.** `RewriteWrapper` maps `/v1/browsers/job-42:connect` onto the Session WebSocket handler, as described in [API](04_API.md).
3. **Acquire.** `BrowserManager` looks up `job-42` or allocates a free port, temporary scratch directory and Chromium process running inside the Container services, as described in [SESSIONS](12_SESSIONS.md) and [STORAGE](06_STORAGE.md).
4. **Proxy.** The Gateway connects to Chromium's browser-level CDP socket, forwards frames bidirectionally and intercepts `Browser.close`, as described in [SESSIONS](12_SESSIONS.md).
5. **Release.** When the last client disconnects from an unpinned Session, `BrowserManager` stops the process group and removes the temporary scratch directory, as described in [SESSIONS](12_SESSIONS.md).

## Technology

This table lists the choices that shape Surf across building blocks.

| Block or concern | Choice | Decision |
| --- | --- | --- |
| Container image build | Nix `dockerTools.streamLayeredImage` for `x86_64-linux` | [D-0001](../decisions/0001-nix-container-packaging.md), [D-0010](../decisions/0010-x86-64-linux-target.md) |
| Process supervision | `s6-overlay` dropping app services to `surf` | [D-0006](../decisions/0006-s6-overlay-supervision.md), [D-0008](../decisions/0008-rootless-container-surf-user.md) |
| Display compositor | `cage` headless Wayland compositor | [D-0002](../decisions/0002-cage-wayland-compositor.md) |
| Audio subsystem | PipeWire, WirePlumber and `pipewire-pulse` | [D-0004](../decisions/0004-pipewire-audio-subsystem.md) |
| Browser binary | Stock `pkgs.ungoogled-chromium` | [D-0007](../decisions/0007-stock-ungoogled-chromium.md) |
| Gateway runtime | Go (`pxy`) | [D-0003](../decisions/0003-go-gateway-proxy.md) |
| API style | `/v1/` routes with AIP colon custom methods | [D-0012](../decisions/0012-aip-http-websocket-api.md) |
| Go libraries and UI | Gin, Wire, `gorilla/websocket`, Prometheus, `slog`, Kong, `graterm`, Templ and HTMX | [D-0013](../decisions/0013-go-libraries-and-portal-stack.md) |
| Remote viewing | Dual `wayvnc` Desktop View and CDP Page View | [D-0005](../decisions/0005-dual-vnc-and-cdp-viewing.md) |
| Integration testing | Go harness (`tst`) orchestrated with Podman | [D-0017](../decisions/0017-podman-container-integration-tests.md) |
| Repository tooling | Nix flake dev shell, direnv, `just`, OpenSpec and three-letter commits | [D-0016](../decisions/0016-repository-tooling-and-commits.md) |
