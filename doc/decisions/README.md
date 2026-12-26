# Decisions

Each decision says what was chosen for one part of Surf, and why. A decision lists its choices briefly, and links to where they are described.

Each has a Status, Area, Context, Decision, Why and Consequences. Code to change, Options considered, Notes, Deferrals and Open questions follow only if needed.

| ID | Decision | Area | Status | Summary |
| --- | --- | --- | --- | --- |
| [D-0001](0001-nix-container-packaging.md) | Nix container packaging | DELIVERY, CONTAINER | DECIDED | Build layered OCI images declaratively with Nix `dockerTools.streamLayeredImage` |
| [D-0002](0002-cage-wayland-compositor.md) | Cage Wayland compositor | CONTAINER | DECIDED | Run `cage` headless kiosk Wayland compositor inside the Container |
| [D-0003](0003-go-gateway-proxy.md) | Go gateway proxy | OVERVIEW, API | DECIDED | Implement the single-port Gateway (`pxy`) in Go |
| [D-0004](0004-pipewire-audio-subsystem.md) | PipeWire audio subsystem | CONTAINER | DECIDED | Run PipeWire, WirePlumber and `pipewire-pulse` with virtual audio sinks |
| [D-0005](0005-dual-vnc-and-cdp-viewing.md) | Dual VNC and CDP viewing | APP, CONTAINER | DECIDED | Pair `wayvnc` RFB-over-WebSocket Desktop View with CDP screencast Page View |
| [D-0006](0006-s6-overlay-supervision.md) | s6-overlay supervision | CONTAINER, OPERATIONS | DECIDED | Supervise container oneshots and long-running daemons with `s6-overlay` |
| [D-0007](0007-stock-ungoogled-chromium.md) | Stock ungoogled-chromium | CONTAINER | DECIDED | Ship stock `pkgs.ungoogled-chromium` without custom C++ spoofing patches for v1 |
| [D-0008](0008-rootless-container-surf-user.md) | Rootless container and surf user | CONTAINER | DECIDED | Start s6 as container UID 0, drop app services to `surf` and run D-Bus session bus |
| [D-0009](0009-runtime-config-and-auth.md) | Runtime configuration and authentication | AUTH, OPERATIONS | DECIDED | Support optional shared-secret auth and env-var overrides with optional JSON config |
| [D-0010](0010-x86-64-linux-target.md) | Target x86_64-linux only | DELIVERY | DECIDED | Build and publish the flake and Container image for `x86_64-linux` only |
| [D-0011](0011-cockpit-and-vnc-scope.md) | Cockpit and VNC scope for the first release | Product | DECIDED | Keep Cockpit, Page View with URL navigation and local `noVNC` container-level Desktop View |
| [D-0012](0012-aip-http-websocket-api.md) | AIP-style HTTP and WebSocket API | API | DECIDED | Use `/v1/` routes with `:connect` and `:vnc` custom methods rewritten by `RewriteWrapper` |
| [D-0013](0013-go-libraries-and-portal-stack.md) | Go libraries and portal stack | API, APP, SOURCE | DECIDED | Use Gin, Wire, `gorilla/websocket`, Prometheus/`slog`, Kong, `graterm`, Templ and HTMX |
| [D-0014](0014-browser-level-cdp-endpoint.md) | Browser-level CDP endpoint | API, SESSIONS | DECIDED | Tunnel `:connect` to `/json/version` and intercept `Browser.close` for safe sharing |
| [D-0015](0015-session-lifecycle-and-storage.md) | Session lifecycle and storage | STORAGE, SESSIONS | DECIDED | Manage lazy ref-counted Sessions with pinning, ephemeral scratch and exclusive Profiles |
| [D-0016](0016-repository-tooling-and-commits.md) | Repository tooling and commits | SOURCE, DELIVERY | DECIDED | Use Nix dev shell, direnv, `just`, OpenSpec and three-letter Conventional Commits |
| [D-0017](0017-podman-container-integration-tests.md) | Podman container integration tests | SOURCE, DELIVERY | DECIDED | Run Podman CIT from `tst/` and lightweight `just check` verification in GitHub Actions |
