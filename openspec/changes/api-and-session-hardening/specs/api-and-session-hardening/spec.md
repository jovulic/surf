## ADDED Requirements

### Requirement: Session and Profile identifier validation and removal of arbitrary extra_args
The Gateway and `BrowserManager` SHALL validate every Session ID (`browser_id`, `session_id`) and non-empty Profile ID (`profile_id`) against the allowlist regex `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$` and SHALL reject any identifier containing `".."`. Invalid identifiers SHALL return `browser.ErrInvalidID` internally and HTTP `400` with JSON `{"error": "..."}` across all `/v1/` and `/portal/` handlers. Arbitrary `extra_args` query-string pass-through and `ProfileConfig.ExtraArgs` SHALL be removed, per [D-0012](/doc/decisions/0012-aip-http-websocket-api.md) and [D-0015](/doc/decisions/0015-session-lifecycle-and-storage.md) (`C-03`, `C-04`).

#### Scenario: Path traversal and malformed identifiers are rejected
- **WHEN** a caller supplies `../etc`, `foo/bar`, `a..b`, `.hidden`, `id:withcolon` or a 65-character string as `browser_id`, `session_id` or `profile_id`
- **THEN** `BrowserManager` returns `ErrInvalidID` and HTTP handlers return HTTP `400` with JSON `{"error": "..."}` without touching the filesystem or launching Chromium

#### Scenario: Valid identifiers are accepted and extra_args is ignored
- **WHEN** a caller supplies `job-42`, `work.profile_1` or `a` on `:connect` or launch routes alongside `?extra_args=--disable-web-security`
- **THEN** the identifier is accepted and Chromium is never passed `--disable-web-security`

### Requirement: Complete /v1/ browser and profile REST API
The Gateway SHALL expose `POST /v1/browsers`, `GET /v1/browsers/:browser_id`, `DELETE /v1/browsers/:browser_id` and `DELETE /v1/profiles/:profile_id` alongside the existing `/v1/` routes, per [/doc/engineering/04_API.md](/doc/engineering/04_API.md) and [D-0012](/doc/decisions/0012-aip-http-websocket-api.md) (`C-01`, `C-04`). `POST /v1/browsers` SHALL accept a JSON body with optional `id`, `profile_id`, `proxy_server`, `user_agent` and `headless` (`*bool`), auto-generating `id` when omitted, applying Gateway defaults for omitted `proxy_server` and `headless`, pinning the Session, setting the `X-Session-ID` header, and returning JSON `{"name":"browsers/<id>","id":"<id>","profile_id":"<profile_id>","headless":<bool>}` with HTTP `201 Created` for a newly started Session or HTTP `200 OK` when pinning an existing compatible Session. `GET /v1/browsers/:browser_id` SHALL return the same JSON resource (`200`) or HTTP `404` when not active. `DELETE /v1/browsers/:browser_id` SHALL terminate an active Session (`200`) or return HTTP `404` when absent, while `POST /portal/terminate` remains idempotent (`200`) for HTMX. `DELETE /v1/profiles/:profile_id` SHALL remove an unused durable Profile directory (`200` `{"status":"deleted","id":"<profile_id>"}`), return HTTP `404` when absent, and return HTTP `409 Conflict` when held by an active or starting Session.

#### Scenario: Create, inspect and delete a pinned Session via /v1/browsers
- **WHEN** a caller sends `POST /v1/browsers` with `{"id":"job-42","profile_id":"work","headless":true}`, then `GET /v1/browsers/job-42`, then `DELETE /v1/browsers/job-42`, then repeats `DELETE /v1/browsers/job-42`
- **THEN** creation returns `201 Created` with `X-Session-ID: job-42` and `"name":"browsers/job-42"`, `GET` returns `200`, the first `DELETE` returns `200`, and the second `DELETE` returns `404`

#### Scenario: Delete unused Profile succeeds while active Profile returns 409
- **WHEN** a caller sends `DELETE /v1/profiles/work` while an active or starting Session holds `work`, then terminates that Session and sends `DELETE /v1/profiles/work` twice
- **THEN** the first delete returns HTTP `409 Conflict`, the second returns HTTP `200` and removes the directory, and the third returns HTTP `404`

