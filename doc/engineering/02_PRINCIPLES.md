This file covers what shapes Surf's design. It lists the facts that drive architectural choices and the principles followed in making them. The [overview](01_OVERVIEW.md) describes the design itself.

## What shapes the design

A few product commitments and runtime constraints drive most of Surf's design.

| Fact | What it means for the design |
| --- | --- |
| Browsers probe native OS interfaces (T-01, C-02) | Real Wayland, PipeWire, D-Bus session and font services run inside the Container instead of JS shims |
| Hosts run rootless without extra privileges (T-03, C-02) | No `/dev/uinput`, kernel route edits or `CAP_SYS_ADMIN` assumptions are permitted |
| One image encapsulates control plane and browser (C-01, C-10) | The Gateway exposes one port and launches stock `ungoogled-chromium` inside the same Container |
| Multiple clients share one Container and Session (C-04, C-05, C-06) | One manager coordinates exclusive Profile ownership, reference counts and destructive command interception |
| Outbound traffic may route through Upstream Proxies (C-08) | Proxies apply at the browser process and environment level rather than through host networking |
| First release favors simplicity on `x86_64-linux` (T-02, C-11) | Single-architecture builds and stock browser packages avoid heavy maintenance overhead |

## Principles

These principles guide choices between reasonable designs. When a choice departs from one, its decision records why.

### EP-01 Real OS services over browser faking

Provide genuine Linux subsystems whenever they can run unprivileged inside a container.

Browser checks fail cleanly or signal automation when display, audio, font or session-bus interfaces are absent. Running `cage`, PipeWire, fonts and a D-Bus session bus inside [CONTAINER](11_CONTAINER.md) eliminates those failure modes without brittle JavaScript patches (T-01, C-02).

### EP-02 Single lifecycle owner for browser processes

Route every Session start, reuse, pin, release and shutdown through one component.

Direct browser spawning from handlers or clients causes leaked processes, double-close errors and conflicting Profile mounts. Centralizing lifecycle control in `BrowserManager` inside [SESSIONS](12_SESSIONS.md) enforces exclusive Profile ownership and safe sharing (C-04, C-05, C-06).

### EP-03 Compile-time wiring and modular boundaries

Keep the Gateway organized into small packages connected through compile-time dependency injection.

Wire connects `browser`, `portal`, `service` and `config` during code generation, catching missing dependencies before runtime. Modular Nix files in `img/modules/` give each container service the same clear boundary, described in [SOURCE](08_SOURCE.md).

### EP-04 Declarative builds over imperative setup

Define the Container image, browser package and developer tools declaratively from pinned inputs.

Reproducible Nix expressions replace mutable Dockerfiles and ad hoc global installs so local development and CI run matching toolchains and produce repeatable OCI layers (T-04). This applies across `flake.nix`, `bws/`, `img/` and `pxy/`.

### EP-05 Zero host privilege escalation

Accept only designs that work under rootless Podman or Docker with default capabilities.

Application-level Chromium proxy flags, Wayland virtual input via `wayvnc` and browser-level CDP replace kernel loopback audio, `iptables` rewriting and `/dev/uinput`. Every feature in [CONTAINER](11_CONTAINER.md) and [OPERATIONS](10_OPERATIONS.md) must preserve unprivileged portability (T-03, C-02).
