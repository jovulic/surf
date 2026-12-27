# DF-0004 Zero-copy WebRTC streaming via Wayland screencopy

**Builds on:** [D-0005 Dual VNC and CDP viewing](../decisions/0005-dual-vnc-and-cdp-viewing.md)
**Users notice:** Yes

## What it adds

Today remote inspection uses CDP screencast frames for Page View and `wayvnc` RFB frames for Desktop View. A WebRTC streamer would read Wayland buffers via `zwlr_screencopy_manager_v1`, encode H.264 video with GStreamer or hardware encoders and negotiate SDP offers through a Pion WebRTC gateway in `pxy`.

- **Lower WAN bandwidth and latency.** Adapts video quality better than RFB over slow or lossy networks.
- **Substantial operational cost.** Introduces ICE, STUN and TURN negotiation, UDP port management and heavy encoding dependencies inside the Container.

## When

Revisit when interactive remote viewing over high-latency WAN links becomes a primary use case that VNC and CDP Page View cannot serve adequately.
