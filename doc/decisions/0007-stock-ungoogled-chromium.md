# D-0007 Stock ungoogled-chromium

**Status:** DECIDED
**Area:** CONTAINER

## Context

Surf needs a Chromium-compatible browser engine that avoids Google telemetry while staying simple to build and maintain for the initial release (T-02, C-10).

## Decision

- Package stock `pkgs.ungoogled-chromium` in `bws/chrome/` without custom C++ anti-fingerprinting patches for the initial release, as described in [CONTAINER](../engineering/11_CONTAINER.md).

## Why

- `ungoogled-chromium` removes Google tracking binaries, telemetry and background phone-homes while preserving full Chrome DevTools Protocol compatibility.
- Skipping custom C++ patch series keeps the first release simple, functional and fast to maintain against `nixpkgs` updates.

## Options considered

- Maintain custom C++ spoofing patches in the first release. Deselected because carrying Chromium C++ patches dramatically raises build and maintenance cost before the core container workflow is released.
- Ship upstream Google Chrome. Deselected because it retains telemetry and background Google services.

## Consequences

- Browser-level canvas, WebGL and audio spoofing overlays are absent in the initial release, relying instead on the authentic OS environment.
- Rebuilding `bws/chrome` stays fast because it reuses cached upstream `ungoogled-chromium` artifacts from `nixpkgs`.

## Deferrals

- [DF-0001 GPU acceleration and WebGL virtualization](../deferrals/0001-gpu-acceleration-virglrenderer.md)
- [DF-0002 Multi-engine browser support with Firefox](../deferrals/0002-firefox-browser-support.md)
- [DF-0005 Custom Chromium C++ spoofing patches](../deferrals/0005-browser-spoofing-patches.md)
