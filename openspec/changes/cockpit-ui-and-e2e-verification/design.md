## Context

All backend container, config, auth, API and session-lifecycle hardening changes are archived. What remains for the embedded Cockpit and viewers (`D-0011`, `D-0013`) is removing the broken `cdn.jsdelivr.net` `noVNC` import (`404`), embedding local `noVNC` assets from locked `nixpkgs#novnc`, deleting the unused `pxy/internal/portal/cdp/handler.go` stub, adding Page View URL navigation controls over browser-level CDP, auto-resetting the viewport when an attached Session stops, fixing the toast overlap / empty-state alignment / muted contrast / white checkbox / missing favicon, and adding automated client-side Page View CDP tests plus live browser Desktop View verification.

## Goals / Non-Goals

**Goals:**
- Vendor `noVNC` `1.7.0` (`core/` and `vendor/pako/`) into `pxy/internal/portal/static/novnc/` and eliminate every external CDN URL (`D-0011`, `D-0013`, `T-02`).
- Serve `/portal/static/favicon.svg` and public `GET /favicon.ico`, and delete `pxy/internal/portal/cdp/handler.go`.
- Add Page View Back/Forward/Reload/URL bar controls to Cockpit and standalone `/cdp` over the attached CDP `sessionId` (`J-05`, `D-0011`, `D-0014`).
- Reset Cockpit cleanly when an attached Session disappears on HTMX swap, reposition `.toast`, center `#empty-state`, improve `--text-muted` contrast, and style dark checkboxes.
- Verify Page View CDP behavior via automated tests (covering attachment, gating, nav controls, errors and detach) and verify live Cockpit + local `noVNC` Desktop View in a real browser against both `just pxy dev` and the built Podman image.
- Clear `## Code to change` in `D-0011` and `D-0013`.

**Non-Goals:**
- Expanding `tst/` CIT checks (`PROXY_URL`, `SURF_SECRET`, `user-init` `SURF_PROFILES_DIR`, container runtime checks) or adding CI PR workflows (final change `cit-and-ci-verification` for [D-0017](/doc/decisions/0017-podman-container-integration-tests.md)).
- Replacing Templ/HTMX or introducing a Node/npm frontend build step ([D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md)).

## Decisions

All choices align with [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md) and [/doc/engineering/05_APP.md](/doc/engineering/05_APP.md). Key implementation decisions follow:

- **Vendoring `noVNC` (`pxy/internal/portal/static/novnc/`, `pxy/internal/portal/portal.go`):** Copy `core/` (516 KB) and `vendor/pako/` (228 KB, required by `core/inflator.js` and `core/deflator.js`, including its `LICENSE`) plus `noVNC`'s top-level license if present from locked `nixpkgs#novnc` (`1.7.0`) into `pxy/internal/portal/static/novnc/`. Change `//go:embed static/*` in `portal.go` to `//go:embed static` so Go embeds all subdirectories recursively (`static/novnc/...`). Keep `RegisterStaticFS` doing `fs.Sub(staticFS, "static")` and serving `/portal/static`. Add `ServeFavicon` serving `static/favicon.svg` with `image/svg+xml` on public `GET /favicon.ico` in `wire.go`. Update `layout.templ` and `vnc_viewer.html` to import `/portal/static/novnc/core/rfb.js`. Delete empty `pxy/internal/portal/cdp/handler.go`.
- **Page View URL navigation bar (`dashboard.templ`, `cdp_viewer.html`, `cockpit.js`, `cdp_viewer.js`):** Add a compact `#cdp-nav-bar` bar (`Back`, `Forward`, `Reload`, `#cdp-url-input`, `Go`) inside `#active-viewport` (shown when `activeMode === "cdp"`, hidden when `activeMode === "vnc"`) and in `cdp_viewer.html`.
  - `normalizeUrl(raw)`: trim; if empty return `""`; if it starts with `http://`, `https://`, `about:` or `data:` (case-insensitive) return as-is; otherwise prepend `https://`.
  - `navigate(raw)`: call `Page.navigate` with `{url}` on `cdpSessionId` (`sessionScoped: true`).
  - `reload()`: call `Page.reload` with `{}` (`sessionScoped: true`).
  - `goHistory(delta)`: call `Page.getNavigationHistory` (`sessionScoped: true`), compute `idx = currentIndex + delta`, and if in bounds call `Page.navigateToHistoryEntry` (`{entryId: entries[idx].id}`, `sessionScoped: true`).
  - Sync `#cdp-url-input` (only when `document.activeElement !== urlInput`) and Back/Forward `disabled` states on initial attach (via `Page.getNavigationHistory`), top-level `Page.frameNavigated` (`!msg.params.frame.parentId`), and `Page.navigatedWithinDocument` (re-querying `Page.getNavigationHistory`).
  - Disable nav controls while `cdpSessionId === null` and keep `#cdp-img` keyboard listeners scoped strictly to `#cdp-img` (`tabIndex = 0`) so typing inside `#cdp-url-input` never fires CDP key events.
