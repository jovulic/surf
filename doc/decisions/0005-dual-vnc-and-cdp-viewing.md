# D-0005 Dual VNC and CDP viewing

**Status:** DECIDED
**Area:** APP, CONTAINER

## Context

Operators inspecting or debugging remote browser Sessions need to view either a single web page viewport or the full Wayland compositor desktop over the Container's single gateway port (J-05, C-01).

## Decision

- Provide both `wayvnc` RFB-over-WebSocket Desktop View and CDP screencast Page View, as described in [APP](../engineering/05_APP.md) and [CONTAINER](../engineering/11_CONTAINER.md).

## Why

- `wayvnc` attaches directly to `wlroots` screencopy and virtual pointer protocols for full window and dialog visibility.
- CDP screencasting renders a single tab viewport with minimal server-side encoding overhead over the existing CDP tunnel.

## Options considered

- WebRTC with GStreamer or Pion. Deselected because ICE, STUN, TURN, UDP allocation and CPU H.264 encoding add operational complexity without hardware encoders.
- Apache Guacamole. Deselected due to the heavy Java server stack and `guacd` daemon footprint.
- Pure CDP screencast only. Deselected because it cannot display compositor-level dialogs or multiple windows.

## Consequences

- Running `wayvnc` alongside Cage exposes an RFB stream on loopback port `5900`, tunneled through the Gateway.
- Desktop View covers the Container's single Cage compositor rather than isolated per-Session desktops ([D-0011](0011-cockpit-and-vnc-scope.md)).
- Over high-latency WAN links, VNC bandwidth scales worse than adaptive video codecs.

## Deferrals

- [DF-0004 Zero-copy WebRTC streaming via Wayland screencopy](../deferrals/0004-webrtc-wayland-streaming.md)
