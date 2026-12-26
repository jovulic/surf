# D-0013 Go libraries and portal stack

**Status:** DECIDED
**Area:** API, APP, SOURCE

## Context

The Go Gateway needs libraries for HTTP routing, dependency injection, WebSocket framing, CLI parsing, graceful shutdown, observability and optional server-rendered HTML views (EP-03).

## Decision

- Use Gin for HTTP routing, Google Wire for compile-time dependency injection and `gorilla/websocket` for WebSocket upgrades and duplex proxying, as described in [API](../engineering/04_API.md).
- Use Prometheus `promhttp` and `log/slog` with `slog-context` for metrics and contextual structured logging, as described in [OPERATIONS](../engineering/10_OPERATIONS.md).
- Use Kong for CLI parsing and `graterm` for graceful shutdown, as described in [SOURCE](../engineering/08_SOURCE.md).
- Use Templ and HTMX for the embedded Cockpit UI, as described in [APP](../engineering/05_APP.md).

## Code to change

- Remove the empty stub file `pxy/internal/portal/cdp/handler.go`.
- If the Cockpit remains under [D-0011](0011-cockpit-and-vnc-scope.md), vendor `noVNC` locally instead of loading it from `cdn.jsdelivr.net`.

## Why

- Gin provides minimal, low-allocation HTTP routing with straightforward middleware support.
- Google Wire catches missing dependencies at code generation and build time rather than runtime.
- `gorilla/websocket` handles duplex WebSocket upgrading and binary RFB framing directly.
- `promhttp` and `slog-context` export metrics on `/metrics` and carry request context across asynchronous logs.
- Templ and HTMX compile server-rendered UI directly into the Go binary without Node or npm build steps.
- Not recorded for Kong and `graterm`.

## Consequences

- Changes to Wire providers or Templ templates require regenerating code via `just pxy generate`.
- Keeping the Cockpit offline-safe requires vendoring `noVNC` assets into `pxy/internal/portal/static/`.
