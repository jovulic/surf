# DF-0002 Multi-engine browser support with Firefox

**Builds on:** [D-0007 Stock ungoogled-chromium](../decisions/0007-stock-ungoogled-chromium.md)
**Users notice:** Yes

## What it adds

Today Surf packages and launches only `ungoogled-chromium`. Supporting Firefox (Gecko) adds a second browser derivation under `bws/` and abstracts the Gateway's process driver to speak either Chrome DevTools Protocol or WebDriver BiDi.

- **Engine diversity.** Lets callers choose Chromium or Firefox per Profile or Container build to avoid single-engine quirks.
- **Added complexity.** Requires maintaining a second Nix browser package, preference defaults, image variants and protocol bridging inside `pxy`.

## When

Revisit when target sites or automation workloads explicitly require Gecko rendering characteristics or WebDriver BiDi sessions.
