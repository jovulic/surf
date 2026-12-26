# D-0012 AIP-style HTTP and WebSocket API

**Status:** DECIDED
**Area:** API

## Context

Callers need one consistent API over port `8080` to list Sessions and Profiles, terminate Sessions and open CDP or VNC WebSocket tunnels (C-01, J-01, J-02, J-03).

## Decision

- Expose a minimal resource-oriented `/v1/` REST and WebSocket API (`POST /v1/browsers`, `GET /v1/browsers`, `GET /v1/browsers/{id}`, `DELETE /v1/browsers/{id}`, `GET /v1/browsers/{id}:connect`, `GET /v1/browsers/{id}:vnc`, `GET /v1/profiles` and `DELETE /v1/profiles/{id}`) with colon-delimited custom methods rewritten by `RewriteWrapper`, as described in [API](../engineering/04_API.md).
- Remove arbitrary `extra_args` query-string pass-through completely rather than maintaining a Chromium flag allowlist, so callers cannot weaken browser isolation or inject flags over HTTP.
- Keep `/v1/` `POST /v1/browsers` (`201` on creation, `200` when pinning an existing compatible Session) and `DELETE /v1/browsers/{id}` (`404` when absent) JSON-only while keeping `/portal/terminate` idempotent (`200`) for Cockpit HTMX flows.

## Why

- Colon-delimited custom methods conform to Google AIP resource patterns for callers while mapping cleanly onto Gin path parameters.

## Consequences

- Clients connect to predictable paths such as `/v1/browsers/job-42:connect` over a single gateway port.
- `RewriteWrapper` rewrites the last colon in every request path, so resource IDs must not rely on literal colons.

## Open questions

- Post-1.0 API compatibility and deprecation window is not yet set. Project owner decides before 1.0.
