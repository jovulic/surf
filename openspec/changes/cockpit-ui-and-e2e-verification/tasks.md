## 1. Vendor local noVNC, add favicon and remove unused cdp stub

- [ ] 1.1 Copy `core/` and `vendor/pako/` (including license files) from locked `nixpkgs#novnc` (`1.7.0`) into `pxy/internal/portal/static/novnc/`, add `pxy/internal/portal/static/favicon.svg`, and remove the empty stub `pxy/internal/portal/cdp/handler.go` (and directory).
- [ ] 1.2 Update `pxy/internal/portal/portal.go` (`//go:embed static` and `ServeFavicon`), `pxy/internal/service/wire.go` (public `GET /favicon.ico`), `pxy/internal/portal/templates/layout.templ`, `pxy/internal/portal/static/vnc_viewer.html` and `pxy/internal/portal/static/cdp_viewer.html` to reference `/portal/static/novnc/core/rfb.js` and `/portal/static/favicon.svg` with zero `cdn.jsdelivr.net` URLs. Regenerate `*_templ.go` via `nix develop -c just pxy generate`.
- [ ] 1.3 Add HTTP tests in `pxy/internal/service/service_test.go` verifying `/`, `/login`, `/cdp`, `/vnc`, `/favicon.ico`, `/portal/static/favicon.svg`, `/portal/static/novnc/core/rfb.js` and `/portal/static/novnc/vendor/pako/lib/zlib/inflate.js` return `200` (with `/favicon.ico` and `/portal/static/...` public under auth) and zero `cdn.jsdelivr.net` references exist.
- [ ] 1.4 Run `nix develop -c just format`, `nix develop -c just check` and `nix develop -c just test` and confirm all pass.

## 2. Page View URL navigation, viewport auto-detach, CSS polish and live verification

- [ ] 2.1 Add `#cdp-nav-bar` (`Back`, `Forward`, `Reload`, `#cdp-url-input`, `Go`) to `pxy/internal/portal/templates/dashboard.templ` and `pxy/internal/portal/static/cdp_viewer.html`, and wire CDP navigation/history sync (`Page.navigate`, `Page.reload`, `Page.getNavigationHistory`, `Page.navigateToHistoryEntry`, `Page.frameNavigated`, `Page.navigatedWithinDocument`), URL normalization, nav visibility toggle across Page View / Desktop View, and `#sessions-container` `htmx:afterSwap` auto-detach reset in `pxy/internal/portal/static/cockpit.js` and `pxy/internal/portal/static/cdp_viewer.js`. Regenerate `*_templ.go` via `nix develop -c just pxy generate`.
- [ ] 2.2 Update `pxy/internal/portal/static/cockpit.css` (and `pxy/internal/portal/templates/sessions.templ` if needed) to reposition `.toast` clear of the CDP `Copy` button (`top: 64px; right: 24px; pointer-events: none;`), vertically center `#empty-state` (`display: flex`), improve `--text-muted` contrast (`#94a3b8`), style dark checkboxes (`color-scheme: dark; accent-color: var(--primary);`), and style `#cdp-nav-bar`.
- [ ] 2.3 Add automated Go HTML assertions in `pxy/internal/service/service_test.go` for `#cdp-nav-bar` and an automated Page View CDP client test verifying target attach, `flatten: true`, pre-attach gating, `sessionId` tagging, event filtering, URL normalization, nav controls, RPC error fallback, and `Target.detachedFromTarget`.
- [ ] 2.4 Run `nix develop -c just format`, `nix develop -c just check`, `nix develop -c just test` and `nix develop -c just cit`. Verify live in the browser against `just pxy dev` (Cockpit `/login`, Page View URL bar/back/forward/reload, Stop auto-detach reset, toast placement, centered empty state, favicon, zero `404`s) and against a temp Podman container built from the current image (verifying local `noVNC` Desktop View connects to `wayvnc` cleanly), stopping both afterward.

## 3. Update decisions

- [ ] 3.1 Remove the resolved `## Code to change` sections from `/doc/decisions/0011-cockpit-and-vnc-scope.md` and `/doc/decisions/0013-go-libraries-and-portal-stack.md`, and verify `/doc/engineering/05_APP.md` matches the built UI (no changes expected).
- [ ] 3.2 Run `nix develop -c just check` and confirm it passes.

## 4. Review before archive

- [ ] 4.1 Run the before-archive review with fresh subagents via the `review-change` skill, as `/doc/engineering/08_SOURCE.md#change-reviews` sets out, and bring all findings to the project owner.
- [ ] 4.2 Apply accepted review edits (making no commit if nothing is accepted) and confirm `nix develop -c just check` passes.
