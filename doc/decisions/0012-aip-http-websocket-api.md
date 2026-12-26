# D-0012 AIP-style HTTP and WebSocket API

**Status:** DECIDED
**Area:** API

## Context

Callers need one consistent API over port `8080` to list Sessions and Profiles, terminate Sessions and open CDP or VNC WebSocket tunnels (C-01, J-01, J-02, J-03).

## Decision

- Expose a minimal resource-oriented `/v1/` REST and WebSocket API (`POST /v1/browsers`, `GET /v1/browsers`, `GET /v1/browsers/{id}`, `DELETE /v1/browsers/{id}`, `GET /v1/browsers/{id}:connect`, `GET /v1/browsers/{id}:vnc`, `GET /v1/profiles` and `DELETE /v1/profiles/{id}`) with colon-delimited custom methods rewritten by `RewriteWrapper`, as described in [API](../engineering/04_API.md).

## Code to change

- Add `POST /v1/browsers`, `GET /v1/browsers/:browser_id` and `DELETE /v1/profiles/:profile_id` (returning `409 Conflict` when the Profile is held by an active Session) in `pxy/internal/service/`.
- Validate `browser_id` and `profile_id` path and query inputs to reject path traversal (`..` and path separators).
- Restrict or remove arbitrary `extra_args` query-string pass-through in `pxy/internal/service/service.go`.

## Why

- Colon-delimited custom methods conform to Google AIP resource patterns for callers while mapping cleanly onto Gin path parameters.

## Consequences

- Clients connect to predictable paths such as `/v1/browsers/job-42:connect` over a single gateway port.
- `RewriteWrapper` rewrites the last colon in every request path, so resource IDs must not rely on literal colons.

## Open questions

- Post-1.0 API compatibility and deprecation window is not yet set. Project owner decides before 1.0.
