# PROJECT SURF: ARCHITECTURAL SPECIFICATION

_This document details the engineering architecture, subsystem designs, execution lifecycles, and technology selections for Project Surf. For the high-level product mission and philosophy, see [`PROJECT.md`](PROJECT.md). For forward-looking technical roadmaps, see [`IDEAS.md`](IDEAS.md)._

---

## 1. System Topology

Project Surf is built upon a **Decoupled Containerized Browser Engine**. The system enforces strict, modular boundaries between the unprivileged operating system foundation, browser process orchestration, hardware/anti-bot deception, and client-facing remote visualization protocols.

This topology is structured to directly satisfy the platform's core operational philosophy:

- **The Infrastructure Layer ("The Truth"):** The container (`img/`) satisfies silent browser probing by providing an authentic, unprivileged OS foundation (Wayland compositor `cage`, `pipewire` audio server, `dbus-daemon` session bus, and system typography). Rather than faking system interfaces at the browser level, real services run unprivileged to satisfy runtime platform checks.
- **The Deception Layer ("The Fiction"):** The browser engine (`bws/`) applies deterministic overlays for hardware and cryptographic spoofing (WebGL noise, canvas randomization, automation flag removal, and API overrides).
- **The Middleware Proxy & Gateway (`pxy/`):** The Go proxy coordinates dynamic multi-tenant profile lifecycles, proxies Chrome DevTools Protocol (CDP) WebSockets, tunnels Wayland-native VNC (`wayvnc`) streams, exposes Prometheus metrics, and serves an embedded administrative portal.

```
       ┌────────────────────────────────────────────────────────────────────────┐
       │             CLIENT AUTOMATION / BROWSER RUNTIME CLIENTS                │
       │           (Playwright / Puppeteer / Selenium / noVNC UI)               │
       └───────────────────┬────────────────────────────────┬───────────────────┘
                           │ (ws://:8080/v1/...:connect)     │ (ws://:8080/v1/...:vnc)
                           ▼                                ▼
       ┌────────────────────────────────────────────────────────────────────────┐
       │                       GO MIDDLEWARE PROXY (pxy)                        │
       │                                                                        │
       │  ┌──────────────────────────────────────────────────────────────────┐  │
       │  │                   RewriteWrapper (AIP Router)                    │  │
       │  │          Translates ':connect' -> /connect, ':vnc' -> /vnc       │  │
       │  └──────────────────┬───────────────────────────────┬───────────────┘  │
       │                     │                               │                  │
       │                     ▼                               ▼                  │
       │         ┌───────────────────────┐       ┌───────────────────────┐      │
       │         │    BrowserManager     │       │     Portal Bridge     │      │
       │         │  (Dynamic Lifecycles) │       │   (VNC ProxyBridge)   │      │
       │         └───────────┬───────────┘       └───────────┬───────────┘      │
       │                     │                               │                  │
       │                     ▼                               ▼                  │
       │         ┌───────────────────────┐       ┌───────────────────────┐      │
       │         │    ProxyWebSocket     │       │   wayvnc Client TCP   │      │
       │         │  (CDP Duplex Proxy)   │       │   (Loopback :5900)    │      │
       │         └───────────┬───────────┘       └───────────┬───────────┘      │
       └─────────────────────┼───────────────────────────────┼──────────────────┘
                             │                               │
        Container Boundary   │                               │
       ┌─────────────────────┼───────────────────────────────┼──────────────────┐
       │                     ▼                               ▼                  │
       │         ┌───────────────────────┐       ┌───────────────────────┐      │
       │         │   Chromium Processes  │       │     wayvnc Server     │      │
       │         │  (Loopback CDP Ports) │       │    (TCP Port 5900)    │      │
       │         └───────────┬───────────┘       └───────────┬───────────┘      │
       │                     │                               │                  │
       │                     │ (WAYLAND_DISPLAY / wayland-0) │ (zwlr screencopy)│
       │                     ▼                               ▼                  │
       │  ┌──────────────────────────────────────────────────────────────────┐  │
       │  │             Cage Headless Wayland Compositor (Kiosk)             │  │
       │  └──────────────────────────────────┬───────────────────────────────┘  │
       │                                     │                                  │
       │  ┌──────────────────────────────────┴───────────────────────────────┐  │
       │  │     Unprivileged OS Foundation (Supervised by s6-overlay)        │  │
       │  │       • D-Bus Session Daemon        • PipeWire + WirePlumber     │  │
       │  │       • Dynamic Loopback Fonts      • User Isolation (surf:surf) │  │
       │  └──────────────────────────────────────────────────────────────────┘  │
       └────────────────────────────────────────────────────────────────────────┘
```

