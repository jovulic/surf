# DF-0001 GPU acceleration and WebGL virtualization

**Builds on:** [D-0002 Cage Wayland compositor](../decisions/0002-cage-wayland-compositor.md), [D-0007 Stock ungoogled-chromium](../decisions/0007-stock-ungoogled-chromium.md)
**Users notice:** Yes

## What it adds

Today Surf renders Chromium with software rasterization (`SwiftShader` and `llvmpipe`). Adding `virglrenderer` with virtual DRM render nodes would forward OpenGL and Vulkan commands from the container to a host rendering proxy without requiring direct root GPU ownership.

- **Authentic GPU execution.** Replaces software renderer strings and slows CPU shader spikes on canvas-heavy or WebGL pages.
- **Extra packaging and runtime coupling.** Requires Mesa `virgl` drivers, Cage backend configuration, Chromium GPU launch flags and host-side `virglrenderer` socket plumbing.

## When

Revisit when software rendering causes measurable CPU density bottlenecks or when WebGL software-renderer detection blocks target workflows. Simple page automation that runs cleanly under software rendering does not justify the host coupling.
