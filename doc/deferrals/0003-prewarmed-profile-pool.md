# DF-0003 Pre-warmed standby Session pool

**Builds on:** [D-0015 Session lifecycle and storage](../decisions/0015-session-lifecycle-and-storage.md)
**Users notice:** Yes

## What it adds

Today every cold Session allocates a free port, prepares its storage directory, spawns Chromium and polls CDP readiness on demand. A standby pool in `BrowserManager` would keep a configurable count of idle Chromium workers ready for immediate assignment and replenish them asynchronously.

- **Lower cold-start latency.** Eliminates cold process spawn delay (roughly 300ms to 800ms, unmeasured).
- **Higher idle memory use.** Keeps standby browser processes resident even when no clients are connected, and complicates binding durable Profiles securely to pre-started processes.

## When

Revisit when measured cold-start latency limits high-velocity batch automation throughput. Occasional or long-lived Sessions do not justify the extra memory and pool state complexity.
