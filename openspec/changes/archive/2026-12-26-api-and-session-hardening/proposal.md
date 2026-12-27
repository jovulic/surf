## Why

The Gateway still omits `POST /v1/browsers`, `GET /v1/browsers/{id}` and `DELETE /v1/profiles/{id}`, accepts unvalidated Session and Profile IDs, passes arbitrary `extra_args` to Chromium, dials a page target from `/json/list` instead of `/json/version`, and has `BrowserManager` lifecycle races (`Launch` lock gap, negative `RefCount` on pinned `Release`, unvalidated attach mismatches, `bm.mu` held across startup/teardown, and leaked processes or profile dirs on failed start). In addition, `sessions.als` does not model Profile deletion and engineering docs need syncing. This blocks [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md), [D-0012](/doc/decisions/0012-aip-http-websocket-api.md), [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md), [D-0015](/doc/decisions/0015-session-lifecycle-and-storage.md), [C-01](/doc/product/01_PRODUCT.md#constraints), [C-03](/doc/product/01_PRODUCT.md#constraints), [C-04](/doc/product/01_PRODUCT.md#constraints), [C-05](/doc/product/01_PRODUCT.md#constraints), [C-06](/doc/product/01_PRODUCT.md#constraints), [C-07](/doc/product/01_PRODUCT.md#constraints), [J-01](/doc/product/01_PRODUCT.md#journeys), [J-02](/doc/product/01_PRODUCT.md#journeys), [J-03](/doc/product/01_PRODUCT.md#journeys), [J-05](/doc/product/01_PRODUCT.md#journeys) and [EP-02](/doc/engineering/02_PRINCIPLES.md#principles).

## What Changes

- Add `ValidateID` allowlist (`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`, rejecting `".."`) and sentinel errors (`ErrInvalidID`, `ErrNotFound`, `ErrProfileInUse`, `ErrSessionConflict`) in `pxy/internal/browser/`.
- Refactor `BrowserManager` with `AcquireOptions` pointer fields, non-blocking singleflight `starting` coordination (detached `startCtx`, waiter cancellation/retry, teardown outside `bm.mu`), non-blocking `Release`/`Terminate`/`ShutdownAll`, `deleting` guard in `DeleteProfile` (`os.Lstat` directory check), atomic `Launch` (`(*BrowserInstance, bool, error)`), clamped `Release`, strict attach compatibility, `Get(id)`, `Terminate(ctx, id) error`, cleanup of newly created ephemeral or durable dirs on any error after `os.Mkdir`, and removal of `ProfileConfig.ExtraArgs`.
- Update `Browser` with a single child-exit reaper goroutine, `waitForReady` polling `/json/version` and aborting on child exit, `Shutdown` reaping up to 2s after `SIGKILL`, `Start` calling `Shutdown` on failure, and `Endpoint()` querying `/json/version` (5s timeout).
- Add `POST /v1/browsers` (JSON pointer fields, empty body accepted, `201`/`200`, JSON-only), `GET /v1/browsers/:browser_id`, `DELETE /v1/browsers/:browser_id` (`c.Param`-only, JSON-only, `404` when absent; `/portal/terminate` stays idempotent `200`), and `DELETE /v1/profiles/:profile_id` (`409`/`404`), validate IDs with 64-char-safe auto-generated IDs (6 random bytes), and remove `extra_args` query parsing.
- Update `cockpit.js` and `cdp_viewer.js` to attach via `Target.getTargets`/`Target.createTarget`/`Target.attachToTarget` (`flatten: true`), gating pre-attach commands and handling handshake errors and `Target.detachedFromTarget`.
- Update `/doc/engineering/models/sessions.als` (`deleteProfile`, refined assertions) and verify via `just model sessions`; sync `/doc/engineering/04_API.md`, `/doc/engineering/06_STORAGE.md` and `/doc/engineering/12_SESSIONS.md`; trim `D-0011`, record choices and clear `## Code to change` in `D-0012`, `D-0014` and `D-0015`.

## Capabilities

### New Capabilities
- `api-and-session-hardening`: Strict identifier validation, complete `/v1/` browser and profile REST endpoints, race-free non-blocking `BrowserManager` lifecycle, and browser-level CDP endpoint wiring with Page View target attachment.

### Modified Capabilities
- None.

## Impact

- `pxy/internal/browser/browser.go`, `pxy/internal/browser/browser_test.go`, `pxy/internal/browser/manager.go`, `pxy/internal/browser/manager_test.go`
- `pxy/internal/service/service.go`, `pxy/internal/service/wire.go`, `pxy/internal/service/service_test.go`
- `pxy/internal/portal/static/cockpit.js`, `pxy/internal/portal/static/cdp_viewer.js`
- `/doc/engineering/models/sessions.als`, `/doc/engineering/04_API.md`, `/doc/engineering/06_STORAGE.md`, `/doc/engineering/12_SESSIONS.md`
- `/doc/decisions/0011-cockpit-and-vnc-scope.md`, `/doc/decisions/0012-aip-http-websocket-api.md`, `/doc/decisions/0014-browser-level-cdp-endpoint.md`, `/doc/decisions/0015-session-lifecycle-and-storage.md`
