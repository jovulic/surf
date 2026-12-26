This file says what Surf is, who it is for, why it exists, what it promises and what it leaves out. The [engineering documents](../engineering/01_OVERVIEW.md) say how it is built.

## Summary

Surf is a self-hosted Linux container image that runs authentic Chromium browser sessions behind a single-port HTTP and WebSocket gateway. It is built for automation engineers and operators who need isolated, proxy-routed browsers that behave like real desktop installs without host root privileges. It does four things:

1. **Provide an authentic OS foundation.** Runs real Wayland, audio, font and D-Bus services inside a reproducible container so browsers satisfy platform checks natively.
2. **Manage isolated Sessions and Profiles.** Launches browser processes on demand, separates ephemeral runs from durable on-disk Profiles and shuts idle unpinned Sessions down cleanly.
3. **Proxy automation and outbound traffic.** Tunnels Chrome DevTools Protocol (CDP) traffic over one port and routes browser connections through configurable Upstream Proxies.
4. **Support live inspection.** Serves an embedded Cockpit with Page View and Desktop View streams for watching or controlling running Sessions.

## Problem

Running automated or remote browsers inside containers usually forces an awkward trade-off. Stripped-down headless images lack display servers, audio graphs, fonts and session buses, so websites and browsers hit missing-subsystem errors or emit unmistakable headless signals. Patching over missing OS primitives in JavaScript is brittle and breaks as browsers change.

Full virtual desktops avoid those missing primitives, yet they are heavy to reproduce, awkward to isolate across concurrent profiles and often require root privileges or host device nodes such as `/dev/uinput`. Surf resolves this split by pairing a reproducible, rootless-compatible Linux container of real system services with a lightweight Go gateway that orchestrates isolated browser Sessions, durable Profiles and proxy routing on demand.

## Users

Two roles interact with Surf directly.

| ID | User | Who they are | Needs |
| --- | --- | --- | --- |
| P-01 | Automation Caller | Scripts and browser drivers such as Playwright or Puppeteer connecting over HTTP and WebSockets | Isolated browser Sessions, durable Profiles, Upstream Proxy routing and safe shared access over one endpoint |
| P-02 | Container Operator | The engineer deploying, configuring and troubleshooting a Surf Container on Linux | Reproducible OCI builds, rootless host execution, runtime configuration, health and metrics endpoints and optional live inspection |

## Overview

Surf packages every browser dependency and control plane into one deployable image. A reader meets its main concepts in this order:

- A **Container** is the `x86_64-linux` OCI image (`surf:0.1.0`) that bundles `ungoogled-chromium`, real Linux desktop services and the Go control plane.
- The **Gateway** (`pxy`) is the single-port HTTP and WebSocket service inside the Container that handles API requests, CDP tunneling, authentication and the embedded UI.
- A **Session** is a live Chromium process managed by the Gateway under a unique Session ID such as `job-42`, running either headless or headful.
- A **Profile** is a named, durable on-disk browser state directory such as `shopping` that keeps cookies, logins and site storage across Sessions.
- An **Ephemeral Session** is a Session launched without a Profile, backed by temporary storage that is deleted on exit.
- A **Pinned Session** is a Session started explicitly so it stays alive with zero active clients until stopped.
- An **Upstream Proxy** is an external HTTP or SOCKS server such as `http://proxy.example:8080` that carries a Session's outbound web traffic.
- The **Cockpit** is the embedded web interface served by the Gateway for launching, watching and stopping Sessions through **Page View** (single-tab CDP screencast) or **Desktop View** (container-level VNC stream). Whether the Cockpit and Desktop View remain in the first release is open in [D-0011](../decisions/0011-cockpit-and-vnc-scope.md).

Full definitions and lifecycle rules live in [DOMAIN](../engineering/03_DOMAIN.md).

This diagram shows what callers and operators exchange with a running Surf Container.

