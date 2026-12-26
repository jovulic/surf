## Why

The Gateway currently ignores `conf.Service.ProxyServer` and `conf.Service.Headless` (`ConnectBrowser` hardcodes `headless != "false"` even inside the headful Container), requires `--config` with no `SURF_CONFIG` or `SURF_*` environment overrides, logs `service.secret` in plaintext at startup and `?token=` values in request logs, omits explicit `SameSite=Lax` on the `surf_token` cookie, retains unused `config.Desktop` and `pxy/config.json` `desktop` fields, and hardcodes `$HOME/.config/surf/profiles` in `BrowserManager` so unit tests pollute the host home directory. This blocks [D-0009](/doc/decisions/0009-runtime-config-and-auth.md), [C-04](/doc/product/01_PRODUCT.md#constraints), [C-08](/doc/product/01_PRODUCT.md#constraints), [C-09](/doc/product/01_PRODUCT.md#constraints), [J-01](/doc/product/01_PRODUCT.md#journeys) and [J-06](/doc/product/01_PRODUCT.md#journeys).

## What Changes

- Make `--config` optional in `pxy/main.go`, allow `SURF_CONFIG` to override `--config` (supporting a file path or `"-"` for stdin), apply struct defaults when neither is set, and override JSON fields from `PROXY_URL`, `SURF_SECRET`, `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS` and `SURF_PROFILES_DIR` before validation.
- Remove the unused `config.Desktop` struct in `pxy/internal/config/config.go` and the `desktop` stanza from `pxy/config.json`.
- Redact `service.secret` via `config.Config.LogValue()` (`slog.LogValuer`), redact `token` query parameters in `SlogMiddleware`, compare tokens with `crypto/subtle.ConstantTimeCompare` in `AuthMiddleware`, `ServeLogin` and `HandleLogin`, and set `SameSite=Lax` alongside `HttpOnly` on `surf_token` in `HandleLogin` and `HandleLogout`.
- Wire `conf.Service.Headless` and `conf.Service.ProxyServer` into `Service` as defaults (with per-request overrides and HTTP `400` on invalid boolean `headless` params; `ConnectVNC` stays headful `false`), initialize the Cockpit `Headless` checkbox from `conf.Service.Headless` with a paired hidden `"false"` input, and wire `conf.Service.ProfilesDir` into `BrowserManager` (regenerating Wire and Templ outputs per `EP-03`).
- Isolate unit tests using `t.TempDir()` instead of `$HOME/.config/surf/profiles`, update `/doc/engineering/10_OPERATIONS.md` with `SURF_CONFIG`, and remove `## Code to change` from `/doc/decisions/0009-runtime-config-and-auth.md`.

## Capabilities

### New Capabilities
- `runtime-config-and-auth`: Optional Gateway config loading, `SURF_*` and `PROXY_URL` runtime environment overrides, shared-secret authentication and log redaction, and wiring of default proxy, headless mode and durable profile storage.

### Modified Capabilities
- None.

## Impact

- `pxy/main.go`, `pxy/internal/config/config.go`, `pxy/internal/config/config_test.go`, `pxy/config.json`
- `pxy/internal/service/service.go`, `pxy/internal/service/middleware.go`, `pxy/internal/service/service_test.go`
- `pxy/internal/browser/manager.go`, `pxy/internal/browser/wire.go`, `pxy/internal/browser/manager_test.go`
- `pxy/internal/portal/portal.go`, `pxy/internal/portal/templates/dashboard.templ`, generated `pxy/internal/portal/templates/dashboard_templ.go` and `pxy/wire_gen.go`
- `/doc/engineering/10_OPERATIONS.md`, `/doc/decisions/0009-runtime-config-and-auth.md`