---

## 2. Directory Layout

The repository is structured with complete three-letter symmetry across its core subsystem modules:

```
surf/
├── bws/                      # BWS: Browser Engine Derivations & Spoofing Overlays
│   ├── chrome/
│   │   └── default.nix       # Ungoogled Chromium derivation with patch hooks
│   ├── default.nix           # Browser package exports
│   └── justfile              # Submodule recipe dispatcher
├── img/                      # IMG: Declarative Container Environment (Nix)
│   ├── modules/              # NixOS/Container micro-modules
│   │   ├── s6/               # s6-overlay init services and oneshot builders
│   │   │   ├── default.nix
│   │   │   ├── oneshot.nix
│   │   │   └── service.nix
│   │   ├── cage.nix          # Cage Wayland compositor service
│   │   ├── capture.nix       # wayvnc VNC remote display service
│   │   ├── dbus.nix          # D-Bus session bus service
│   │   ├── default.nix       # Module aggregator and configuration binder
│   │   ├── fonts.nix         # Clean system typography and fontconfig rules
│   │   ├── pipewire.nix      # PipeWire audio server and WirePlumber manager
│   │   ├── proxy.nix         # Container-level network proxy environment
│   │   ├── pxy.nix           # Go middleware proxy service definition
│   │   ├── timezone.nix      # Dynamic container timezone synchronization
│   │   └── user.nix          # Unprivileged runtime user (surf:surf)
│   ├── default.nix           # dockerTools.streamLayeredImage derivation
│   └── justfile              # Container build, run, and push dispatcher
├── pxy/                      # PXY: Go Middleware Proxy, Orchestrator & Portal
│   ├── internal/
│   │   ├── browser/          # Dynamic lifecycle manager & CDP proxy
│   │   │   ├── browser.go    # Chromium process control & CDP WebSocket proxy
│   │   │   ├── manager.go    # Thread-safe profile registry & refcount eviction
│   │   │   └── wire.go       # Wire dependency provider
│   │   ├── config/           # Application and service configuration
│   │   ├── metrics/          # Prometheus metrics collectors
│   │   ├── portal/           # Web dashboard, CDP viewer, and VNC bridge
│   │   │   ├── cdp/          # CDP screencast and control handlers
│   │   │   ├── static/       # Embedded HTML/JS dashboard and viewers
│   │   │   ├── vnc/          # RFB WebSocket-to-TCP proxy bridge
│   │   │   └── portal.go     # Embedded portal asset router
│   │   └── service/          # HTTP server, Gin router, and AIP custom methods
│   │       ├── middleware.go # Authentication and request logging middleware
│   │       ├── rewrite.go    # Google AIP colon-syntax URL rewriting wrapper
│   │       ├── service.go    # HTTP endpoint implementations
│   │       └── wire.go       # Gin engine configuration and routing wire set
│   ├── config.json           # Local development proxy configuration
│   ├── default.nix           # Nix build derivation for pxy binary
│   ├── justfile              # Local run, test, lint, and wire generator
│   ├── main.go               # Kong CLI entry point and signal handling
│   ├── main_app.go           # Application lifecycle orchestrator
│   ├── main_log.go           # Structured slog configuration
│   ├── wire.go               # Dependency injection specification
│   └── wire_gen.go           # Auto-generated Wire injector
├── tst/                      # TST: Autonomous Container Integration Testing (CIT)
│   ├── main.go               # CIT test suite CLI entry point
│   ├── main_core.go          # Core stack verification (CDP & VNC handshakes)
│   ├── main_proxy.go         # Dynamic upstream HTTP/SOCKS proxy verification
│   ├── orchestrate.go        # Programmatic Nix build & Podman test runtime
│   └── justfile              # Integration test dispatcher
├── .envrc                    # Direnv integration (use flake .)
├── .gitignore                # Global git ignore definitions
├── flake.lock
├── flake.nix                 # Unified multi-platform development environment
├── justfile                  # Root dispatcher delegating to child targets
└── README.md                 # Project introduction and quickstart guide
```

