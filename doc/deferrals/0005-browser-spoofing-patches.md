# DF-0005 Custom Chromium C++ spoofing patches

**Builds on:** [D-0007 Stock ungoogled-chromium](../decisions/0007-stock-ungoogled-chromium.md), [C-10](../product/01_PRODUCT.md#constraints)
**Users notice:** Yes

## What it adds

Today `bws/chrome/` builds stock `ungoogled-chromium` with an empty patch list, relying on the authentic OS environment rather than engine-level deception. Adding deterministic C++ patch hooks would introduce canvas randomization, WebGL vendor and renderer masking, audio buffer noise and automation signature removal.

- **Engine-level fingerprint control.** Masks hardware and cryptographic signals that real Linux services alone do not hide.
- **High maintenance burden.** Requires rebasing custom Chromium C++ patches across upstream releases and running lengthy source rebuilds instead of reusing cached binaries.

## When

Revisit only after the core Container release is stable and real target workloads fail despite an authentic OS environment and `ungoogled-chromium`.
