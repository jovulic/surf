## ADDED Requirements

### Requirement: Self-contained local noVNC and zero external CDN assets
The Gateway SHALL embed vendored `noVNC` `1.7.0` (`core/` and `vendor/pako/`) under `pxy/internal/portal/static/novnc/` and serve all nested modules publicly under `/portal/static/novnc/`. `layout.templ` and `vnc_viewer.html` SHALL import `/portal/static/novnc/core/rfb.js`, and rendered pages (`/`, `/login`, `/cdp`, `/vnc`) SHALL contain zero `cdn.jsdelivr.net` or external asset URLs. A local SVG favicon SHALL be served at `/portal/static/favicon.svg` and publicly at `GET /favicon.ico` returning HTTP `200`, per [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md) and [/doc/engineering/05_APP.md#serving](/doc/engineering/05_APP.md#serving) (`C-01`, `T-02`).

#### Scenario: Rendered pages and static server serve local noVNC and favicon offline
- **WHEN** a client fetches `/`, `/login`, `/cdp`, `/vnc`, `/favicon.ico`, `/portal/static/favicon.svg`, `/portal/static/novnc/core/rfb.js` and `/portal/static/novnc/vendor/pako/lib/zlib/inflate.js`
- **THEN** all respond HTTP `200` (with `/favicon.ico` and `/portal/static/novnc/...` reachable without authentication) and no HTML or JS template references `cdn.jsdelivr.net`

#### Scenario: Desktop View connects to container wayvnc via local noVNC
- **WHEN** an operator opens Desktop View in the Cockpit or `/vnc?id=<session>` against the running Podman Container
- **THEN** `window.RFB` loads from `/portal/static/novnc/core/rfb.js`, connects over `/v1/browsers/<session>:vnc`, and renders the Cage desktop with zero `404` requests

### Requirement: Page View URL navigation controls
Cockpit Page View and standalone `/cdp` SHALL provide Back, Forward, Reload and URL address bar (`Enter` or `Go`) controls wired over the attached CDP `sessionId` (`Page.navigate`, `Page.reload`, `Page.getNavigationHistory`, `Page.navigateToHistoryEntry`), per [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md) and [/doc/engineering/05_APP.md#requests](/doc/engineering/05_APP.md#requests) (`J-05`, `D-0014`). Schemeless host inputs SHALL be normalized with an `https://` prefix while preserving `http://`, `https://`, `about:` and `data:` URLs. The address bar SHALL synchronize with the active page URL on initial attach, top-level `Page.frameNavigated` events and `Page.navigatedWithinDocument` events (without overwriting the input while focused). Cockpit SHALL hide the navigation bar in Desktop View, and `#cdp-img` keyboard listeners SHALL never intercept keys typed into the URL input.

#### Scenario: Operator navigates, reloads and traverses history in Page View
- **WHEN** an operator types `example.com` into the Page View URL bar and presses `Enter`, then clicks Reload, Back and Forward
- **THEN** Page View sends `Page.navigate` with `url: "https://example.com"` and `sessionId`, `Page.reload` with `sessionId`, and `Page.navigateToHistoryEntry` using entries from `Page.getNavigationHistory`

#### Scenario: URL bar stays usable and hidden in Desktop View
- **WHEN** an operator focuses the URL bar and types characters, or switches Cockpit to Desktop View
- **THEN** typing modifies only the URL input (never dispatching `Input.dispatchKeyEvent`), and switching to Desktop View hides the Page View navigation bar

### Requirement: Clean Cockpit viewport lifecycle and UI ergonomics
When an attached Session is stopped (or disappears from `/portal/sessions` during an HTMX swap), Cockpit SHALL automatically detach streams, clear `#cdp-img` and `#vnc-display`, clear `#endpoint-url-text`, hide `#active-viewport` and restore the vertically centered `#empty-state` (`display: flex`). `.toast` SHALL render near the top-right clear of the CDP tray `Copy` button. `--text-muted` SHALL provide readable contrast against dark cards, and checkboxes SHALL use `color-scheme: dark` with primary `accent-color`. The empty unused stub `pxy/internal/portal/cdp/handler.go` SHALL be removed (`J-05`, [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md)).

#### Scenario: Stopping an attached Session resets Cockpit to centered empty state
- **WHEN** an operator views Session `job-42` and clicks Stop on `job-42` (or `job-42` disappears on a `/portal/sessions` poll)
- **THEN** `htmx:afterSwap` calls `cockpit.detach()`, closes the WebSocket/RFB client, clears the stale frame and endpoint URL, hides `#active-viewport`, and shows the centered `#empty-state`

#### Scenario: Toast does not obscure Copy button and unused cdp stub is removed
- **WHEN** Cockpit displays a status toast while a Session is attached
- **THEN** the toast appears in the top-right area above the viewport without covering the bottom CDP `Copy` button, and `pxy/internal/portal/cdp/handler.go` no longer exists
