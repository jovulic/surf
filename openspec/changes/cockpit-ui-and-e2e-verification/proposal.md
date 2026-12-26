## Why

Cockpit and standalone `/vnc` still load `noVNC` from a broken `cdn.jsdelivr.net` URL (`404`), breaking Desktop View and violating offline self-containment. Page View has no URL bar or navigation controls, stopping an attached Session leaves the viewport stuck on a stale frame and dead CDP URL, the bottom-right toast overlaps the CDP `Copy` button, `#empty-state` is top-aligned, `--text-muted` has low contrast, unchecked checkboxes render bright white on dark cards, `/favicon.ico` returns `404`, and `pxy/internal/portal/cdp/handler.go` is an unused empty stub. This blocks [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md), [D-0005](/doc/decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md), [C-01](/doc/product/01_PRODUCT.md#constraints), [C-09](/doc/product/01_PRODUCT.md#constraints), [J-05](/doc/product/01_PRODUCT.md#journeys), [T-02](/doc/product/01_PRODUCT.md#tenets) and [EP-03](/doc/engineering/02_PRINCIPLES.md#principles).

## What Changes

- Vendor `noVNC` `1.7.0` (`core/`, `vendor/pako/`, `LICENSE.txt`, `AUTHORS`, and `docs/LICENSE.MPL-2.0`) from locked `nixpkgs#novnc.src` into `pxy/internal/portal/static/novnc/`, update `portal.go` from `//go:embed static/*` to `//go:embed static` (so nested directories embed cleanly), add `Cache-Control: public, max-age=3600` on `/portal/static/` and `/favicon.ico`, lazily `import("/portal/static/novnc/core/rfb.js")` in Cockpit `connectVNC()`, and replace the `cdn.jsdelivr.net` import in `vnc_viewer.html` with `/portal/static/novnc/core/rfb.js`.
- Add `pxy/internal/portal/static/favicon.svg` and serve it at both `/portal/static/favicon.svg` and public `GET /favicon.ico` via `h.portal.ServeFavicon` (referencing it from `layout.templ`, `cdp_viewer.html`, and `vnc_viewer.html`).
- Remove the unused empty stub file `pxy/internal/portal/cdp/handler.go`.
- Extract shared vanilla `pxy/internal/portal/static/cdp_client.js` (used by both Cockpit and standalone `/cdp`), and add Page View URL navigation controls (`#cdp-nav-bar`: `#cdp-back`, `#cdp-forward`, `#cdp-reload`, `#cdp-url-form`, `#cdp-url-input`, `#cdp-go`, initially `disabled`) driven over the attached CDP `sessionId`.
- Bind `htmx:beforeRequest`/`htmx:afterSwap` on `document` with stale-poll protection to auto-detach and reset the Cockpit viewport back to the centered `#empty-state` (`display: flex`) when an attached Session disappears, guard async WS/RFB/timer callbacks with a monotonic connection token, explain headless `409 Conflict` on Desktop View activation, move `.toast` to `bottom: 84px; right: 24px; pointer-events: none;` with timer cancellation, improve `--text-muted` contrast, and style dark-theme checkboxes (`color-scheme: dark` and `accent-color`).
- Add `pkgs.nodejs` to `flake.nix` for `just pxy test-js` (`node --test internal/portal/cdp_client_test.mjs`, invoked by `just test`), add Go HTTP tests with non-empty `conf.Service.Secret`, and verify live Cockpit + Desktop View (`noVNC` -> `wayvnc`) in a real browser against `just pxy dev` and a temp Podman container from the built image.
- Update `/doc/engineering/04_API.md`, `/doc/engineering/05_APP.md`, `/doc/engineering/07_AUTH.md`, `/doc/engineering/08_SOURCE.md`, `/doc/decisions/0016-repository-tooling-and-commits.md`, and clear `## Code to change` in `D-0011` and `D-0013` (recording the `noVNC` `1.7.0` vendored subset rationale in `D-0011`).

## Capabilities

### New Capabilities
- `cockpit-ui`: Self-contained embedded Cockpit and standalone viewers with lazy local `noVNC`, Page View URL navigation controls, clean viewport teardown, and offline UI polish.

### Modified Capabilities
- None.

## Impact

- `flake.nix`, `pxy/justfile`
- `pxy/internal/portal/static/novnc/`, `pxy/internal/portal/static/favicon.svg`, `cdp_client.js`, `cockpit.css`, `cockpit.js`, `cdp_viewer.html`, `cdp_viewer.js`, `vnc_viewer.html`
- `pxy/internal/portal/cdp_client_test.mjs`
- `pxy/internal/portal/templates/layout.templ`, `dashboard.templ`, `sessions.templ` (and regenerated `*_templ.go`)
- `pxy/internal/portal/portal.go`, delete `pxy/internal/portal/cdp/handler.go`
- `pxy/internal/service/wire.go`, `pxy/internal/service/service_test.go`
- `/doc/engineering/04_API.md`, `/doc/engineering/05_APP.md`, `/doc/engineering/07_AUTH.md`, `/doc/engineering/08_SOURCE.md`
- `/doc/decisions/0011-cockpit-and-vnc-scope.md`, `/doc/decisions/0013-go-libraries-and-portal-stack.md`, `/doc/decisions/0016-repository-tooling-and-commits.md`
