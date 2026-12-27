# D-0003 Go gateway proxy

**Status:** DECIDED
**Area:** OVERVIEW, API

## Context

Surf needs a lightweight single-port control plane inside the Container to launch browsers, enforce isolation, multiplex WebSocket CDP tunnels and serve operational endpoints with low memory overhead (C-01, C-05).

## Decision

- Implement the Gateway (`pxy`) in Go, as described in [OVERVIEW](../engineering/01_OVERVIEW.md), [API](../engineering/04_API.md) and [SESSIONS](../engineering/12_SESSIONS.md).

## Why

- Go goroutines handle concurrent bidirectional WebSocket streams and TCP tunnels with minimal memory overhead.
- Fast compilation and a strong standard library simplify iteration and Nix packaging.

## Options considered

- Rust. Deselected because longer compile times and extra boilerplate for dynamic proxying outweighed safety benefits for this middleware.
- Node.js or TypeScript. Deselected due to higher per-connection memory footprint and heavier runtime dependencies.
- Python. Deselected due to higher latency, GIL concurrency limits and weaker WebSocket streaming throughput.

## Consequences

- The Gateway compiles into a single static-friendly binary bundled cleanly into the Container image.
- Concurrency between HTTP handlers and Session lifecycle calls must be guarded explicitly with locks and atomics.
