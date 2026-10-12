# Project Surf: Future Ideas & Architectural Roadmap

_This document serves as a centralized, highly structured repository for capturing research-driven technical insights, future migrations, and architectural enhancements. Each entry represents a forward-looking roadmap to keep Project Surf on the absolute bleeding edge of containerized browser infrastructure and anti-detection engineering. For current system topology and active implementations, see [`ARCHITECTURE.md`](ARCHITECTURE.md). For the high-level philosophy, see [`PROJECT.md`](PROJECT.md)._

---

## 1. GPU Acceleration & WebGL Offscreen Virtualization (`virglrenderer`)

### Context & Motivation
Currently, Surf runs Chromium inside an unprivileged container utilizing software rasterization (`SwiftShader` / `llvmpipe`). While this provides consistent behavior without host GPU dependencies, software rendering introduces two critical limitations:
* **Anti-Bot Fingerprint Detection:** Advanced anti-bot scripts (e.g. CreepJS, Cloudflare Turnstile, Kasada) inspect WebGL `UNMASKED_RENDERER_WEBGL` strings and perform execution timing attacks on canvas shader shaders. A software renderer immediately signals a virtualized or automated crawler environment.
* **CPU Density Bottlenecks:** Rendering canvas-heavy applications, WebGL visualizers, or WebGPU demos entirely on CPU threads creates severe CPU spikes, drastically reducing the number of concurrent browser profiles a single host node can support.

### Architectural Design & Challenges
To deliver authentic hardware graphics without compromising unprivileged container boundaries, Surf can integrate **`virglrenderer`** paired with virtual DRM render nodes:
* **Virtual GPU Tunneling:** `virglrenderer` allows an unprivileged guest container to send OpenGL/Vulkan commands over a shared memory socket (`vhost-user-gpu`) to a host rendering proxy, translating virtual calls into native host GPU execution.
* **Deterministic Spoofing:** Because the virtual driver layer intercepts OpenGL extensions, Surf can deterministically report authentic consumer GPU identifiers (e.g., `ANGLE (NVIDIA, NVIDIA GeForce RTX 3080 Direct3D11 vs_5_0 ps_5_0, D3D11)`) and match native execution speed benchmarks.

### Implementation Strategy
1. **Container Package Updates (`img/modules/`):**
   - Add Mesa virgl drivers and `virglrenderer` utilities to `img/modules/default.nix`.
   - Configure Cage to initialize with a virtual DRM render node when available (`WLR_RENDERER=vulkan` or `virgl`).
2. **Browser Engine Overlays (`bws/chrome/`):**
   - Update Chrome launch flags in `pxy/internal/browser/browser.go`:
     ```go
     "--enable-gpu-rasterization",
     "--enable-zero-copy",
     "--use-gl=egl",
     ```
3. **Verification via CIT:**
   - Expand `tst/main_core.go` with a CDP command executing `canvas.getContext('webgl').getExtension('WEBGL_debug_renderer_info')` to verify that no software fallback strings appear.

---

## 2. Multi-Engine Browser Support (Gecko / Firefox Derivations in `bws/`)

### Context & Motivation
Currently, Surf is tightly integrated with Ungoogled Chromium. While Chromium represents the vast majority of web automation traffic, relying exclusively on a single browser engine creates architectural monoculture:
* **Detection Vectors:** Bot-detection systems increasingly cross-reference browser rendering quirks against user-agent claims. Testing scrapers exclusively against Chromium blinds developers to Firefox-specific behavioral checks.
* **Engine Diversity:** True multi-tenancy should allow callers to specify whether a profile requires Chromium, Chrome, or Firefox (`Gecko`) runtime characteristics.

### Architectural Design
Abstract the browser execution engine within `pxy/internal/browser`:
* **Engine Abstraction:** Define an interface covering process invocation, flag synthesis, CDP/BiDi endpoint discovery, and graceful shutdown.
* **Protocol Bridging (WebDriver BiDi vs CDP):** Modern Firefox supports the standardized **WebDriver BiDi** protocol as well as standard CDP over its experimental remote debugging port (`--remote-debugging-port`). `BrowserManager` will support dialing either protocol based on caller configuration.

### Implementation Strategy
1. **Firefox Nix Derivation (`bws/firefox/`):**
   - Create `bws/firefox/default.nix` utilizing `pkgs.firefox-unwrapped` with anti-telemetry user preferences (`privacy.resistFingerprinting = false` to enable custom noise overlays, disabling safe browsing phone-homes).
