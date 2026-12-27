# runtime-config-and-auth Specification

## Purpose
TBD - created by archiving change runtime-config-and-auth. Update Purpose after archive.
## Requirements
### Requirement: Optional config file and runtime environment overrides
The Gateway `--config` flag SHALL be optional. When `SURF_CONFIG` is non-empty, it SHALL override `--config` and accept either a file path or `"-"` for stdin. When neither `SURF_CONFIG` nor `--config` is set, the Gateway SHALL start from defaults (`log.level` `INFO`, `log.format` `JSON`, `service.bindAddress` `:8080`, `service.browser` `CHROME`, `service.secret` `""`, `service.headless` `false`, `service.proxyServer` `""`, `service.profilesDir` `""`). Non-empty environment variables `PROXY_URL`, `SURF_SECRET`, `SURF_LOG_LEVEL` (case-insensitive, normalized to uppercase), `SURF_LOG_FORMAT` (case-insensitive, normalized to uppercase), `SURF_HEADLESS` (`strconv.ParseBool` on trimmed value) and `SURF_PROFILES_DIR` (trimmed) SHALL override JSON file values before validation, per [/doc/engineering/10_OPERATIONS.md#infrastructure](/doc/engineering/10_OPERATIONS.md#infrastructure) and [D-0009](/doc/decisions/0009-runtime-config-and-auth.md) (`C-08`, `C-09`). `BuildConfig` SHALL validate non-empty `Service.ProxyServer` via `url.Parse` and require non-empty `Service.ProfilesDir` to be an absolute path (`filepath.IsAbs`). Invalid `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS`, `PROXY_URL` or relative `SURF_PROFILES_DIR` values SHALL fail config building with an error. No `desktop` config fields SHALL remain in `config.Config` or `pxy/config.json`, while default `json.Unmarshal` behavior continues ignoring unknown legacy fields.

#### Scenario: Environment variables override baked config values
- **WHEN** the Gateway loads a config file with `log.level: "INFO"`, `log.format: "TEXT"`, `service.headless: false`, `service.proxyServer: ""`, `service.secret: ""` and `service.profilesDir: ""`, with `SURF_LOG_LEVEL=debug`, `SURF_LOG_FORMAT=json`, `SURF_HEADLESS=true`, `PROXY_URL=http://proxy.example:8080`, `SURF_SECRET=s3cr3t` and `SURF_PROFILES_DIR=/data/profiles` set
- **THEN** the resulting `Config` has `Log.Level == "DEBUG"`, `Log.Format == "JSON"`, `Service.Headless == true`, `Service.ProxyServer == "http://proxy.example:8080"`, `Service.Secret == "s3cr3t"` and `Service.ProfilesDir == "/data/profiles"`

#### Scenario: Gateway starts with defaults when no config file is supplied
- **WHEN** `BuildConfig` runs with an empty config path and `SURF_CONFIG` unset
- **THEN** it succeeds using the struct defaults and any set environment overrides

#### Scenario: SURF_CONFIG overrides --config
- **WHEN** `--config` points to one path and `SURF_CONFIG` is set to another path (or `"-"`)
- **THEN** the Gateway reads configuration from `SURF_CONFIG`

#### Scenario: Invalid environment override fails startup
- **WHEN** `SURF_LOG_LEVEL=TRACE`, `SURF_LOG_FORMAT=YAML`, `SURF_HEADLESS=maybe`, `PROXY_URL=http://[::1` or `SURF_PROFILES_DIR=relative/profiles` is set
- **THEN** `BuildConfig` returns a non-nil validation or parse error

### Requirement: Secret redaction and authentication hardening
`config.Config` SHALL implement `slog.LogValuer` using JSON camelCase group keys (`log`: `level`, `format`; `service`: `bindAddress`, `browser`, `secret`, `headless`, `proxyServer`, `profilesDir`), logging `service.secret` as `"[REDACTED]"` when non-empty and `""` when empty, and logging `service.proxyServer` via `u.Redacted()` when parseable by `url.Parse` or `"[INVALID_URL]"` otherwise. `SlogMiddleware` SHALL redact every `token` query parameter value (`token=REDACTED`) in `url.Values.Encode()` form when `url.ParseQuery` succeeds and `token` is present, log `rawQuery` unchanged when `token` is absent, and log `"[INVALID_QUERY]"` instead of raw `rawQuery` when `url.ParseQuery` fails. `AuthMiddleware`, `ServeLogin` and `HandleLogin` SHALL compare submitted credentials against the configured secret using `crypto/subtle.ConstantTimeCompare`. `HandleLogin` and `HandleLogout` SHALL set `SameSite=Lax` alongside `HttpOnly` on the `surf_token` cookie (7-day max age on login, cleared with negative max age on logout), matching [/doc/engineering/07_AUTH.md#authentication](/doc/engineering/07_AUTH.md#authentication) (`C-09`).

#### Scenario: Startup config logs redact non-empty secret and proxy credentials
- **WHEN** `slog` logs a `config.Config` with `Service.Secret == "s3cr3t"` and `Service.ProxyServer == "http://user:pass@proxy.example:8080"` (or an unparseable URL containing credentials)
- **THEN** the emitted log output contains `[REDACTED]` for `secret`, redacts `pass` from `proxyServer` (or logs `[INVALID_URL]` when unparseable) without leaking `s3cr3t` or `pass`, and when `Service.Secret == ""` it logs `""`

#### Scenario: Request logs redact query token parameter including malformed queries
- **WHEN** a client requests `/v1/browsers?token=s3cr3t&proxy_server=http://proxy.example:8080`, duplicate `?token=a&token=b`, or malformed `/v1/browsers?token=s3cr3t&bad=%ZZ`
- **THEN** `SlogMiddleware` logs `token=REDACTED` (in `url.Values.Encode()` form) for valid queries, logs `[INVALID_QUERY]` for malformed queries, and never logs `s3cr3t`, `a` or `b`

#### Scenario: Login and logout cookies set HttpOnly and SameSite=Lax
- **WHEN** a client authenticates via `POST /login` with the valid secret or signs out via `GET /logout`
- **THEN** the `surf_token` `Set-Cookie` header includes both `HttpOnly` and `SameSite=Lax`, and unauthorized protected API requests return HTTP `401` while unauthorized HTML `GET` requests redirect to `/login`

### Requirement: Default proxy, headless mode and profiles directory wiring
`Service` SHALL apply `conf.Service.Headless` as the default for `ConnectBrowser` and `HandleLaunch` whenever the caller omits `headless`. Explicit boolean values (trimmed, accepting case-insensitive `"on"` as `true` or `strconv.ParseBool`) SHALL override the default, invalid boolean values SHALL return HTTP `400` with a JSON `{"error": "..."}` payload, `HandleLaunch` SHALL check `PostForm` before `Query`, and `ConnectVNC` SHALL remain headful `false`. `Service` SHALL apply `conf.Service.ProxyServer` as the default for `HandleLaunch`, `ConnectBrowser` and `ConnectVNC` whenever the caller omits `proxy_server` (explicit non-empty `proxy_server` overrides it). The Cockpit `DashboardPage` SHALL initialize the Headless checkbox from `conf.Service.Headless` with a paired hidden `headless=false` input so unchecking explicitly submits `headless=false` rather than falling back to a `true` default. `BrowserManager` SHALL store and list durable Profiles under `conf.Service.ProfilesDir` when non-empty, defaulting to `$HOME/.config/surf/profiles` when empty, returning an error instead of falling back to `os.TempDir()` when `os.UserHomeDir()` fails. `App.Start` SHALL validate any configured `profilesDir` is a writable directory, Container `user-init` SHALL ensure any `SURF_PROFILES_DIR` beginning with an untrimmed leading `/` exists and is owned by `1001:1001` non-recursively, and `ListDurableProfiles` SHALL log non-`os.ErrNotExist` read errors (`C-04`, `C-08`, `J-01`, `J-02`, `J-04`, `J-05`, `J-06`).

#### Scenario: Headless default applies when omitted and yields to explicit override
- **WHEN** `conf.Service.Headless` is `false` (Container default) and a client omits `headless` on `ConnectBrowser` or `HandleLaunch`, or when `conf.Service.Headless` is `true` and a client explicitly passes `headless=false` (including form `headless=false` overriding query `headless=true`)
- **THEN** the omitted case uses `conf.Service.Headless`, the explicit override takes precedence, and an invalid value such as `headless=invalid` returns HTTP `400` with JSON `{"error": "..."}`

#### Scenario: Default proxy applies when omitted and yields to per-request override
- **WHEN** `conf.Service.ProxyServer` is `http://default.example:8080`
- **THEN** requests omitting `proxy_server` launch with `http://default.example:8080`, and requests supplying `proxy_server=http://override.example:8080` use the override

#### Scenario: Custom profiles directory isolates durable profiles and fails visibly
- **WHEN** `BrowserManager` is constructed with a custom `profilesDir` (via `SURF_PROFILES_DIR` or `service.profilesDir`)
- **THEN** durable Profiles are created in and listed from that directory without touching `$HOME/.config/surf/profiles`, non-directory or relative paths fail startup validation, non-`os.ErrNotExist` directory read errors are logged, and missing `HOME` with empty `profilesDir` returns an error rather than using `os.TempDir()`

