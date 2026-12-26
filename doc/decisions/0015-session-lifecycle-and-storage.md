# D-0015 Session lifecycle and storage

**Status:** DECIDED
**Area:** STORAGE, SESSIONS

## Context

The Gateway launches Chromium processes on demand inside one Container. Unneeded browsers waste memory, concurrent access to one Profile directory corrupts browser state and leftover ephemeral directories fill disk (C-03, C-04, C-06, EP-02).

## Decision

- Manage Sessions centrally in `BrowserManager` using atomic reference counting, explicit pinning for operator-launched Sessions and lazy shutdown when unpinned reference counts reach zero, as described in [SESSIONS](../engineering/12_SESSIONS.md) and verified in [sessions.als](../engineering/models/sessions.als).
- Store Ephemeral Sessions in temporary scratch directories deleted on exit, and store durable Profiles under `~/.config/surf/profiles/<profile_id>` by default (unless overridden per [OPERATIONS](../engineering/10_OPERATIONS.md#infrastructure)) with exclusive single-Session ownership, as described in [STORAGE](../engineering/06_STORAGE.md).

## Code to change

- Close the lock gap in `BrowserManager.Launch` between `GetOrCreate` and setting `Pinned` plus decrementing `RefCount`.
- Stop `BrowserManager.Release` from decrementing `RefCount` below zero on Pinned Sessions that have no active clients.
- Reject or validate mismatched `ProfileID`, `ProxyServer` or `Headless` parameters when attaching to an active Session ID in `GetOrCreate`.
- Release `bm.mu` around Chromium readiness polling (up to 15 seconds) and remove newly created ephemeral directories if `browser.Start` fails.
- Validate `ProfileID` and Session `ID` to prevent path traversal outside the Profile or temp directories.

## Why

- Lazy launch and reference-counted teardown keep idle memory low while supporting multi-client sharing on active Sessions.
- Exclusive durable Profile binding prevents Chromium singleton lock collisions and state corruption between concurrent Sessions.
- Ephemeral scratch storage keeps one-off scraping runs from accumulating state on disk.

## Consequences

- First connection to a cold Session waits for Chromium startup and CDP readiness.
- Operators mounting persistent storage must back the durable Profiles directory (`~/.config/surf/profiles` by default, or the configured override path) with a writable volume.

## Deferred

- [DF-03 Pre-warmed standby Session pool](../deferred/03-prewarmed-profile-pool.md)
