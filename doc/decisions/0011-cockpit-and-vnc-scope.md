# D-0011 Cockpit and VNC scope for the first release

**Status:** DECIDED
**Area:** Product

## Context

The repository embeds a Templ and HTMX Cockpit (`/`), standalone `/cdp` and `/vnc` viewer pages and a container-level `wayvnc` stream on loopback port `5900`. Because the Container runs one Cage kiosk compositor, concurrent headful Sessions share one desktop stream. For the first release, Surf needs both lightweight per-Session viewing inside Chrome and full window or container-level control when required (T-02, J-05).

## Decision

- Keep the embedded Cockpit UI (`/`), Page View and container-level Desktop View (`wayvnc` over `:vnc`) for the first release, as described in [APP](../engineering/05_APP.md) and [CONTAINER](../engineering/11_CONTAINER.md).
- Vendor `noVNC` locally into `pxy/internal/portal/static/` so the Cockpit makes zero external CDN requests.
- Document Desktop View explicitly as a container-wide view over the single Cage compositor rather than per-Session isolated desktops.

## Code to change

- Vendor `noVNC` locally and remove `cdn.jsdelivr.net` imports from `pxy/internal/portal/templates/layout.templ` and `pxy/internal/portal/static/vnc_viewer.html`.
- Adapt Page View (`cockpit.js` and `cdp_viewer.js`) to attach to a page target via CDP `Target.attachToTarget` over the browser-level `:connect` socket and add basic URL navigation controls (URL bar, back, forward and reload).
- Reset the Cockpit viewport cleanly when an attached Session stops, reposition the toast so it does not cover the `Copy` button, improve empty-state vertical alignment and helper text contrast and serve a favicon.

## Why

- Page View gives lightweight, session-scoped inspection inside Chrome while Desktop View gives full window and container-level visibility when needed.
- Vendoring `noVNC` fixes the broken external CDN URL (`404`) and keeps the Container self-contained offline.

## Options considered

- Keep Cockpit and Page View only, cutting VNC and `wayvnc`. Deselected because full window and container-level desktop control is useful during interactive debugging.
- Pure CDP API only, cutting both Cockpit and `wayvnc`. Deselected because interactive viewing and manual Session control are wanted in the first release.

## Consequences

- `img/modules/capture.nix` and `05_APP.md` remain part of the first release.
- Concurrent headful Sessions share the single Cage compositor in Desktop View, which the docs state explicitly.
- Bundling `noVNC` locally removes the external CDN dependency and fixes Desktop View offline.

## Notes

- All `:vnc` connections bridge to one shared `wayvnc` server on `127.0.0.1:5900` attached to the single Cage compositor.