```mermaid
flowchart LR
  Caller["Automation Caller (P-01)"] -->|"HTTP API and CDP WebSocket"| Gateway["Gateway (:8080)"]
  Operator["Container Operator (P-02)"] -->|"Cockpit UI, VNC, health and metrics"| Gateway
  Gateway -->|"Spawn, proxy and stop"| Session["Browser Session"]
  Session -->|"Read and write state"| Storage["Profile Storage"]
  Session -->|"Outbound HTTP or SOCKS"| Proxy["Upstream Proxy"]
  Proxy --> Web["Target Websites"]
```

## Journeys

Users rely on Surf for six end-to-end workflows.

| ID | Journey | Who | Outcome |
| --- | --- | --- | --- |
| J-01 | Run an Ephemeral Session | P-01 | A Session such as `job-42` starts on demand with temporary storage, serves CDP commands and removes its temporary files when the last client disconnects |
| J-02 | Reuse a durable Profile | P-01 | A Session mounts a named Profile such as `shopping`, keeps cookies and storage on disk after exit and blocks any other concurrent Session from claiming the same Profile |
| J-03 | Share an active Session | P-01 | Multiple CDP clients connect to one Session ID at the same time, and one client's `Browser.close` closes only its own connection while leaving the browser alive for remaining clients |
| J-04 | Route traffic through an Upstream Proxy | P-01, P-02 | Browser requests leave through either the Container's default Upstream Proxy or a per-Session proxy override such as `http://proxy.example:8080` |
| J-05 | Launch and inspect a Session in the Cockpit | P-02 | An operator signs in to the Cockpit, starts a Pinned Session, observes or drives it through Page View or Desktop View and stops it when done |
| J-06 | Deploy and monitor the Container | P-02 | An operator runs the `x86_64-linux` image on a rootless container runtime with runtime environment variables, optional mounted Profile storage and `/health` and `/metrics` probes |

## Tenets

Tenets break ties when a decision isn't obvious.

- **T-01 Platform truth over runtime faking.** Satisfy browser and site checks with real Linux services rather than brittle JavaScript shims or flags that disable subsystems. When an authentic service works inside an unprivileged container, prefer running it over stubbing it out.
- **T-02 Simple and functional over feature-rich.** Favor a small, dependable surface over speculative capabilities. When an extra subsystem adds operational weight without serving the core containerized browser workflow, defer or cut it.
- **T-03 Unprivileged portability over host shortcuts.** Every feature must run on a rootless Linux container host without host root, elevated capabilities or host device nodes. Prefer portable application-level mechanisms such as browser proxy configuration over kernel routing or virtual input devices.
- **T-04 Reproducible declarations over imperative setup.** Build the Container image, browser package and developer environment declaratively so any Linux workstation and CI produce the same result.

## Constraints

Testable rules that hold across Surf. Designs and reviews check against them by ID.

- **C-01 Single-port gateway.** All external HTTP API, CDP WebSocket, Cockpit, VNC, health and metrics traffic enters through one configurable Gateway port, defaulting to `8080`. See [API](../engineering/04_API.md).
- **C-02 Authentic unprivileged OS services.** The Container runs real Wayland, audio, D-Bus session and system font services while operating on rootless container hosts without host root, `CAP_SYS_ADMIN` or `/dev/uinput`. Application services drop privileges to the dedicated non-root `surf` user. See [CONTAINER](../engineering/11_CONTAINER.md).
- **C-03 Ephemeral by default.** A Session started without a Profile stores its browser data in temporary storage and deletes that directory when the Session stops. See [STORAGE](../engineering/06_STORAGE.md).
- **C-04 Exclusive durable Profiles.** A named Profile persists browser data on disk across restarts, and at most one active Session may hold a given Profile at any time. A second Session requesting an in-use Profile is rejected. See [SESSIONS](../engineering/12_SESSIONS.md).
- **C-05 Safe Session sharing.** Multiple CDP clients may attach concurrently to one running Session by Session ID. The Gateway intercepts destructive browser-shutdown commands such as `Browser.close` and replies with synthetic success so one client cannot terminate the browser for others. See [SESSIONS](../engineering/12_SESSIONS.md).
- **C-06 Lazy lifecycle and pinning.** Unpinned Sessions launch on first connection and terminate when their last active client disconnects. Pinned Sessions remain running with zero connected clients until explicitly terminated or the Gateway shuts down. See [SESSIONS](../engineering/12_SESSIONS.md).
- **C-07 Standard browser-level CDP compatibility.** The Gateway's CDP tunnel connects callers to a browser-level CDP endpoint so standard automation drivers such as Playwright and Puppeteer can attach and manage targets without custom adapters. See [API](../engineering/04_API.md).
- **C-08 Configurable Upstream Proxy routing.** Operators can set a Container-wide default Upstream Proxy and callers can override it per Session for HTTP or SOCKS traffic without elevated network capabilities. See [OPERATIONS](../engineering/10_OPERATIONS.md).
- **C-09 Optional authentication and runtime configuration.** Operators configure authentication, default proxy, log level and timezone at runtime through environment variables or an optional mounted configuration file. When a secret is set, all non-public endpoints require it via bearer header, query token or session cookie. See [AUTH](../engineering/07_AUTH.md).
- **C-10 Stock browser binary for initial release.** The Container ships stock `ungoogled-chromium` without custom C++ anti-fingerprinting patches. See [CONTAINER](../engineering/11_CONTAINER.md).
- **C-11 Linux `x86_64` target.** The Container image builds and publishes for `x86_64-linux` only. See [DELIVERY](../engineering/09_DELIVERY.md).

