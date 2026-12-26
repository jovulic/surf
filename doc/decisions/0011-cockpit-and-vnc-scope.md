# D-0011 Cockpit and VNC scope for the first release

**Status:** OPEN
**Area:** Product

## Context

The repository currently embeds a Templ and HTMX Cockpit (`/`), standalone `/cdp` and `/vnc` viewer pages and a container-level `wayvnc` stream on loopback port `5900`. Because the container runs a single Cage kiosk compositor, concurrent headful Sessions share one desktop view. Project owner decides during the follow-up review and refinement pass before the first release whether to keep, trim or cut these surfaces (T-02, J-05).

## Decision

- Not yet decided.

## Why

- Open for evaluation in the refinement review to keep the first release simple and functional.

## Options considered

- Keep Cockpit UI, Page View and Desktop View. Bundle `noVNC` locally instead of loading from jsDelivr CDN, and document Desktop View honestly as container-level over the single Cage compositor.
- Keep API plus `:connect` and `:vnc` tunnels only. Cut the embedded Cockpit HTML and HTMX dashboard while preserving raw WebSocket access.
- Pure CDP API only. Cut both the Cockpit UI and `wayvnc` Desktop View while keeping the authentic Wayland, PipeWire, D-Bus and font OS services.

## Consequences

- Cutting or trimming Cockpit and VNC would remove [APP](../engineering/05_APP.md) and `img/modules/capture.nix`, simplify [API](../engineering/04_API.md) and [AUTH](../engineering/07_AUTH.md) and eliminate shared-desktop ambiguity across concurrent headful Sessions.

## Notes

- Today all `:vnc` connections bridge to one shared `wayvnc` server on `127.0.0.1:5900` attached to the single Cage compositor, so concurrent headful Sessions do not have isolated desktops.
- Both `pxy/internal/portal/templates/layout.templ` and `pxy/internal/portal/static/vnc_viewer.html` currently import `@novnc/novnc` from `https://cdn.jsdelivr.net/npm/@novnc/novnc@1.5.0/core/rfb.js`.
