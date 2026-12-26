# D-0009 Runtime configuration and authentication

**Status:** DECIDED
**Area:** AUTH, OPERATIONS

## Context

Operators deploying Surf inside Podman, Docker or Kubernetes need to set authentication, default Upstream Proxy, log verbosity and headless defaults without rebuilding the Nix image (C-08, C-09).

## Decision

- Support optional shared-secret authentication via `SURF_SECRET` or `service.secret`, verified through `?token=`, `Authorization: Bearer` header or the HTTP-only `surf_token` cookie, as described in [AUTH](../engineering/07_AUTH.md).
- Accept runtime environment overrides (`PROXY_URL`, `SURF_SECRET`, `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS` and `SURF_PROFILES_DIR`) alongside an optional mounted JSON config file, as described in [OPERATIONS](../engineering/10_OPERATIONS.md).
- Default Container deployments to headful execution (`headless` false, rendering on Cage Wayland) unless overridden, while local development config (`pxy/config.json`) defaults to headless execution.

## Code to change

- Read `SURF_SECRET`, `SURF_LOG_LEVEL`, `SURF_LOG_FORMAT`, `SURF_HEADLESS`, `SURF_PROFILES_DIR` and an optional config path override in `pxy/internal/config/config.go`.
- Wire `conf.Service.ProxyServer`, `conf.Service.Headless` and `conf.Service.ProfilesDir` as defaults in `pxy/internal/service/service.go` and `pxy/internal/browser/manager.go` so unit tests use temporary directories instead of `$HOME/.config/surf/profiles/`.
- Redact `service.secret` in startup logs in `pxy/main.go` and `config.Config`.
- Remove the unused `config.Desktop` struct in `pxy/internal/config/config.go` and the `desktop` stanza from `img/modules/pxy.nix` and `pxy/config.json`.
- Change the default baked container log level in `img/modules/pxy.nix` from `DEBUG` to `INFO`.

## Why

- Environment variables are the standard way container runtimes inject secrets and per-deployment settings while still supporting a mounted JSON config file for full configuration.
- Making the secret optional avoids friction in trusted local development while enforcing auth whenever an operator supplies a secret.

## Options considered

- Require an auth secret by default in the container. Deselected because it adds startup or auto-generated secret handling friction for local single-host usage.
- Mounted JSON config file only. Deselected because mounting a file just to pass a secret or proxy URL is awkward in container orchestration.

## Consequences

- Operators must set `SURF_SECRET` whenever exposing the Gateway beyond a trusted local interface.
- Unset secrets leave all protected endpoints accessible without credentials.
