# PROJECT SURF: AGENT WORKSPACE CONTEXT

_This document serves as the canonical workspace context for AI agents. It outlines the core business rules, technology stack, directory grid, and development conventions of Project Surf. Read this first before executing tasks._

---

## 1. Core Mission & Philosophy

- **Governing Sentence:** `"The container satisfies the platform truth. The browser shapes the digital fiction."`
- **Core Premise:** Anti-scraping algorithms, bot detectors, and browser fingerprinting engines query both low-level OS capabilities and high-level browser APIs. Faking operating system features at the JavaScript or browser-engine level is fragile and easily detected.
- **The Two-Layer Separation:**
  1. **The Infrastructure Layer ("The Truth"):** The container (`img/`) runs authentic, unprivileged Linux services (Cage Wayland compositor, PipeWire audio graph, D-Bus session bus, system fonts). Operating system checks succeed natively without emulation hacks or crashes.
  2. **The Deception Layer ("The Fiction"):** The browser engine (`bws/`) applies deterministic overlays for hardware and cryptographic spoofing (canvas randomization, WebGL unmasked vendor/renderer masking, audio buffer noise, and automation flag removal).
- **Key Guarantees:**
  - **Dynamic Multi-Tenant Isolation:** Complete isolation between concurrent browser sessions; each profile manages its own user-data directory, cookies, and storage.
  - **Lazy-Loaded Lifecycles:** Browser processes start on demand and shut down gracefully via atomic reference counting when idle.
  - **Standardized Unified Gateway:** Single port `8080` serves REST, WebSockets, CDP proxying, VNC tunneling, and the administrative dashboard.
  - **100% Unprivileged Runtime:** Executes entirely without host root, container root privileges, or `/dev/uinput` devices.

---

## 2. Core Architecture & Layered Subsystems

1. **The Infrastructure Layer (`img/`):** A Nix-built, unprivileged container supervised by `s6-overlay`. Runs the Cage kiosk Wayland compositor, `wayvnc` RFB server, PipeWire audio daemon with WirePlumber, and an isolated D-Bus session daemon.
2. **The Deception Layer (`bws/`):** Ungoogled Chromium / Chrome Nix derivations with patch hooks to eliminate tracking, telemetry, and automation signatures while applying anti-fingerprinting noise.
3. **The Middleware Proxy & Gateway (`pxy/`):** A high-throughput Go service listening on port `8080`. Manages dynamic browser lifecycles, intercepts and proxies CDP WebSocket sessions, bridges RFB VNC streams to `wayvnc`, emits Prometheus metrics, and embeds a zero-dependency administrative SPA portal.
4. **The Testing Framework (`tst/`):** Autonomous Container Integration Testing (CIT) written in Go. Programmatically builds the container, runs it in Podman, and executes core protocol and proxy routing test suites.

---

## 3. Technology Stack & Directory Grid

The repository is structured with three-letter symmetry across its core subsystems:

```
surf/
├── bws/                      # BWS: Browser Engine Derivations & Spoofing Overlays
│   ├── chrome/
│   │   └── default.nix       # Ungoogled Chromium derivation with patch hooks
│   ├── default.nix           # Browser package exports
│   └── justfile              # Submodule recipe dispatcher
├── img/                      # IMG: Declarative Container Environment (Nix)
│   ├── modules/              # NixOS/Container micro-modules (s6, cage, dbus, etc.)
│   ├── default.nix           # dockerTools.streamLayeredImage derivation
│   └── justfile              # Container build, run, and push dispatcher
├── pxy/                      # PXY: Go Middleware Proxy, Orchestrator & Portal
│   ├── internal/
│   │   ├── browser/          # Dynamic lifecycle manager & CDP duplex proxy
│   │   ├── config/           # Application configuration
│   │   ├── metrics/          # Prometheus metrics collectors
│   │   ├── portal/           # Web dashboard, CDP viewer, and VNC bridge
│   │   └── service/          # HTTP server, Gin router, and AIP custom methods
│   ├── config.json           # Local development proxy configuration
│   ├── default.nix           # Nix build derivation for pxy binary
│   ├── justfile              # Local run, test, lint, and wire generator
│   ├── main.go               # Kong CLI entry point and signal handling
│   ├── main_app.go           # Application lifecycle orchestrator
│   ├── main_log.go           # Structured slog configuration
│   ├── wire.go               # Google Wire dependency injection specification
│   └── wire_gen.go           # Auto-generated Wire injector
├── tst/                      # TST: Autonomous Container Integration Testing (CIT)
│   ├── main.go               # CIT test suite CLI entry point
│   ├── main_core.go          # Core stack verification (CDP & VNC handshakes)
│   ├── main_proxy.go         # Dynamic upstream HTTP/SOCKS proxy verification
│   ├── orchestrate.go        # Programmatic Nix build & Podman test runtime
│   └── justfile              # Integration test dispatcher
├── .envrc                    # Direnv integration (use flake .)
├── flake.nix                 # Unified multi-platform development environment
├── justfile                  # Root dispatcher delegating to child targets
└── README.md                 # Project introduction and quickstart guide
```

---

## 4. AI Workflow & Tooling Mandates

