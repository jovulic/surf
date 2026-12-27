This file describes the embedded Cockpit web application. It covers what it is built with, how it is served, how it talks to the Gateway API and how it is structured ([D-0011](../decisions/0011-cockpit-and-vnc-scope.md)).

## At a glance

The Cockpit is a lightweight, server-rendered web interface embedded directly inside the Gateway binary using Templ and HTMX ([D-0013](../decisions/0013-go-libraries-and-portal-stack.md)). It lets a Container Operator launch Pinned Sessions, pick durable Profiles such as `shopping`, watch Page View or container-level Desktop View streams and copy CDP endpoints (J-05).

## Serving

Compiled Templ templates render HTML directly from Go handlers on port `8080` (C-01). Static scripts, stylesheets, standalone viewer pages, the SVG favicon and vendored `noVNC` assets (such as `cdp_client.js`, `cockpit.js`, `cockpit.css`, `htmx.min.js`, `cdp_viewer.html`, `cdp_viewer.js`, `vnc_viewer.html`, `vnc_viewer.js`, `favicon.svg` and `novnc/`) are embedded via `go:embed` and served publicly under `/portal/static/` with `Cache-Control` caching headers, and `GET /favicon.ico` serves the same SVG favicon publicly. Cockpit loads `noVNC` lazily when Desktop View activates on a headful Session, avoiding external CDN requests or a Node build step ([D-0011](../decisions/0011-cockpit-and-vnc-scope.md), [D-0013](../decisions/0013-go-libraries-and-portal-stack.md)).

## Requests

The Cockpit acts strictly as a convenience front end over the Gateway's routes. Authentication, Profile exclusivity and Session shutdown rules are enforced solely by the Gateway (C-04, C-09).

- Session list updates poll `/portal/sessions` every three seconds using HTMX partial swaps, and stopping or losing an attached Session resets the viewport back to its empty state.
- Starting or stopping a Session submits form requests to `/portal/launch` and `/portal/terminate`, updating the active Session list in place.
- Page View opens a WebSocket to `/v1/browsers/{id}:connect`, attaches to a page target via CDP `Target.attachToTarget` through the shared `cdp_client.js` module and exposes URL navigation and history controls ([D-0014](../decisions/0014-browser-level-cdp-endpoint.md)).
- Cockpit Desktop View opens a WebSocket to `/v1/browsers/{id}:vnc` to stream the Container's single Cage Wayland desktop via local `noVNC`, or explains that headless Sessions require headful mode instead of attempting VNC, while standalone `/vnc` connects directly to `/v1/browsers/{id}:vnc` ([D-0005](../decisions/0005-dual-vnc-and-cdp-viewing.md), [D-0011](../decisions/0011-cockpit-and-vnc-scope.md)).

## Structure

The UI organizes into a small set of server-rendered pages and one split-pane dashboard.

| Route | Purpose |
| --- | --- |
| `/favicon.ico` | Public SVG favicon served from embedded static assets |
| `/login` | Dark-themed token sign-in page setting the `surf_token` session cookie |
| `/logout` | Clears the `surf_token` cookie and redirects back to `/login` |
| `/` | Cockpit with sidebar launch form, Profile picker, active Session list, viewport panel with navigation bar and CDP URL copy tray |
| `/cdp` | Standalone fullscreen Page View viewer accepting `?id=` |
| `/vnc` | Standalone fullscreen Desktop View viewer accepting `?id=` |

## Decisions

These decisions govern the embedded Cockpit and viewer stack.

- [D-0005 Dual VNC and CDP viewing](../decisions/0005-dual-vnc-and-cdp-viewing.md)
- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md)
- [D-0013 Go libraries and portal stack](../decisions/0013-go-libraries-and-portal-stack.md)
