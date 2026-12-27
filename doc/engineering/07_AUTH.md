This file describes how Surf authenticates incoming requests. It covers the shared-secret model, public versus protected routes and credential extraction paths.

## At a glance

Authentication is optional and uses a single operator-configured shared secret (`SURF_SECRET` or `service.secret`) with no user accounts or role hierarchy (C-09, [D-0009](../decisions/0009-runtime-config-and-auth.md)). This diagram shows how protected requests pass through `AuthMiddleware`.

```mermaid
flowchart LR
  Req["Incoming Request"] --> Secret{"Secret set?"}
  Secret -- "No" --> Allow["Allow request"]
  Secret -- "Yes" --> Creds["Read ?token, Bearer or cookie"]
  Creds -- "Matches" --> Allow
  Creds -- "Mismatch and HTML GET" --> Login["302 redirect to /login"]
  Creds -- "Mismatch and API or WS" --> Deny["401 JSON error"]
```

## Authentication

When no secret is configured, all protected routes allow traffic directly for trusted local networks. When a secret is set, `AuthMiddleware` guards every `/v1/`, Cockpit, viewer and `/portal/*` action route while leaving `/health`, `/metrics`, `/favicon.ico`, `/login`, `/logout` and `/portal/static/*` public.

Three credential carriers are checked in order so both automation drivers and interactive browsers work cleanly.

1. **Query parameter.** `?token=<secret>` supports WebSocket clients such as Playwright or raw CDP dialers that cannot set custom upgrade headers easily, and `token` values are redacted in request logs ([OPERATIONS](10_OPERATIONS.md#observability)).
2. **Bearer header.** `Authorization: Bearer <secret>` supports standard HTTP API callers.
3. **Session cookie.** The HTTP-only `surf_token` cookie (`SameSite=Lax`, 7-day max age) is set by `POST /login` and cleared by `GET /logout` for interactive Cockpit access.

## Decisions

One decision sets Surf's authentication and runtime secret behavior.

- [D-0009 Runtime configuration and authentication](../decisions/0009-runtime-config-and-auth.md)
