## 1. Config loading, env overrides, Desktop removal and secret log redaction

- [ ] 1.1 Update `pxy/internal/config/config.go` to add `Service.ProfilesDir`, remove `Config.Desktop`, make `configValue` optional with `SURF_CONFIG` precedence (supporting path or `"-"`), apply `PROXY_URL`, `SURF_SECRET`, `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS` and `SURF_PROFILES_DIR` overrides before validation, and implement `(Config).LogValue() slog.Value` redacting non-empty `service.secret`.
- [ ] 1.2 Make `--config` optional in `pxy/main.go` and remove the unused `desktop` stanza from `pxy/config.json`.
- [ ] 1.3 Add unit tests in `pxy/internal/config/config_test.go` covering no-config defaults, `SURF_CONFIG` override (file and stdin), all six env overrides (including case normalization and `PROXY_URL` overriding JSON), invalid env values, absent `desktop` handling and `slog` secret redaction.
- [ ] 1.4 Run `nix develop -c just check` and `nix develop -c just test` and confirm both pass.

## 2. Auth hardening, Service defaults, BrowserManager profilesDir and Cockpit checkbox

- [ ] 2.1 Update `pxy/internal/service/middleware.go` to redact `token` query parameter values in `SlogMiddleware` and compare secrets using `crypto/subtle.ConstantTimeCompare` via a shared helper; update `ServeLogin`, `HandleLogin` and `HandleLogout` in `pxy/internal/service/service.go` to use that helper and set `SameSite=Lax` on `surf_token`.
- [ ] 2.2 Update `pxy/internal/service/service.go` to store `defaultHeadless` and `defaultProxyServer`, parse optional `headless` booleans (last non-empty value, accepting `"on"` as `true`, returning HTTP `400` on invalid input, keeping `ConnectVNC` headful `false`), and fall back to `defaultProxyServer` when `proxy_server` is omitted across `HandleLaunch`, `ConnectBrowser` and `ConnectVNC`.
- [ ] 2.3 Update `pxy/internal/browser/manager.go` (`NewBrowserManager(profilesDir string)` and `durableProfilesDir()` helper) and `pxy/internal/browser/wire.go` (`WireBrowserManager(conf config.Config)`), update `pxy/internal/portal/portal.go` and `pxy/internal/portal/templates/dashboard.templ` (passing `defaultHeadless` with hidden `headless=false` before the checkbox), and regenerate `wire_gen.go` and `dashboard_templ.go` via `nix develop -c just pxy generate`.
- [ ] 2.4 Update `pxy/internal/browser/manager_test.go` and `pxy/internal/service/service_test.go` to use `t.TempDir()` for `profilesDir`, and add tests for `token` query log redaction, `SameSite=Lax` cookies, `defaultHeadless` / `defaultProxyServer` fallback and overrides, invalid `headless` returning HTTP `400`, Dashboard checkbox default rendering, and custom `profilesDir` isolation.
- [ ] 2.5 Run `nix develop -c just format`, `nix develop -c just check` and `nix develop -c just test` and confirm all pass.

## 3. Update documents

- [ ] 3.1 Add `SURF_CONFIG` to the runtime environment variable table in `/doc/engineering/10_OPERATIONS.md#infrastructure`.
- [ ] 3.2 Remove the resolved `## Code to change` section from `/doc/decisions/0009-runtime-config-and-auth.md`.
- [ ] 3.3 Run `nix develop -c just check` and confirm it passes.

## 4. Review before archive

- [ ] 4.1 Run the before-archive review with fresh subagents via the `review-change` skill, as `/doc/engineering/08_SOURCE.md#change-reviews` sets out, and bring all findings to the project owner.
- [ ] 4.2 Apply accepted review edits (making no commit if nothing is accepted) and confirm `nix develop -c just check` passes.
