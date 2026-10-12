# Surf: Remotely Accessible Browser Farm

Surf is a faithfully containerized, remotely accessible, multi-tenant web browser engine designed for high-performance automation, anti-scraping evasion, and interactive remote browser execution.

Built on Nix for deterministic reproducibility and Go for scalable orchestration, Surf decouples browser profiles into isolated, lazy-loaded virtual workspaces inside a single unprivileged container.

## Core Philosophy

Surf divides browser virtualization into two distinct layers:

1. **The Infrastructure Layer (The Truth):**
   The container’s primary job is to satisfy silent browser probing by providing a flawlessly authentic OS foundation. Rather than faking OS elements at the browser-engine level, the container runs real, unprivileged system services: a native Wayland compositor (`cage`), a functional D-Bus session bus, a PipeWire audio sink, and system typography. This ensures the browser does not crash, throw security errors, or report anomalous execution footprints when checked for platform features.

2. **The Deception Layer (The Fiction):**
   The browser engine is layered with deterministic overlays. It handles hardware and cryptographic deception—faking canvas noise, spoofing WebGL rendering to hide virtual CPUs, masking font enumerations, and removing Playwright/automation debugging signatures.

## Key Features

* **Dynamic Multi-Tenant Isolation:**
  A single Surf container runs any number of concurrent browser profiles in complete isolation. Each profile manages its own cookies, localStorage, and IndexedDB in a dedicated workspace directory.
* **Lazy-Loaded Lifecycles:**
  Browser processes only consume memory when active. A profile launches on demand upon the first connection request, and automatically executes a clean exit and teardown when the last client disconnects.
* **Standardized Connection Tunnels (`:connect`):**
  Surf exposes a unified Google AIP-compliant custom method endpoint. Clients can connect standard automated drivers (Playwright, Puppeteer, Selenium) straight over a single port (`8080`) without exposing dynamic range host ports.
* **Unprivileged Input Injection:**
  Natively handles inputs via standardized VNC protocols and Page-level CDP, avoiding the elevated container privileges (root) required by traditional `/dev/uinput` emulators.
* **Dual VNC and CDP Viewer:**
  Real-time full desktop screencasting using Wayland-native VNC (`wayvnc`) and page-level viewport screencasting using lightweight Chrome DevTools Protocol (CDP) for low-overhead, high-fidelity browser inspection.

---

## Engineering References

For detailed system topology, execution lifecycles, and component interactions, see:
* [Architectural Specification](ARCHITECTURE.md) — System topology, directory layout, tech stack, command orchestration, lifecycles, and alternatives considered.
* [Architectural Roadmap & Ideas](IDEAS.md) — Future technical roadmap and architectural backlog.


