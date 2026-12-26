## Why

The Gateway ignores `conf.Service.ProxyServer` and `conf.Service.Headless`, lacks `SURF_CONFIG` and `SURF_*` env overrides, logs `service.secret` and `?token=` values in plaintext, omits `SameSite=Lax` on `surf_token`, retains unused `config.Desktop` and `desktop` config fields, and hardcodes `$HOME/.config/surf/profiles` so unit tests pollute the host home directory and custom `SURF_PROFILES_DIR` mounts lack Container ownership setup. This blocks [D-0009](/doc/decisions/0009-runtime-config-and-auth.md), [C-04](/doc/product/01_PRODUCT.md#constraints), [C-08](/doc/product/01_PRODUCT.md#constraints), [C-09](/doc/product/01_PRODUCT.md#constraints), [J-01](/doc/product/01_PRODUCT.md#journeys), [J-02](/doc/product/01_PRODUCT.md#journeys), [J-04](/doc/product/01_PRODUCT.md#journeys), [J-05](/doc/product/01_PRODUCT.md#journeys), [J-06](/doc/product/01_PRODUCT.md#journeys) and [EP-03](/doc/engineering/02_PRINCIPLES.md#principles).

## What Changes

- Make `--config` optional in `pxy/main.go`, allow `SURF_CONFIG` to override `--config` (supporting a file path or `"-"` for stdin), apply struct defaults when neither is set, override JSON fields from `PROXY_URL`, `SURF_SECRET`, `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS` and `SURF_PROFILES_DIR` before validation, validate non-empty `ProxyServer` (`url.Parse`) and `ProfilesDir` (`filepath.IsAbs`), and remove `config.Desktop` plus the `desktop` stanza in `pxy/config.json`.
- Redact `service.secret` and proxy URL credentials via `config.Config.LogValue()` (`slog.LogValuer`), redact `token` query parameters in `SlogMiddleware` (logging `"[INVALID_QUERY]"` on parse errors), compare tokens with `crypto/subtle.ConstantTimeCompare` in `AuthMiddleware`, `ServeLogin` and `HandleLogin`, and set `SameSite=Lax` alongside `HttpOnly` on `surf_token` in `HandleLogin` and `HandleLogout`.
- Wire `conf.Service.Headless` and `conf.Service.ProxyServer` into `Service` defaults (with per-request overrides, `PostForm` before `Query` in `HandleLaunch`, trimmed/case-insensitive `"on"` boolean parsing, and JSON `400` errors; `ConnectVNC` stays headful `false`), initialize the Cockpit `Headless` checkbox from `conf.Service.Headless` with a paired hidden `"false"` input, and wire `conf.Service.ProfilesDir` into `BrowserManager` (regenerating Wire and Templ outputs per [EP-03](/doc/engineering/02_PRINCIPLES.md#principles)) with startup validation in `App.Start`, error logging in `ListDurableProfiles`, and no silent `os.TempDir()` fallback when `HOME` is unset.
- Ensure Container `user-init` (`img/modules/user.nix`) creates and owns any absolute `SURF_PROFILES_DIR` non-recursively as `1001:1001`.
- Isolate all unit tests in `t.TempDir()`, test `Service` launch/connect defaults via a fake `chromium` shim on `PATH`, verify headful Container `:connect` defaults via `just cit`, update `/doc/engineering/10_OPERATIONS.md`, `/doc/engineering/07_AUTH.md`, `/doc/engineering/06_STORAGE.md`, `/doc/engineering/12_SESSIONS.md`, `/doc/decisions/0015-session-lifecycle-and-storage.md` and `/doc/decisions/0009-runtime-config-and-auth.md`.

## Capabilities

### New Capabilities
- `runtime-config-and-auth`: Optional Gateway config loading, `SURF_*` and `PROXY_URL` runtime environment overrides, shared-secret authentication and log redaction, and wiring of default proxy, headless mode and durable profile storage.

### Modified Capabilities
- None.

## Impact

- `pxy/main.go`, `pxy/main_app.go`, `pxy/internal/config/config.go`, `pxy/internal/config/config_test.go`, `pxy/config.json`
- `pxy/internal/service/service.go`, `pxy/internal/service/middleware.go`, `pxy/internal/service/service_test.go`
- `pxy/internal/browser/manager.go`, `pxy/internal/browser/wire.go`, `pxy/internal/browser/manager_test.go`
- `pxy/internal/portal/portal.go`, `pxy/internal/portal/templates/dashboard.templ`, generated `pxy/internal/portal/templates/dashboard_templ.go` and `pxy/wire_gen.go`
- `img/modules/user.nix`
- `/doc/engineering/10_OPERATIONS.md`, `/doc/engineering/07_AUTH.md`, `/doc/engineering/06_STORAGE.md`, `/doc/engineering/12_SESSIONS.md`, `/doc/decisions/0009-runtime-config-and-auth.md`, `/doc/decisions/0015-session-lifecycle-and-storage.md`
