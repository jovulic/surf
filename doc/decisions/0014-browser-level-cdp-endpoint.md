# D-0014 Browser-level CDP endpoint

**Status:** DECIDED
**Area:** API, SESSIONS

## Context

Automation drivers such as Playwright and Puppeteer expect a browser-level Chrome DevTools Protocol WebSocket so they can enumerate contexts and create targets. At the same time, shared Sessions must not terminate when one connected client closes its driver (C-05, C-07, J-03).

## Decision

- Tunnel `:connect` WebSockets to Chromium's browser-level WebSocket debugger URL from `/json/version`, as described in [API](../engineering/04_API.md) and [SESSIONS](../engineering/12_SESSIONS.md).
- Intercept `Browser.close` and `browser.close` commands in `ProxyWebSocket` and reply with synthetic JSON-RPC success instead of forwarding them to Chromium.

## Code to change

- Update `Browser.Endpoint()` in `pxy/internal/browser/browser.go` to read `webSocketDebuggerUrl` from `/json/version` instead of returning the first page target from `/json/list`.
- If Page View remains under [D-0011](0011-cockpit-and-vnc-scope.md), update its client script to attach to a page target over the browser-level socket.

## Why

- Standard automation drivers such as Playwright `connectOverCDP` require a browser-level CDP endpoint rather than a single page target.
- Intercepting `Browser.close` prevents client teardown from killing a Session shared with other clients or pinned by an operator.

## Consequences

- Clients disconnect cleanly after issuing `Browser.close` while the Gateway's reference count governs actual browser shutdown.
