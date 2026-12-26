This file describes Surf's network API. It covers paths and resources, access, reads, writes, WebSocket tunnels, errors and versions. Exact request schemas, defaults and query parameters live in `openspec/` and the Go handlers.

## At a glance

The Gateway exposes one HTTP and WebSocket surface on port `8080` following lightweight Google AIP resource conventions with colon-delimited custom methods (C-01). Automation Callers and the embedded Cockpit call the same endpoints.

| Resource | Example path | What it is |
| --- | --- | --- |
| Active Sessions | `/v1/browsers` | Lists, creates, inspects or terminates [Sessions](03_DOMAIN.md#sessions-and-profiles) |
| CDP tunnel | `/v1/browsers/job-42:connect` | Opens a browser-level CDP WebSocket to a Session |
| VNC tunnel | `/v1/browsers/job-42:vnc` | Opens a container-level RFB WebSocket bridged to `wayvnc` |
| Durable Profiles | `/v1/profiles` | Lists or deletes saved [Profiles](03_DOMAIN.md#sessions-and-profiles) such as `shopping` |
| Health probe | `/health` | Returns readiness status for container healthchecks |
| Metrics | `/metrics` | Exports Prometheus metrics such as `surf_active_sessions` |

## Paths

Requests use `/v1/` for programmatic resources and `/portal/` for Cockpit HTML fragment and form helpers. `RewriteWrapper` rewrites the last colon in a request path into a slash before Gin routes it, translating `/v1/browsers/job-42:connect` into `/v1/browsers/job-42/connect` ([D-0012](../decisions/0012-aip-http-websocket-api.md)). Session IDs and Profile IDs must reject path traversal segments and separators so storage lookups stay confined to intended directories ([D-0012](../decisions/0012-aip-http-websocket-api.md), [D-0015](../decisions/0015-session-lifecycle-and-storage.md)).

## Access

Public routes are limited to `/health`, `/metrics`, `/favicon.ico`, `/login`, `/logout` and `/portal/static/*`. All `/v1/`, Cockpit and tunnel routes require the configured shared secret when one is set (C-09). Credential checks and redirects are described in [AUTH](07_AUTH.md).

## Reads

Collection reads return small JSON objects containing all matching entries without pagination. `GET /v1/browsers` lists active Sessions and `GET /v1/browsers/{id}` returns one active Session with its Session ID, optional Profile ID and headless flag. `GET /v1/profiles` lists durable Profiles found on disk with resource names such as `profiles/shopping`. `GET /health` returns plain-text `OK`, and `GET /metrics` returns Prometheus exposition format.

## Writes

State changes cover creating Pinned Sessions, stopping active Sessions and deleting unused Profiles. `POST /v1/browsers` creates or pins a Session and always returns JSON, while `/portal/launch` and `/portal/terminate` return JSON or updated HTML fragments when called with `HX-Request`. `DELETE /v1/browsers/{id}` stops an active or starting Session and returns JSON (returning `404` when absent), removing Ephemeral Session scratch state while leaving durable Profiles intact (C-03, C-04). `POST /portal/terminate` stays idempotent for Cockpit callers. `DELETE /v1/profiles/{id}` removes a durable Profile directory and returns a conflict error if an active, starting, terminating or deleting Session operation holds it (C-04). Starting or connecting a second Session against an already-bound Profile is also refused (C-04).

## Tunnels

Both WebSocket tunnels acquire the target Session through `BrowserManager` on upgrade and release their reference on disconnect (C-06).

- The `:connect` tunnel connects to Chromium's browser-level WebSocket debugger URL from `/json/version` so Playwright and Puppeteer attach cleanly (C-07, [D-0014](../decisions/0014-browser-level-cdp-endpoint.md)). Destructive `Browser.close` messages are intercepted and answered with synthetic success (C-05).
- The `:vnc` tunnel requests headful launch parameters for the requested Session, returns `409` Conflict when attaching to an active or starting headless Session, and relays binary RFB frames to the Container's single loopback `wayvnc` server on port `5900` ([D-0005](../decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0011](../decisions/0011-cockpit-and-vnc-scope.md), [D-0015](../decisions/0015-session-lifecycle-and-storage.md)).

## Errors

API errors return JSON payloads with an `error` string message. Unauthorized API calls return `401`, invalid IDs or malformed requests return `400`, absent resources return `404`, and Profile-binding or parameter conflicts return `409`. Exact status codes for every edge case belong in `openspec/`.

## Versions

All resource routes carry the `/v1/` prefix so future breaking changes can introduce a new version path. Post-1.0 API compatibility and deprecation windows remain open in [D-0012](../decisions/0012-aip-http-websocket-api.md).

## Decisions

These decisions shape the API surface and tunnel protocols.

- [D-0003 Go gateway proxy](../decisions/0003-go-gateway-proxy.md)
- [D-0005 Dual VNC and CDP viewing](../decisions/0005-dual-vnc-and-cdp-viewing.md)
- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md)
- [D-0012 AIP-style HTTP and WebSocket API](../decisions/0012-aip-http-websocket-api.md)
- [D-0014 Browser-level CDP endpoint](../decisions/0014-browser-level-cdp-endpoint.md)
- [D-0015 Session lifecycle and storage](../decisions/0015-session-lifecycle-and-storage.md)
