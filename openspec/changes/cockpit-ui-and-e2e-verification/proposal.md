## Why

Cockpit and standalone `/vnc` still load `noVNC` from a broken `cdn.jsdelivr.net` URL (`404`), breaking Desktop View and violating offline self-containment. Page View has no URL bar or navigation controls, stopping an attached Session leaves the viewport stuck on a stale frame and dead CDP URL, the bottom-right toast overlaps the CDP `Copy` button, `#empty-state` is top-aligned, `--text-muted` has low contrast, unchecked checkboxes render bright white on dark cards, `/favicon.ico` returns `404`, and `pxy/internal/portal/cdp/handler.go` is an unused empty stub. This blocks [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md), [D-0005](/doc/decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md), [C-01](/doc/product/01_PRODUCT.md#constraints), [C-09](/doc/product/01_PRODUCT.md#constraints), [J-05](/doc/product/01_PRODUCT.md#journeys), [T-02](/doc/product/01_PRODUCT.md#goals) and [EP-03](/doc/engineering/02_PRINCIPLES.md#principles).

## What Changes

- Vendor `noVNC` `1.7.0` (`core/` and `vendor/pako/`) from locked `nixpkgs#novnc` into `pxy/internal/portal/static/novnc/`, update `portal.go` from `//go:embed static/*` to `//go:embed static` (so nested directories embed cleanly), and replace all `cdn.jsdelivr.net` imports in `layout.templ` and `vnc_viewer.html` with `/portal/static/novnc/core/rfb.js`.
- Add `pxy/internal/portal/static/favicon.svg` and serve it at both `/portal/static/favicon.svg` and public `GET /favicon.ico` (referencing it from `layout.templ`, `cdp_viewer.html`, and `vnc_viewer.html`).
- Remove the unused empty stub file `pxy/internal/portal/cdp/handler.go`.
- Add Page View URL navigation controls (`Back`, `Forward`, `Reload`, URL input and `Go`) in Cockpit (`dashboard.templ`, `cockpit.js`) and standalone `/cdp` (`cdp_viewer.html`, `cdp_viewer.js`), driven over the attached CDP `sessionId`.
- Auto-detach and reset the Cockpit viewport back to the centered `#empty-state` when an attached Session disappears during `/portal/sessions` HTMX swaps, move `.toast` clear of the CDP `Copy` button, improve `--text-muted` contrast, and style dark-theme checkboxes (`color-scheme: dark` and `accent-color`).
- Add Go HTTP tests plus an automated Page View CDP client test harness (covering target attachment, pre-attach gating, nav controls, detach, and viewport reset) and verify live Cockpit + Desktop View (`noVNC` -> `wayvnc`) in a real browser against `just pxy dev` and the built Podman image.
- Clear `## Code to change` in `D-0011` and `D-0013` once implemented.

## Capabilities

### New Capabilities
- `cockpit-ui`: Self-contained embedded Cockpit and standalone viewers with local `noVNC`, Page View URL navigation controls, clean viewport teardown, and offline UI polish.

### Modified Capabilities
- None.

## Impact

- `pxy/internal/portal/static/novnc/`, `pxy/internal/portal/static/favicon.svg`, `cockpit.css`, `cockpit.js`, `cdp_viewer.html`, `cdp_viewer.js`, `vnc_viewer.html`
- `pxy/internal/portal/templates/layout.templ`, `dashboard.templ`, `sessions.templ` (and regenerated `*_templ.go`)
- `pxy/internal/portal/portal.go`, delete `pxy/internal/portal/cdp/handler.go`
- `pxy/internal/service/wire.go`, `pxy/internal/service/service_test.go`
- `/doc/decisions/0011-cockpit-and-vnc-scope.md`, `/doc/decisions/0013-go-libraries-and-portal-stack.md`
