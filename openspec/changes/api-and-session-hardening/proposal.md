## Why

The Gateway still omits `POST /v1/browsers`, `GET /v1/browsers/{id}` and `DELETE /v1/profiles/{id}`, accepts unvalidated Session and Profile IDs, passes arbitrary `extra_args` to Chromium, dials a single page target from `/json/list` instead of browser-level `/json/version`, and contains `BrowserManager` lifecycle races (`Launch` lock gap, negative `RefCount` on pinned `Release`, unvalidated attach mismatches, `bm.mu` held across 15s startup polling, and leaked child processes or scratch dirs on failed start). In addition, `sessions.als` does not yet model explicit Profile deletion. This blocks [D-0012](/doc/decisions/0012-aip-http-websocket-api.md), [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md), [D-0015](/doc/decisions/0015-session-lifecycle-and-storage.md), [C-01](/doc/product/01_PRODUCT.md#constraints), [C-03](/doc/product/01_PRODUCT.md#constraints), [C-04](/doc/product/01_PRODUCT.md#constraints), [C-05](/doc/product/01_PRODUCT.md#constraints), [C-06](/doc/product/01_PRODUCT.md#constraints), [C-07](/doc/product/01_PRODUCT.md#constraints), [J-01](/doc/product/01_PRODUCT.md#journeys), [J-02](/doc/product/01_PRODUCT.md#journeys), [J-03](/doc/product/01_PRODUCT.md#journeys), [J-05](/doc/product/01_PRODUCT.md#journeys) and [EP-02](/doc/engineering/02_PRINCIPLES.md#principles).

## What Changes

- Add `ValidateID` allowlist (`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`, rejecting `".."`) and typed sentinel errors (`ErrInvalidID`, `ErrNotFound`, `ErrProfileInUse`, `ErrSessionConflict`) in `pxy/internal/browser/`.
- Refactor `BrowserManager` to track in-flight starts in a `starting` map (releasing `bm.mu` during Chromium readiness polling while enforcing exclusive durable `ProfileID` across active and starting Sessions), set `Pinned: true` and `RefCount: 0` atomically in `Launch`, clamp `Release` at zero, reject incompatible explicit attach parameters, kill Chromium and remove newly created ephemeral scratch directories on failed start, add `Get(id)` and `DeleteProfile(ctx, profileID)`, and remove `ProfileConfig.ExtraArgs`.
- Switch `Browser.Endpoint()` to `/json/version` with a bounded 5s HTTP client timeout, and update `cockpit.js` and `cdp_viewer.js` to attach to a page target via `Target.getTargets` / `Target.createTarget` / `Target.attachToTarget` (`flatten: true`) so Page View keeps working over the browser-level socket.
- Add `POST /v1/browsers`, `GET /v1/browsers/:browser_id` and `DELETE /v1/profiles/:profile_id` (`409` if held by active or starting Session, `404` if missing), return `404` on `DELETE /v1/browsers/:browser_id` when missing (keeping `POST /portal/terminate` idempotent `200` for HTMX), enforce ID validation across all `/v1/` and `/portal/` handlers, and remove `extra_args` query parsing.
- Update `/doc/engineering/models/sessions.als` with `deleteProfile` and refined assertions, verify with `just model sessions`, and clear `## Code to change` in `D-0012`, `D-0014` and `D-0015`.

## Capabilities

### New Capabilities
- `api-and-session-hardening`: Strict identifier validation, complete `/v1/` browser and profile REST endpoints, race-free non-blocking `BrowserManager` lifecycle, browser-level CDP endpoint wiring with Page View target attachment, and `sessions.als` Profile deletion verification.

### Modified Capabilities
- None.

## Impact

- `pxy/internal/browser/browser.go`, `pxy/internal/browser/browser_test.go`, `pxy/internal/browser/manager.go`, `pxy/internal/browser/manager_test.go`
- `pxy/internal/service/service.go`, `pxy/internal/service/wire.go`, `pxy/internal/service/service_test.go`
- `pxy/internal/portal/static/cockpit.js`, `pxy/internal/portal/static/cdp_viewer.js`
- `/doc/engineering/models/sessions.als`, `/doc/decisions/0012-aip-http-websocket-api.md`, `/doc/decisions/0014-browser-level-cdp-endpoint.md`, `/doc/decisions/0015-session-lifecycle-and-storage.md`