---

## 3. Tech Stack

### Container Environment & OS Foundation: `img/`

- **Build Engine:** **Nix (`dockerTools.streamLayeredImage`)** ([Alternatives](#1-container-os--packaging-strategy))
  - _Rationale:_ Generates bit-for-bit reproducible, unprivileged, minimal container images without Dockerfiles or host daemon requirements. Layer caching is deterministic, and unused packages are completely omitted.
- **Process Supervision:** **`s6-overlay`** ([Alternatives](#6-process-supervision))
  - _Rationale:_ Standardizes unprivileged multi-process supervision. It guarantees ordered initialization (oneshots run before long-running services), provides reliable reap trees to prevent zombie browser processes, and exits cleanly upon container signal capture.
- **Display Compositor:** **`cage` (Wayland)** ([Alternatives](#2-display-server--compositor))
  - _Rationale:_ A lightweight, kiosk-mode Wayland compositor built on `wlroots`. It binds an unprivileged UNIX domain socket (`wayland-0`) without requiring physical display hardware or root privileges, isolating window management to a single full-screen surface.
- **Remote Display Server:** **`wayvnc`** ([Alternatives](#5-remote-visualization-strategy))
  - _Rationale:_ A native Wayland VNC server that attaches directly to `wlroots` screencopy and input protocols (`zwlr_screencopy_manager_v1`, `zwlr_virtual_pointer_manager_v1`). It exposes an unprivileged loopback RFB server on port `5900`.
- **Audio Subsystem:** **`pipewire` + `wireplumber`** ([Alternatives](#4-audio-subsystem))
  - _Rationale:_ Provides an authentic Linux audio graph with dummy sinks. Browsers querying `navigator.mediaDevices.enumerateDevices()` detect a real audio server rather than throwing platform errors or falling back to headless anomalies.
- **Inter-Process Communication:** **`dbus-daemon`**
  - _Rationale:_ Chromium relies on D-Bus to query system themes, power state, and desktop configurations. Supplying a genuine, isolated session bus prevents browser initialization timeouts and console crash loops.

### Middleware Proxy & Orchestration: `pxy/`

- **Language:** **Go** ([Alternatives](#3-proxy--orchestrator-language))
  - _Rationale:_ Delivers high-throughput concurrent networking with minimal memory footprint. Go's lightweight goroutines make it trivial to handle hundreds of concurrent bidirectional WebSocket streams and TCP tunnels without the thread-scheduling overhead of Node.js or the compilation times of Rust.
- **HTTP Engine:** **Gin (`gin-gonic/gin`)**
  - _Rationale:_ Minimal, high-performance HTTP routing with low memory allocations. Custom middleware integration cleanly supports structured logging, token-based authentication, and static asset serving.
- **Dependency Injection:** **Google Wire (`google/wire`)**
  - _Rationale:_ Compile-time dependency injection. Avoids runtime reflection or service-locator patterns, guaranteeing that missing dependencies are caught during `go generate` and `go build`.
- **API Design & Routing:** **Google AIP-Compliant (Custom Methods)**
  - _Rationale:_ Implements standard resource-oriented patterns with colon-delimited custom methods (`/v1/browsers/{id}:connect` and `/v1/browsers/{id}:vnc`). A custom `RewriteWrapper` transparently maps colon methods into Gin route parameters while maintaining AIP conformance for public clients.
- **Session Orchestrator:** **`BrowserManager`**
  - _Rationale:_ Thread-safe, on-demand profile isolation. Allocates isolated `.config/surf/profiles/{id}` workspaces, finds dynamic free TCP ports, initializes ungoogled Chromium instances on demand, and decrements atomic reference counters to terminate idle profiles when all clients disconnect.
- **Protocol Proxying:** **`gorilla/websocket`**
  - _Rationale:_ High-performance WebSocket upgrading and duplex framing. Serves dual roles:
    1. *CDP Proxy (`ProxyWebSocket`):* Intercepts browser-destroying commands (e.g. `Browser.close`) to prevent client test frameworks from tearing down multi-tenant profiles.
    2. *VNC Tunnel (`vnc.ProxyBridge`):* Bridges browser WebSocket RFB traffic directly to the local `wayvnc` TCP socket on loopback port `5900`.
- **Observability:** **Prometheus (`promhttp`) + `log/slog`**
  - _Rationale:_ Native Prometheus metric export (`surf_active_sessions`) on `/metrics` and structured JSON/text logging enriched with contextual request metadata via `slog-context`.

### Browser Engine & Spoofing Overlays: `bws/`

- **Core Derivation:** **Ungoogled Chromium / Chrome**
  - _Rationale:_ Completely strips Google tracking binaries, telemetry, and background services while retaining full standard Chrome DevTools Protocol (CDP) compatibility.
- **Nix Patch Hooks:**
  - _Rationale:_ Declarative overrides hook directly into the Chromium build derivation, allowing hardware spoofing patches (canvas randomization, WebGL unmasked vendor/renderer spoofing, audio buffer noise) to be applied deterministically.

### Container Integration Testing (CIT): `tst/`

- **Language:** **Go**
- **Runtime Environment:** **Podman**
  - _Rationale:_ Autonomous test harness. Programmatically builds the Nix flake container derivation, loads the raw image into Podman, runs an unprivileged container instance, and runs end-to-end verification suites against the live HTTP, WebSocket, CDP, and VNC interfaces.

---

## 4. Command Orchestration

The root `justfile` acts as a generic dispatcher delegating recipes down into subsystem directories, maintaining total encapsulation:

```justfile
mod bws "bws/justfile"
mod img "img/justfile"
mod pxy "pxy/justfile"
mod tst "tst/justfile"

# Run the full containerized browser operational environment on port 8080.
run:
    just img run

# Launch an interactive debugging shell inside the container.
shell:
    just img shell

# Build the container streamable image.
build:
    just img build

# Push the container image to the registry.
push:
    just img push

# Run unit tests across all packages.
test *args="":
    just pxy test {{args}}

# Run all container integration tests (CIT).
cit suite="all":
    just tst test {{suite}}

# Run linters and static checks across all modules.
check:
    just bws check
    just img check
    just pxy check
    just tst check

alias lint := check

# Format all source files across the repository.
format:
    just bws format
    just img format
    just pxy format
    just tst format

alias fmt := format

# Clean build artifacts across all modules.
clean:
    just bws clean
    just img clean
    just pxy clean
```

Child modules can also be targeted directly:
- `just pxy dev` — Runs the proxy locally against `config.json`.
- `just pxy test` — Executes Go unit tests across all proxy packages.
- `just pxy generate` — Re-runs Google Wire dependency injection code generation.
- `just img build` — Evaluates and streams the Nix container derivation.
- `just tst test core` — Runs only the core CIT verification suite.

---

## 5. Subsystem Lifecycles & Protocol Tunnels

### 5.1 Dynamic Profile Lifecycle & CDP Tunnel (`:connect`)

```
Client (Playwright / Puppeteer)         RewriteWrapper / Service        BrowserManager           Chromium Instance
             │                                     │                           │                         │
             ├──── GET /v1/browsers/p1:connect ───►│                           │                         │
             │                                     ├─ Rewrite to /p1/connect   │                         │
             │                                     ├─ Invoke GetOrCreate("p1")─►│                         │
             │                                     │                           ├─ Profile active? (No)   │
             │                                     │                           ├─ findFreePort() -> 4123 │
             │                                     │                           ├─ mkdir ~/.config/.../p1 │
             │                                     │                           ├─ fork process ─────────►│
             │                                     │                           │                         ├─ Start loopback CDP (:4123)
             │                                     │                           │◄── poll /json/list ─────┤
             │                                     │                           ├─ RefCount = 1           │
             │                                     │◄─ Return BrowserInstance ─┤                         │
             │◄─── Upgrade 101 Switching Protocols ┤                           │                         │
             │     (WebSocket Established)         │                           │                         │
             │                                     │                           │                         │
             ├──── CDP "Browser.getVersion" ──────►│                           │                         │
             │                                     ├─ Forward over loopback ────────────────────────────►│
             │◄─── CDP Response {"protocol": ...} ─┼─ Return from browser ◄──────────────────────────────┤
             │                                     │                           │                         │
             ├──── CDP "Browser.close" ───────────►│                           │                         │
             │                                     ├─ Intercept! (Do not forward)                        │
             │◄─── Synthetic {"id": K, "res": {}} ─┤                           │                         │
             │                                     │                           │                         │
             ├──── Client Closes Connection ──────►│                           │                         │
             │                                     ├─ Release("p1") ──────────►│                         │
             │                                     │                           ├─ RefCount: 1 -> 0       │
             │                                     │                           ├─ Terminate process ────►[SIGTERM / EXIT]
             │                                     │                           └─ Evict instance         │
```

1. **Routing & Colon Rewrite:** An automation client dials `GET /v1/browsers/{browser_id}:connect`. The `RewriteWrapper` converts the colon-delimited custom method into a standard route parameter, invoking `ConnectBrowser`.
2. **Dynamic Lazy-Loading:** `BrowserManager.GetOrCreate` checks if an instance for `browser_id` already exists.
   - If active, its atomic reference count is incremented, and the existing instance is returned.
   - If inactive, an unused loopback TCP port is acquired (`findFreePort`), an isolated user-data directory (`~/.config/surf/profiles/{id}`) is provisioned, and a dedicated Chromium process is spawned.
3. **Readiness Verification:** The manager polls the internal browser's HTTP `/json/list` endpoint until the CDP server responds with its WebSocket target address.
4. **Duplex Interception (`ProxyWebSocket`):** The proxy upgrades the client request to a WebSocket and dials the internal browser. It handles bidirectional framing while inspecting client messages. If a client framework issues `Browser.close`, the proxy returns a synthetic success response without forwarding the command to Chrome, protecting multi-tenant profiles from unexpected teardown.
5. **Reference-Counted Eviction:** When the client disconnects, `BrowserManager.Release` decrements the profile's reference count. When the count hits zero, the browser process group is terminated gracefully, releasing memory and loopback ports.

---

### 5.2 Full Desktop Screencasting & VNC Tunnel (`:vnc`)

```
Client (Web Browser / noVNC)            RewriteWrapper / Service        BrowserManager           wayvnc Server (:5900)
             │                                     │                           │                         │
             ├──── GET /v1/browsers/p1:vnc ───────►│                           │                         │
             │                                     ├─ Rewrite to /p1/vnc       │                         │
             │                                     ├─ Ensure Headful Profile ─►│ (Headless: false)       │
             │◄─── Upgrade 101 Switching Protocols ┤                           │                         │
             │     (WebSocket Established)         │                           │                         │
             │                                     ├─ vnc.ProxyBridge()        │                         │
             │                                     ├─ Dial TCP 127.0.0.1:5900 ──────────────────────────►│
             │                                     │                           │                         │
             │◄════════════════════════════════════╪═ Full Duplex RFB Stream ══╪════════════════════════►│
             │     (Binary Frames & User Input)    │                           │                         │
             │                                     │                           │                         │
             ├──── Client Closes Connection ──────►│                           │                         │
             │                                     ├─ Close TCP Connection ─────────────────────────────►│
             │                                     ├─ Release("p1") ──────────►│                         │
```

1. **Headful Profile Guarantee:** An operator connects to `GET /v1/browsers/{browser_id}:vnc`. The proxy calls `BrowserManager.GetOrCreate` with `Headless: false`, guaranteeing that a visual window is attached to the Cage Wayland compositor.
2. **WebSocket-to-TCP Bridge:** `Service.ConnectVNC` upgrades the HTTP request to a WebSocket connection and invokes `vnc.ProxyBridge`.
3. **RFB Framing:** The bridge opens a loopback TCP socket to `127.0.0.1:5900` where `wayvnc` is running. Two asynchronous workers shuttle data:
   - *TCP to WebSocket:* Reads binary RFB framebuffer updates from `wayvnc` and delivers them as WebSocket binary messages.
   - *WebSocket to TCP:* Reads RFB keyboard, pointer, and client handshake events from the browser and writes them directly into the TCP socket.

---

### 5.3 Embedded Portal & Dual Viewers

Project Surf embeds a lightweight, zero-dependency administrative SPA directly into the `pxy` binary using Go's `embed.FS`:

1. **Control Dashboard (`GET /`):** Displays active browser profiles, provides launch forms (configuring custom proxies, User-Agent strings, and headless toggles), and provides direct launch links.
2. **Page-Level CDP Viewer (`GET /cdp?id={browser_id}`):** Connects to the browser's `:connect` tunnel and uses native CDP commands (`Page.startScreencast`, `Input.dispatchMouseEvent`, `Input.dispatchKeyEvent`). Rendering occurs entirely in client-side HTML Canvas, requiring zero video transcoding on the server.
3. **Desktop VNC Viewer (`GET /vnc?id={browser_id}`):** Embeds an in-browser RFB client (`noVNC`) connecting over the `:vnc` tunnel to render the full Wayland desktop, window decorations, and dialog boxes.

---

## Appendix: Alternatives Considered

This section provides a rigorous comparative analysis of candidate technologies evaluated for each subsystem of Project Surf, detailing why specific tools were selected or deselected.

### 1. Container OS & Packaging Strategy

The container must provide an authentic, unprivileged execution foundation with strict reproducibility and zero runtime drift.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **Nix (`dockerTools`)** <br>_(Chosen)_ | **Excellent.** Generates bit-for-bit reproducible, minimal OCI images directly from Nix derivations. Guarantees deterministic package trees, removes the need for Docker daemon builds, and produces lean layer archives. | _N/A (Selected)_ |
| **Dockerfile (Debian/Ubuntu)** | **Fair.** Familiar ecosystem, but prone to non-deterministic package updates (`apt-get upgrade`), heavy base layers, and non-reproducible cache invalidation over time. | Deselected due to lack of strict build reproducibility and excessive container bloat. |
| **Alpine Linux** | **Poor.** Extremely small rootfs, but uses `musl` libc. Chromium and modern browser binaries have severe compatibility issues and performance degradations under `musl`. | Deselected due to binary incompatibility with upstream browser toolchains. |
| **Distroless** | **Poor.** Lacks the system services (Wayland, D-Bus, PipeWire, s6-overlay) required to satisfy authentic browser probing. | Cannot host the required unprivileged desktop service stack. |

---

### 2. Display Server & Compositor

The display subsystem must run headlessly inside an unprivileged container without hardware acceleration or root privileges.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **Cage (Wayland)** <br>_(Chosen)_ | **Excellent.** A lightweight kiosk Wayland compositor based on `wlroots`. Binds directly to an unprivileged UNIX socket (`wayland-0`), maximizes the primary browser window automatically, and exposes clean screencopy protocols for VNC. | _N/A (Selected)_ |
| **Xvfb (X11)** | **Fair.** Battle-tested virtual framebuffer, but relies on legacy X11 architecture. Modern browsers are phasing out native X11 paths in favor of Wayland, and anti-fingerprinting probes easily detect standard Xvfb screen signatures. | Deselected due to legacy architecture and high detection surface. |
| **Sway** | **Good.** Mature `wlroots` compositor, but includes complex tiling window management, status bar integrations, and keybinding systems unnecessary for a single-app browser kiosk. | Unnecessary complexity compared to Cage. |
| **Weston** | **Fair.** The reference Wayland compositor, but less flexible for headless screencopy integration with `wayvnc` than `wlroots`-based compositors. | More difficult to integrate with unprivileged virtual pointer and screencopy protocols. |

---

### 3. Proxy / Orchestration Language

The middleware proxy manages dynamic browser lifecycles, HTTP routing, and high-concurrency WebSocket duplex tunnels.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **Go** <br>_(Chosen)_ | **Excellent.** Lightweight goroutines handle hundreds of concurrent WebSocket tunnels with negligible memory overhead. Rich standard library, fast compilation, and simple cross-compilation into Nix derivations. | _N/A (Selected)_ |
| **Rust** | **Good.** Absolute memory safety and high performance, but introduces longer compile times and higher boilerplate for dynamic HTTP/WebSocket proxying and process supervision. | Go provides faster development iteration for network middleware without noticeable performance drawbacks. |
| **Node.js / TypeScript** | **Fair.** Extensive CDP library ecosystem (Puppeteer), but high memory footprint per connection, single-threaded event loop bottlenecks under high I/O WebSocket tunneling, and heavy runtime dependencies. | Too resource-intensive for dense multi-tenant browser multiplexing. |
| **Python** | **Poor.** High latency, global interpreter lock (GIL) concurrency bottlenecks, and weak native WebSocket streaming throughput under load. | Inadequate for low-latency duplex proxying. |

---

### 4. Audio Subsystem

Modern browsers query audio device enumeration. If no audio server exists, browsers log anomalies or disable audio APIs, signaling a headless automation environment.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **PipeWire + WirePlumber** <br>_(Chosen)_ | **Excellent.** The modern standard for Linux multimedia. Runs completely unprivileged, supports virtual dummy audio sinks, and accurately responds to Chromium device probing without consuming audio hardware. | _N/A (Selected)_ |
| **PulseAudio** | **Fair.** Functional virtual sink support, but heavier daemon footprint and legacy architecture compared to modern PipeWire. | Deselected in favor of PipeWire's cleaner unprivileged session management. |
| **ALSA Dummy Loopback** | **Poor.** Requires kernel-level loopback modules (`snd-aloop`), which cannot be loaded inside unprivileged containers without elevated host capabilities (`CAP_SYS_ADMIN`). | Fails unprivileged container isolation mandate. |
| **Null Sink / Disabled Audio** | **Poor.** Passing `--disable-audio` causes `navigator.mediaDevices.enumerateDevices()` to return empty arrays, immediately alerting anti-scraping fingerprint checks. | Fails "The Truth" authentic OS foundation requirement. |

---

### 5. Remote Visualization Strategy

The platform requires remote viewing for interactive session debugging and automated test observation.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **Dual VNC (`wayvnc`) + CDP Page View** <br>_(Chosen)_ | **Excellent.** Complete coverage: `wayvnc` provides full desktop, window, and dialog inspection via RFB over WebSockets. CDP Page View provides zero-server-overhead, single-viewport canvas screencasting directly over the `:connect` tunnel. | _N/A (Selected)_ |
| **WebRTC (GStreamer / Pion)** | **Good for video, complex for infrastructure.** Offers sub-second video latency and dynamic bandwidth adaptation, but requires ICE/STUN/TURN negotiation, UDP port allocation, and video encoding overhead on the container CPU. | Deselected due to operational complexity and lack of hardware H.264 encoding in unprivileged environments. |
| **Apache Guacamole** | **Fair.** Versatile gateway, but requires a heavy Java server stack and `guacd` C daemon, vastly increasing container size and memory footprint. | Excessive overhead for lightweight browser streaming. |
| **Pure CDP Screencast Only** | **Incomplete.** Cannot visualize system-level UI, crash dialogs, or multiple windows managed by the Wayland compositor. | Insufficient for comprehensive debugging. |

---

### 6. Process Supervision

The container environment must supervise multiple concurrent background services (Cage, D-Bus, PipeWire, wayvnc, pxy) without running as systemd or host root.

| Candidate | Evaluation for Surf | Deselection Rationale |
| :--- | :--- | :--- |
| **`s6-overlay`** <br>_(Chosen)_ | **Excellent.** Purpose-built for container init. Provides structured stage phases, oneshot dependency resolution, service restart supervision, and proper signal trapping and zombie reaping under an unprivileged user. | _N/A (Selected)_ |
| **`systemd`** | **Poor.** Requires cgroup access, write access to `/sys/fs/cgroup`, and root capabilities, completely breaking unprivileged container boundaries. | Fails unprivileged security mandate. |
| **`tini` / `dumb-init`** | **Incomplete.** Handles single-process PID 1 signal forwarding and zombie reaping, but cannot supervise, restart, or manage dependency ordering across multiple services. | Insufficient for orchestrating multi-service container stacks. |
| **`supervisord`** | **Fair.** Python-based process supervisor, but adds significant memory overhead, requires Python runtime in the container, and handles sub-reaping poorly. | Heavier and less robust than native C-based `s6-overlay`. |