2. **Dynamic Driver Dispatch (`pxy/internal/browser/`):**
   - Implement `BrowserEngine` interface in `browser.go`:
     ```go
     type BrowserEngine interface {
         Start(ctx context.Context) error
         Shutdown(ctx context.Context)
         Endpoint() string
         ProxyWebSocket(ctx context.Context, clientConn, browserConn *websocket.Conn)
     }
     ```
   - Update `ProfileConfig` to accept an `Engine` parameter (`chrome` vs `firefox`).
3. **Module Packaging (`img/default.nix`):**
   - Parameterize container derivations to bundle either or both browser packages into the layered image via `mkImg "firefox"`.

---

## 3. Pre-Warmed Profile Pooling & Zero-Latency Standby

### Context & Motivation
When an automation client dials `GET /v1/browsers/{id}:connect`, spawning a fresh Chromium process from cold storage requires:
1. Allocating a free loopback port.
2. Generating the directory tree at `~/.config/surf/profiles/{id}`.
3. Spawning the Chromium process group.
4. Establishing IPC sockets with Cage (Wayland) and D-Bus.
5. Polling `/json/list` until the CDP socket binds.

This lifecycle introduces 300ms–800ms of cold-start latency. In high-velocity batch automation jobs, this delay lowers throughput.

### Architectural Design
Introduce a **Warm Standby Pool** within `BrowserManager`:
* **Pre-Warmed Workers:** The manager maintains an idle pool of running Chromium processes bound to ephemeral scratch directories and pre-allocated ports.
* **Instant Handshake:** When an incoming `:connect` request arrives:
  1. An idle worker is instantly claimed from the pool.
  2. The worker's user-data directory is atomically symlinked or pivoted to the target profile directory.
  3. The client's WebSocket is bridged immediately without process spawn latency.
* **Asynchronous Replenishment:** A background goroutine immediately launches a replacement worker in the background to keep the idle pool full.

### Implementation Strategy
1. **Pool Configuration (`pxy/internal/config/config.go`):**
   - Add `Pool` configuration stanza:
     ```json
     "pool": {
       "min_idle": 2,
       "max_idle": 5,
       "warmup_timeout": "5s"
     }
     ```
2. **Manager Refactoring (`pxy/internal/browser/manager.go`):**
   - Implement `claimWarmInstance()` and `replenishPoolWorker()` channels protected by mutexes.
3. **Telemetry & Auditing:**
   - Add Prometheus metrics `surf_pool_idle_instances` and `surf_pool_acquisition_latency_ms` to `/metrics`.

---

## 4. Zero-Copy WebRTC Streaming via Native Wayland Screencopy (`zwlr_screencopy_v1`)

### Context & Motivation
Currently, Surf offers two remote inspection mechanisms:
1. **CDP Page Screencast:** Ultra-lightweight and zero transcoding, but limited to viewport content within a single page tab.
2. **VNC (`wayvnc`):** Full desktop coverage, but RFB transmits raw or tight-compressed frame updates over TCP. Over high-latency WAN connections, VNC bandwidth consumption and latency scale poorly with high resolutions.

To support seamless, real-time remote interaction over lossy or high-latency WANs, Surf can introduce a **Zero-Copy WebRTC Streamer**.

### Architectural Design
Rather than running heavy X11 screen capture daemons, the pipeline hooks directly into Wayland's native compositing buffers:
* **DMA-BUF Screencopy:** Consume Wayland frames via `zwlr_screencopy_manager_v1` directly from the `cage` compositor.
* **Zero-Copy Hardware/Software Transcoding:** Pass memory buffers to GStreamer using `vaapi` (if hardware acceleration is present) or ultra-fast CPU `x264enc` with zero latency tuning (`tune=zerolatency`).
* **Pion WebRTC Gateway:** The Go proxy negotiates SDP offers and streams RTP packets directly to the client browser over WebRTC Data/Media channels.

### Implementation Strategy
1. **Screencopy Capture Pipeline (`img/modules/capture.nix`):**
   - Configure a native capture daemon outputting encoded H.264 packets to an internal loopback socket.
2. **WebRTC Signaling Endpoints (`pxy/internal/service/`):**
   - Implement Google AIP custom method `POST /v1/browsers/{id}:webrtc_offer` to exchange SDP offers and ICE candidates.
3. **Portal WebRTC Player (`pxy/internal/portal/static/`):**
   - Embed an HTML5 `<video>` player in the dashboard that establishes a peer connection and receives sub-100ms video feeds with synchronized mouse/keyboard input injection over CDP or WebRTC data channels.
