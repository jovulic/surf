## 1. Browser endpoint, cleanup, ID validation and race-free BrowserManager

- [ ] 1.1 Update `pxy/internal/browser/browser.go` so `Browser.Endpoint()` reads `webSocketDebuggerUrl` from `/json/version` with a 5-second HTTP client timeout (falling back to `ws://127.0.0.1:<port>`), and `Browser.Start` calls `Shutdown` if `waitForReady` fails.
- [ ] 1.2 Update `pxy/internal/browser/manager.go` to add `ValidateID` (`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`, no `".."`), sentinel errors (`ErrInvalidID`, `ErrNotFound`, `ErrProfileInUse`, `ErrSessionConflict`), remove `ProfileConfig.ExtraArgs`, add explicit-presence flags (`ProfileSet`, `ProxyServerSet`, `HeadlessSet`, `UserAgentSet`), store `ProxyServer`/`UserAgent` on `BrowserInstance` (excluded from `ListActive()` JSON), refactor `GetOrCreate`/`Launch` with singleflight `starting` map releasing `bm.mu` across readiness polling, atomic `Pinned: true`/`RefCount: 0` creation, cancellation handling during `Terminate`/`ShutdownAll`, clamped non-negative `Release`, attach compatibility checks, ephemeral scratch cleanup on failed start, `Get(id)` and `DeleteProfile(ctx, profileID)`.
- [ ] 1.3 Update `pxy/internal/browser/browser_test.go` and `pxy/internal/browser/manager_test.go` to test `/json/version` (and timeout/fallback), failed-start process and scratch cleanup, `ValidateID`, concurrent non-blocking startup and durable Profile exclusivity across `starting` entries, atomic `Launch`, clamped `Release`, attach compatibility conflicts, `Get`, and `DeleteProfile`.
- [ ] 1.4 Run `nix develop -c just format`, `nix develop -c just check`, `nix develop -c just test -race` (or `go test -race ./...` inside `pxy/`) and confirm all pass.

## 2. REST API hardening and Page View browser-level CDP target attachment

- [ ] 2.1 Update `pxy/internal/service/service.go` and `pxy/internal/service/wire.go` to add `POST /v1/browsers`, `GET /v1/browsers/:browser_id`, `DELETE /v1/browsers/:browser_id` (`404` when absent, keeping `POST /portal/terminate` idempotent `200` for HTMX) and `DELETE /v1/profiles/:profile_id` (`409` if in use, `404` if missing), enforce ID validation and sentinel-to-HTTP mapping (`400`/`404`/`409`/`500`) across all `/v1/` and `/portal/` handlers, pass explicit-presence flags on `ProfileConfig`, and remove `extra_args` query parsing.
- [ ] 2.2 Update `pxy/internal/portal/static/cockpit.js` and `pxy/internal/portal/static/cdp_viewer.js` to attach to a page target via `Target.getTargets` (or `Target.createTarget` if none) and `Target.attachToTarget` (`flatten: true`), tagging `Page.*` and `Input.*` commands with `sessionId` and ignoring events from other sessions.
- [ ] 2.3 Update `pxy/internal/service/service_test.go` (`TestFakeChromiumHelper` serving `/json/version` plus tests for `POST /v1/browsers`, `GET /v1/browsers/:browser_id`, `DELETE /v1/browsers/:browser_id` `404`, idempotent `POST /portal/terminate`, `DELETE /v1/profiles/:profile_id` `409`/`200`/`404`, ID validation `400`, `extra_args` ignored, and `:vnc`/attach `409` mismatch conflicts).
- [ ] 2.4 Run `nix develop -c just format`, `nix develop -c just check`, `nix develop -c just test` and `nix develop -c just cit` (and smoke-check Page View rendering against a local `pxy dev` instance in the browser if available) and confirm all pass.

## 3. Update Alloy model and clear decision items

- [ ] 3.1 Update `/doc/engineering/models/sessions.als` to add `deleteProfile`, `run deleteUnusedProfile`, `assert sessionsNeverDeleteProfiles` and `assert activeSessionProfileExists`, then run `nix develop -c just model sessions` and inspect `.alloy/sessions/receipt.json` and solution files.
- [ ] 3.2 Remove resolved `## Code to change` sections from `/doc/decisions/0012-aip-http-websocket-api.md`, `/doc/decisions/0014-browser-level-cdp-endpoint.md` and `/doc/decisions/0015-session-lifecycle-and-storage.md` (and note the `extra_args` removal / `POST` status details only if needed in decisions without duplicating specs).
- [ ] 3.3 Run `nix develop -c just check` and confirm it passes.

## 4. Review before archive

- [ ] 4.1 Run the before-archive review with fresh subagents via the `review-change` skill, as `/doc/engineering/08_SOURCE.md#change-reviews` sets out, and bring all findings to the project owner.
- [ ] 4.2 Apply accepted review edits (making no commit if nothing is accepted) and confirm `nix develop -c just check` passes.