- **Viewport auto-detach and UI polish (`cockpit.js`, `cockpit.css`, `dashboard.templ`, `sessions.templ`):**
  - Register a listener for `htmx:afterSwap` on `#sessions-container` (or `document.body` checking `event.detail.target.id === "sessions-container"`). When `activeProfile` is set, query `.session-item[data-id]` inside `#sessions-container`; if `activeProfile` is missing, call `detach()` (which clears streams, `#cdp-img.src`, `#vnc-display.innerHTML`, `#endpoint-url-text.textContent`, hides `#active-viewport`, and shows `#empty-state` with `display: flex`). Note: avoid string-interpolated selector injection by iterating elements and comparing `el.getAttribute("data-id") === activeProfile`.
  - Change `detach()` to set `emptyState.style.display = "flex"` (matching CSS `.empty-state { display: flex; flex-direction: column; justify-content: center; align-items: center; flex: 1; }`).
  - Move `.toast` from `bottom: 20px; right: 20px;` to `top: 64px; right: 24px;` (and `pointer-events: none`) so it sits cleanly below the navbar and never obscures the CDP `Copy` button.
  - Update `--text-muted` from `#6b7280` to `#94a3b8` (~5.6:1 contrast on `#111827` cards and `#0b0f19` sidebar), and add `color-scheme: dark; accent-color: var(--primary);` on `input[type="checkbox"]`.
- **Automated Page View client verification:** Add a lightweight test script (run via Go `os/exec` skipping only if `node` isn't available, or executed inside `nix develop` with existing `node`? Check `flake.nix` before assuming `node` is in devShell — do NOT add global tools; if `node` is absent from `flake.nix`, use a compact test runner or add `nodejs` to `devShell` only if needed, OR drive `cockpit.js`/`cdp_viewer.js` via `go test` + existing headless Chromium CDP — wait: Chromium is already in the environment or `pxy/` tests!). Using a tiny Go check via `service_test.go` for HTTP/static/HTML assertions + checking whether `node` or `chromium` is available during Group 2 planning keeps dependencies minimal. Record exact choice cleanly in `design.md` / `tasks.md`!
- **Live browser verification:** Verify Cockpit (`/login`, `/`, Page View nav controls, Stop auto-detach, toast position, centered empty state, favicon, zero `404`s) against `just pxy dev`, AND launch the built Podman image (`just cit` image or temp container on `:18080`) to verify Desktop View (`noVNC` -> `wayvnc`) connects and renders in the real browser with zero `404`s or console errors.

## Risks / Trade-offs

- **Vendored `noVNC` size (~744 KB across ~56 JS files):** Acceptable inside the repository and embedded Go binary; preserves zero Node build step ([D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md)) and full offline reliability ([D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md)).
- **`//go:embed static` includes all files under `static/`:** Never leave stray temporary or backup files under `pxy/internal/portal/static/`.
- **`noVNC` `1.7.0` vs `1.5.0`:** `nixpkgs#novnc` ships `1.7.0` ESM `core/rfb.js`, which exports default `RFB` just like `1.5.0`. Live Podman Desktop View testing proves compatibility with `wayvnc` directly.
- **`pxy/internal/portal/cdp/handler.go` removal:** Confirm no Go file imports `pxy/internal/portal/cdp` before deleting.
