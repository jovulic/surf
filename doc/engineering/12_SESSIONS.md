This file describes the Session lifecycle and protocol-proxying mechanism inside `pxy/internal/browser/`. It covers acquiring Sessions, provisioning Chromium, proxying CDP and VNC traffic, and releasing or shutting down instances.

## At a glance

`BrowserManager` serves as the single lifecycle owner for every Chromium process inside a Container, guaranteeing lazy creation, exclusive durable Profile binding, safe multi-client sharing and clean teardown (C-03, C-04, C-05, C-06, C-07, C-08, J-01, J-02, J-03, J-05, EP-02). Formal state invariants are checked in [sessions.als](models/sessions.als). This diagram shows the four steps of a Session lifecycle.

```mermaid
flowchart LR
  Acquire["1. Acquire"] --> Provision["2. Provision"]
  Provision --> Proxy["3. Proxy"]
  Proxy --> Release["4. Release and teardown"]
```

Each step reads and updates the Gateway's active Session registry and storage state.

| Step | Reads | Writes |
| --- | --- | --- |
| Acquire | Active Sessions, Profile bindings | Client reference count or pin flag |
| Provision | Launch config, default Upstream Proxy | Storage dir, loopback port, Chromium process |
| Proxy | Chromium CDP endpoint or `wayvnc` port | WebSocket frames and intercepted responses |
| Release and teardown | Reference count, pin flag | Process exit, registry entry, scratch dir |

## Acquire

When a client connects to `job-42`, `BrowserManager.GetOrCreate` looks up `job-42` under the registry lock ([D-0015](../decisions/0015-session-lifecycle-and-storage.md)). Concurrent cold starts for the same ID coordinate through a non-blocking singleflight `starting` entry with a detached startup context so readiness polling never blocks unrelated Sessions. If `job-42` is already active or starting and compatible with the explicitly requested parameters, the caller attaches safely and reuses the running instance (C-05). If a new Session requests a durable Profile such as `shopping` held by another active, starting, terminating or deleting operation, acquisition fails immediately (C-04). Operator `Launch` requests mark the Session as pinned atomically without leaving a dangling reference count (C-06). `Terminate` and `ShutdownAll` cancel in-flight starts and wait for teardown outside the registry lock.

## Provision

For a new Session, `BrowserManager` allocates a free loopback TCP port and chooses either temporary scratch storage under `os.TempDir()` or the durable Profile directory under `~/.config/surf/profiles/` by default unless overridden via [OPERATIONS](10_OPERATIONS.md#infrastructure) (C-03, C-04, [STORAGE](06_STORAGE.md)). It builds Chromium flags for Wayland (`--ozone-platform=wayland`), remote debugging port, `--user-data-dir`, optional headless mode and the effective Upstream Proxy such as `http://proxy.example:8080` (C-08). Each browser launches in its own process group (`Setpgid`) so teardown reaps helper subprocesses cleanly. Readiness polling runs against the local CDP HTTP endpoint until Chromium responds, removing newly created scratch or durable Profile directories if startup fails.

## Proxy

Once acquired, `:connect` requests dial Chromium's browser-level WebSocket URL from `/json/version` (C-07, [D-0014](../decisions/0014-browser-level-cdp-endpoint.md)) and run `ProxyWebSocket` in Go ([D-0003](../decisions/0003-go-gateway-proxy.md)). Two goroutines shuttle frames bidirectionally while inspecting client JSON text messages. Whenever a client sends `Browser.close` or `browser.close`, the proxy returns a synthetic empty JSON-RPC result directly to that client instead of forwarding the command, keeping the shared browser alive (C-05).

Requests to `:vnc` require headful execution (returning `409` Conflict when attaching to an active or starting headless Session) and bridge binary WebSocket frames to the Container's single `wayvnc` server on `127.0.0.1:5900` ([D-0005](../decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0011](../decisions/0011-cockpit-and-vnc-scope.md), [D-0015](../decisions/0015-session-lifecycle-and-storage.md)).

## Release and teardown

When a client disconnects, `BrowserManager.Release` decrements the Session's reference count without letting pinned zero-client Sessions go negative (C-06, [D-0015](../decisions/0015-session-lifecycle-and-storage.md)). An unpinned Session whose count reaches zero enters shutdown. Explicit `Terminate` and Gateway `ShutdownAll` stop pinned and unpinned Sessions alike. Shutdown sends `SIGTERM` to the browser's process group, waits briefly before sending `SIGKILL`, removes Ephemeral Session scratch directories (C-03), keeps durable Profiles intact (C-04) and deletes the Session entry. These transitions match [sessions.als](models/sessions.als).

## Decisions

These decisions govern Session orchestration and protocol proxying.

- [D-0003 Go gateway proxy](../decisions/0003-go-gateway-proxy.md)
- [D-0005 Dual VNC and CDP viewing](../decisions/0005-dual-vnc-and-cdp-viewing.md)
- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md)
- [D-0014 Browser-level CDP endpoint](../decisions/0014-browser-level-cdp-endpoint.md)
- [D-0015 Session lifecycle and storage](../decisions/0015-session-lifecycle-and-storage.md)