- **Unified Command Execution:** Do not invoke ad-hoc tool commands when a standard recipe exists in the root `justfile`:
  - `just run` — Run the full containerized browser environment on port 8080.
  - `just build` — Build the streamable container image.
  - `just cit` — Run all container integration tests (CIT).
  - `just shell` — Launch an interactive debugging shell inside the container.
  - `just test` — Run unit tests in the proxy.
  - `just check` (or `just lint`) — Run linters and format checks across all modules.
  - `just format` (or `just fmt`) — Format source files across all modules.
  - `just clean` — Clean build artifacts across all modules.
  - `just pxy <recipe>` — Delegate commands (e.g. `build`, `dev`, `test`, `generate`, `check`, `format`, `clean`) to the proxy.
  - `just img <recipe>` — Delegate commands (e.g. `run`, `build`, `push`, `shell`, `check`, `format`, `clean`) to the container image.
  - `just bws <recipe>` — Delegate commands (e.g. `build`, `check`, `format`, `clean`) to the browser derivation.
  - `just tst <recipe>` — Delegate commands (e.g. `test`, `check`, `format`) to integration testing.
- **Local-First Documentation & Symbol Lookup:** To optimize context, prioritize local tooling (local file-system symbol searches using `grep_search`, `glob`, and `read_file`) to inspect Go structs, Nix derivations, and module interfaces over external web searches.
- **Empirical Verification Mandate:** Static checks alone are insufficient. When updating proxy routing, session lifecycles, or container definitions, run unit tests (`just pxy test`) or integration suites (`just cit`) to confirm behavioral correctness.

---

## 5. Development Conventions

### Code Commenting Style & Noise Reduction

- **Comment-Light Philosophy (Why over What):** Write comments _only_ when explaining non-obvious workarounds, protocol edge cases, or concurrency boundaries.
- **No Declarative/Markup Noise:** Never add HTML, CSS, or Go comments that simply restate self-documenting code.
- **No Visual Section Separators:** Never use bulky separator comments (e.g. avoid `// ==================== ROUTER ====================`).
- **No Standard Control Flow Narration:** Do not narrate basic programming steps line-by-line (e.g. avoid `// check if err is nil`).
- **Sentence-Style Formatting & Terminal Punctuation:** Write necessary comments as clean, descriptive sentences ending with proper terminal punctuation (e.g. `// Intercept destructive commands to prevent client teardown.`). Standalone comments on their own line must end with a period.

### Go Middleware Development (`pxy/` & `tst/`)

- **Compile-Time Dependency Injection (Google Wire):** Dependencies are injected at compile time via Google Wire. Do not write manual wiring code inside `wire_gen.go`. Whenever constructors or providers change, update `wire.go` and regenerate with `just pxy generate` (or `go generate ./...`).
- **Google AIP-Compliant API Design:** Endpoints follow Google AIP resource conventions with colon-delimited custom methods (`GET /v1/browsers/{browser_id}:connect` and `GET /v1/browsers/{browser_id}:vnc`). Use `RewriteWrapper` in `pxy/internal/service/rewrite.go` to transparently rewrite colons to slashes before the Gin router evaluates paths.
- **Concurrency & Thread Safety:** The `BrowserManager` is accessed concurrently by multiple HTTP/WebSocket connections. Mutex locks and atomic operations (`sync/atomic`) must guard instance maps, port allocation, and reference counts (`RefCount`). Ensure releases cannot trigger double-close panics or leak orphan processes.
- **Destructive Command Interception:** The proxy's WebSocket handler (`ProxyWebSocket`) must intercept destructive automation commands (e.g. `Browser.close`) and return synthetic success responses. Client drivers must not terminate multi-tenant or shared browser processes.
- **Structured Logging:** Use `log/slog` with `slogctx` (`github.com/veqryn/slog-context`). Pass `ctx` to all logging calls so that trace metadata and request identifiers persist across asynchronous boundaries.

### Container & Nix Development (`img/` & `bws/`)

- **Strict Unprivileged Principle:** All container processes (Cage, D-Bus, PipeWire, wayvnc, pxy) must execute as the unprivileged user `surf:surf`. Never introduce requirements for root capabilities, `CAP_SYS_ADMIN`, or host device nodes.
- **Supervision Structure (`s6-overlay`):** Keep container services modular in `img/modules/`. One-time environment preparations (e.g., timezone sync, runtime directories) belong in `s6oneshot`, while persistent daemons belong in `s6service`.
- **Bit-for-Bit Determinism:** Derivations must remain purely declarative. Avoid non-deterministic network fetches or unpinned dependencies during build phases.

---

## 6. Reference Material

- **System Architecture & Design Rationale:** See [`doc/ARCHITECTURE.md`](doc/ARCHITECTURE.md) for detailed topology diagrams, lifecycle sequences, and comprehensive technology alternative evaluations.
- **Architectural Roadmap & Ideas:** See [`doc/IDEAS.md`](doc/IDEAS.md) for planned future features (GPU virtualization, Firefox engine support, profile pooling, WebRTC streaming).
- **Product Mission & Philosophy:** See [`doc/PROJECT.md`](doc/PROJECT.md) for high-level core philosophy and product capabilities.
