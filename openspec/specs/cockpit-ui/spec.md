# cockpit-ui Specification

## Purpose
TBD - created by archiving change cockpit-ui-and-e2e-verification. Update Purpose after archive.
## Requirements
### Requirement: Self-contained local noVNC and zero external CDN assets
The Gateway SHALL embed vendored `noVNC` `1.7.0` (`core/`, `vendor/pako/`, `LICENSE.txt`, `AUTHORS`, and `docs/LICENSE.MPL-2.0`) under `pxy/internal/portal/static/novnc/` and serve all nested static assets publicly under `/portal/static/` with `Cache-Control: public, max-age=3600`. Cockpit (`/` and `/login`) SHALL NOT eagerly import `noVNC`; Cockpit SHALL dynamically import `/portal/static/novnc/core/rfb.js` only when activating Desktop View on a headful Session. Standalone `/vnc` SHALL import `/portal/static/novnc/core/rfb.js`. Rendered pages (`/`, `/login`, `/cdp`, `/vnc`) SHALL contain `<link rel="icon" type="image/svg+xml" href="/portal/static/favicon.svg">` and zero `cdn.jsdelivr.net` or external asset URLs in `src`, `href`, or ES `import` statements. A local SVG favicon SHALL be served at `/portal/static/favicon.svg` and publicly at `GET /favicon.ico` returning HTTP `200` (`image/svg+xml`, `Cache-Control: public, max-age=3600`), per [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md) and [/doc/engineering/05_APP.md#serving](/doc/engineering/05_APP.md#serving) (`C-01`, `T-02`).

#### Scenario: Rendered pages and static server serve local noVNC and favicon offline
- **WHEN** a client requests `/login`, `/favicon.ico`, `/portal/static/favicon.svg`, `/portal/static/cdp_client.js`, `/portal/static/novnc/core/rfb.js` and `/portal/static/novnc/vendor/pako/lib/zlib/inflate.js` without authentication (while a shared secret is configured), and fetches `/`, `/cdp` and `/vnc` with authentication
- **THEN** all return HTTP `200` (with `Cache-Control: public, max-age=3600` on `/favicon.ico` and `/portal/static/...`), unauthenticated HTML GETs to `/`, `/cdp` and `/vnc` redirect `302` to `/login`, all four pages include the local SVG favicon `<link>` with zero external asset URLs in `src`/`href`/`import`, `/` and `/login` do not eagerly import `novnc/core/rfb.js`, and `/vnc` imports `/portal/static/novnc/core/rfb.js`

#### Scenario: Desktop View connects to container wayvnc via local noVNC
- **WHEN** an operator opens Desktop View in the Cockpit (for a headful Session) or `/vnc?id=<session>` against a running Container
- **THEN** `noVNC` loads lazily from `/portal/static/novnc/core/rfb.js`, connects over `/v1/browsers/<session>:vnc`, and renders the Cage desktop with zero `404` requests and zero console errors on localhost or TLS origins

#### Scenario: Desktop View on a headless Session explains conflict clearly
- **WHEN** an operator switches Cockpit to Desktop View while attached to a headless Session
- **THEN** Cockpit hides `#cdp-nav-bar`, skips opening a `:vnc` WebSocket, and explains that Desktop View requires a headful Session (`409 Conflict`) rather than blaming `wayvnc`, with a button to return to Page View

### Requirement: Page View URL navigation controls
Cockpit Page View and standalone `/cdp` SHALL provide `#cdp-nav-bar` containing `#cdp-back`, `#cdp-forward`, `#cdp-reload`, `#cdp-url-form`, `#cdp-url-input` and `#cdp-go` (all five interactive controls initially `disabled`), driven by the shared client over the attached CDP `sessionId` (`Page.navigate`, `Page.reload`, `Page.getNavigationHistory`, `Page.navigateToHistoryEntry`), per [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md) and [/doc/engineering/05_APP.md#requests](/doc/engineering/05_APP.md#requests) (`J-05`, `D-0014`). Schemeless host inputs SHALL be normalized with an `https://` prefix while preserving `http://`, `https://`, `about:` and `data:` URLs (case-insensitive), and submitting an empty or whitespace-only URL SHALL return early without sending `Page.navigate`. Submitting `#cdp-url-form` SHALL blur `#cdp-url-input`. The client SHALL synchronize `#cdp-url-input` (without overwriting it while focused) and Back/Forward `disabled` states on initial attach, top-level `Page.frameNavigated` (`!frame.parentId`), and `Page.navigatedWithinDocument`, strictly guarded by `sessionId` and a monotonic history request sequence ID so out-of-order replies are ignored. Navigation RPC errors (`msg.error`) and navigation failures (`msg.result.errorText`) SHALL be surfaced to the operator, except transient Chromium `"Not attached to an active page"` errors on `Page.getNavigationHistory`, which the client SHALL silently retry up to 2 times (default 150 ms delay, cancelled on detach or close) before surfacing an error. Cleanup, detach, and `Target.detachedFromTarget` (only while a target `sessionId` is attached) SHALL clear `#cdp-url-input` and disable all five navigation controls. Cockpit SHALL hide `#cdp-nav-bar` in Desktop View, and `#cdp-img` keyboard listeners SHALL never intercept keys typed into `#cdp-url-input`.

#### Scenario: Operator navigates, reloads and traverses history in Page View
- **WHEN** an operator types `example.com` into `#cdp-url-input` and presses `Enter`, then clicks `#cdp-reload`, `#cdp-back` and `#cdp-forward`
- **THEN** `#cdp-url-input` blurs on submit, Page View sends `Page.navigate` with `url: "https://example.com"` and `sessionId`, `Page.reload` with `sessionId`, and `Page.navigateToHistoryEntry` using bounds-checked entries from `Page.getNavigationHistory`

#### Scenario: URL bar stays usable, ignores stale replies and hides in Desktop View
- **WHEN** an operator focuses `#cdp-url-input` and types characters, receives an out-of-order `Page.getNavigationHistory` reply or a `Page.frameNavigated` event from a sub-frame or different `sessionId`, or switches Cockpit to Desktop View
- **THEN** typing modifies only `#cdp-url-input` (never dispatching `Input.dispatchKeyEvent`), stale/foreign events and out-of-order history replies do not clobber the URL bar or Back/Forward buttons, and switching to Desktop View hides `#cdp-nav-bar`

#### Scenario: Empty URL submission, navigation error and target detach
- **WHEN** an operator submits an empty URL, a `Page.navigate` reply returns `msg.error` or `msg.result.errorText`, or `Target.detachedFromTarget` arrives for the attached `sessionId`
- **THEN** empty submission sends no command, navigation errors are surfaced via toast or log, and detach clears `#cdp-url-input` and disables `#cdp-back`, `#cdp-forward`, `#cdp-reload`, `#cdp-url-input` and `#cdp-go`

### Requirement: Clean Cockpit viewport lifecycle and UI ergonomics
Cockpit SHALL listen for `htmx:beforeRequest` and `htmx:afterSwap` on `document` (safe when `cockpit.js` loads in `<head>`). When an attached Session disappears from `/portal/sessions` during an HTMX swap—unless the swap came from a `/portal/sessions` poll started before the most recent `attach()`—Cockpit SHALL automatically call `detach()`, while swaps triggered by `POST /portal/terminate` SHALL always detach if the active Session is absent. `detach()` SHALL cancel pending WebSocket/RFB/timer callbacks via a monotonic connection token, close the active CDP client and RFB instance, clear `#cdp-img`, `#vnc-display`, `#active-profile-label`, `#endpoint-url-text` and `#cdp-url-input`, disable `#cdp-nav-bar` controls, hide `#active-viewport`, and restore the vertically centered `#empty-state` (`display: flex`). `.toast` SHALL render at `bottom: 84px; right: 24px;` with `pointer-events: none` and cancel any prior hide timer so it never covers the bottom CDP `Copy` button or top toolbar/nav controls. `--text-muted` SHALL provide readable contrast (`#94a3b8`) across templates and scripts with no hardcoded `#6b7280`, and checkboxes SHALL use `color-scheme: dark` with primary `accent-color` (`J-05`, [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0013](/doc/decisions/0013-go-libraries-and-portal-stack.md)).

#### Scenario: Stopping an attached Session resets Cockpit to centered empty state
- **WHEN** an operator views Session `job-42` and clicks Stop on `job-42` (or `job-42` disappears on a `/portal/sessions` poll started after `attach()`)
- **THEN** `htmx:afterSwap` calls `cockpit.detach()`, closes the WebSocket/RFB client, clears stale frames, `#active-profile-label`, `#endpoint-url-text` and `#cdp-url-input`, disables `#cdp-nav-bar`, hides `#active-viewport`, and shows the centered `#empty-state` (`display: flex`)

#### Scenario: Stale poll and async callbacks do not corrupt a newly attached Session
- **WHEN** an operator attaches to a newly launched Session while an earlier `/portal/sessions` poll or an older WebSocket/RFB connection timer is still in flight
- **THEN** the stale poll swap does not detach the newly attached Session, and callbacks from the superseded connection token are ignored

#### Scenario: Toast floats clear of toolbar and CDP Copy button
- **WHEN** Cockpit displays back-to-back status toasts while a Session is attached
- **THEN** `.toast` appears at `bottom: 84px; right: 24px` with `pointer-events: none` (clearing both the top toolbar/nav bar and the bottom CDP `Copy` button), and the latest toast timer replaces the previous one