## Non-goals

What Surf deliberately doesn't do, to keep its scope clear.

- **Not a multi-node browser orchestrator.** Surf produces a single Container image and leaves clustering, scheduling and autoscaling to platforms such as Kubernetes or Podman Compose.
- **Not a CAPTCHA solver or anti-bot bypass fork.** Surf delivers an authentic browser environment rather than automated challenge solving or custom C++ browser spoofing patches (C-10).
- **Not a general-purpose Linux desktop.** The Container runs only the display, audio, font and D-Bus services that browsers need (T-01, T-02).
- **Not a multi-user SaaS control plane.** Authentication is one operator-managed shared secret per Container rather than user accounts, roles or billing tenancy (C-09).
- **Not a multi-architecture build.** Architectures other than `x86_64-linux` are out of scope (C-11).

## Open questions

Decisions still open that would change scope, journeys or commitments.

- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md) decides whether the embedded Cockpit UI, Page View and container-level Desktop View remain in the first release, are trimmed or are cut in favor of a pure API.

## Terms

The words Surf uses with a meaning of its own. Standard web and container terms are assumed knowledge.

| Term | Meaning |
| --- | --- |
| **Client Connection** | An active CDP or VNC WebSocket attached to a Session, described in [DOMAIN](../engineering/03_DOMAIN.md#sessions-and-profiles) |
| **Cockpit** | Embedded web dashboard served by the Gateway for launching, inspecting and stopping Sessions, described in [APP](../engineering/05_APP.md) |
| **Container** | The `x86_64-linux` OCI image holding OS services, `ungoogled-chromium` and the Gateway, described in [CONTAINER](../engineering/11_CONTAINER.md) |
| **Desktop View** | Full-compositor graphical stream over VNC (`wayvnc`), described in [APP](../engineering/05_APP.md) |
| **Ephemeral Session** | A Session without a Profile whose temporary storage is removed on exit, described in [STORAGE](../engineering/06_STORAGE.md) |
| **Gateway** | The single-port Go HTTP and WebSocket service (`pxy`) inside the Container, described in [API](../engineering/04_API.md) |
| **Page View** | Interactive single-tab viewport stream over CDP, described in [APP](../engineering/05_APP.md) |
| **Pinned Session** | A Session launched explicitly so it stays alive with zero active connections until stopped, described in [SESSIONS](../engineering/12_SESSIONS.md) |
| **Profile** | A named, durable on-disk directory holding cookies, logins and site storage across Sessions, described in [STORAGE](../engineering/06_STORAGE.md) |
| **Session** | A running Chromium process managed by the Gateway under a unique Session ID, described in [DOMAIN](../engineering/03_DOMAIN.md) |
| **Upstream Proxy** | An external HTTP or SOCKS proxy server carrying outbound browser traffic, described in [OPERATIONS](../engineering/10_OPERATIONS.md) |
