# D-0002 Cage Wayland compositor

**Status:** DECIDED
**Area:** CONTAINER

## Context

Running authentic desktop Chromium inside a container requires a real display server without physical display hardware, elevated host capabilities or root privileges (T-01, C-02).

## Decision

- Run `cage` as a headless kiosk Wayland compositor (`wlroots`) inside the Container, as described in [CONTAINER](../engineering/11_CONTAINER.md).

## Why

- Cage binds an unprivileged UNIX domain socket (`wayland-0`), maximizes the browser surface and exposes `wlroots` screencopy protocols for remote capture.
- Running Wayland avoids legacy X11 virtual framebuffer signatures.

## Options considered

- Xvfb (X11). Deselected due to legacy X11 paths and easily detected virtual framebuffer signatures.
- Sway. Deselected because tiling window management, status bars and keybindings add unnecessary complexity for a kiosk container.
- Weston. Deselected because headless screencopy and virtual pointer integration are less direct than with `wlroots` compositors.

## Consequences

- Browsers connect using `--ozone-platform=wayland` over the headless backend without needing host display devices.
- Graphical output uses software rendering unless hardware GPU passthrough is added later.

## Deferrals

- [DF-0001 GPU acceleration and WebGL virtualization](../deferrals/0001-gpu-acceleration-virglrenderer.md)