### Requirement: Race-free Session lifecycle, non-blocking startup and attach compatibility
`BrowserManager` SHALL coordinate concurrent Session acquisition through an in-flight `starting` map while releasing `bm.mu` across Chromium readiness polling so unrelated Session operations never block on startup latency (`EP-02`, [D-0015](/doc/decisions/0015-session-lifecycle-and-storage.md)). Durable `ProfileID` exclusivity SHALL be enforced across both active and starting Sessions (`C-04`). `Launch` SHALL create and pin a new Session with `Pinned: true` and `RefCount: 0` atomically under lock without a decrement window (`C-06`). `Release` SHALL never decrement `RefCount` below `0` on pinned Sessions. Attaching to an active or starting Session SHALL succeed when optional parameters are omitted, and SHALL return `ErrSessionConflict` (HTTP `409`) when an explicitly supplied `ProfileID`, `ProxyServer`, `Headless` (including `:vnc`'s required `false`) or `UserAgent` disagrees with the running instance. If Chromium startup or readiness polling fails, `Browser.Start` SHALL shut down the spawned process group and `BrowserManager` SHALL remove any newly created ephemeral scratch directory (`C-03`).

#### Scenario: Concurrent startup does not block unrelated calls or duplicate durable Profile binding
- **WHEN** one caller starts Session `slow-1` with durable Profile `work` while readiness polling is in progress, another caller requests `ListActive()` or starts `fast-2` with an ephemeral profile, and a third caller starts `dup-1` with durable Profile `work`
- **THEN** `ListActive()` and `fast-2` complete without waiting for `slow-1`, and `dup-1` fails immediately with `ErrProfileInUse`

#### Scenario: Pinned Session Release clamps RefCount at zero and mismatch returns 409
- **WHEN** `Launch` starts pinned Session `pin-1` with `headless=true`, a client calls `Release("pin-1")` with zero active clients, and another client requests `pin-1` with `headless=false` (or opens `:vnc`)
- **THEN** `pin-1` remains active with `RefCount == 0`, and the incompatible attach fails with `ErrSessionConflict` (HTTP `409`)

#### Scenario: Failed browser startup cleans up process and ephemeral scratch directory
- **WHEN** Chromium exits or times out before becoming ready for a new Ephemeral Session
- **THEN** the spawned process group is terminated and the newly created ephemeral scratch directory is deleted

### Requirement: Browser-level CDP endpoint and Page View target attachment
`Browser.Endpoint()` SHALL request `http://127.0.0.1:<port>/json/version` using an HTTP client with a 5-second timeout and return its `webSocketDebuggerUrl` (falling back to `ws://127.0.0.1:<port>` on error or empty response), per [/doc/engineering/04_API.md#tunnels](/doc/engineering/04_API.md#tunnels) and [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md) (`C-05`, `C-07`, `J-03`). Cockpit `cockpit.js` and standalone `cdp_viewer.js` SHALL establish Page View over the browser-level `:connect` socket by querying `Target.getTargets` for a `"page"` target (creating one via `Target.createTarget` if none exists), attaching via `Target.attachToTarget` with `flatten: true`, and tagging subsequent `Page.*` and `Input.*` commands with the returned `sessionId` (`J-05`).

#### Scenario: Browser.Endpoint returns browser-level debugger URL from /json/version
- **WHEN** Chromium serves `{"webSocketDebuggerUrl":"ws://127.0.0.1:<port>/devtools/browser/abc"}` on `/json/version` and a page target on `/json/list`
- **THEN** `Browser.Endpoint()` returns `ws://127.0.0.1:<port>/devtools/browser/abc`

#### Scenario: Page View attaches to a page target over browser-level CDP
- **WHEN** Cockpit or standalone `cdp_viewer.js` connects to `/v1/browsers/job-42:connect`
- **THEN** it obtains a page target, sends `Target.attachToTarget` with `flatten: true`, and sends `Page.enable`, `Page.startScreencast`, `Page.screencastFrameAck` and `Input.*` commands with the attached `sessionId`
