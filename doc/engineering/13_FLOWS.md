This file walks each of the product's journeys through Surf's design, step by step. Its purpose is to check that the design is complete, that every step has a home and that every concept it needs exists.

## At a glance

Each [journey](../product/01_PRODUCT.md#journeys) gets one table showing who takes each step, which [concepts](03_DOMAIN.md) it reads and writes, and which engineering document covers it. Routine request logging and Prometheus gauge updates are omitted from the tables below.

| Journey | Scope |
| --- | --- |
| [J-01 Run an Ephemeral Session](#j-01-run-an-ephemeral-session) | Core |
| [J-02 Reuse a durable Profile](#j-02-reuse-a-durable-profile) | Core |
| [J-03 Share an active Session](#j-03-share-an-active-session) | Core |
| [J-04 Route traffic through an Upstream Proxy](#j-04-route-traffic-through-an-upstream-proxy) | Core |
| [J-05 Launch and inspect a Session in the Cockpit](#j-05-launch-and-inspect-a-session-in-the-cockpit) | Open in [D-0011](../decisions/0011-cockpit-and-vnc-scope.md) |
| [J-06 Deploy and monitor the Container](#j-06-deploy-and-monitor-the-container) | Core |

## J-01 Run an Ephemeral Session

An Automation Caller connects to `job-42` without a Profile, runs CDP commands and disconnects.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| Connect to `:connect` | Automation Caller | Secret config | Request context | [API](04_API.md#paths), [AUTH](07_AUTH.md#authentication) |
| Acquire and provision | Gateway | Active Sessions | Ephemeral Session, scratch dir | [SESSIONS](12_SESSIONS.md#provision), [STORAGE](06_STORAGE.md#ephemeral-scratch) |
| Tunnel browser-level CDP | Gateway | Chromium `/json/version` | Client Connection | [SESSIONS](12_SESSIONS.md#proxy) |
| Disconnect and clean up | Gateway | Reference count, pin flag | Session removed, scratch deleted | [SESSIONS](12_SESSIONS.md#release-and-teardown) |

Check: complete.

## J-02 Reuse a durable Profile

An Automation Caller runs a Session bound to `shopping`, disconnects and later starts a new Session with the same Profile.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| Connect with `profile_id=shopping` | Automation Caller | Secret config | Request context | [API](04_API.md#paths), [AUTH](07_AUTH.md#authentication) |
| Check exclusivity and mount | Gateway | Active Profile bindings | Session bound to Profile | [SESSIONS](12_SESSIONS.md#acquire), [STORAGE](06_STORAGE.md#durable-profiles) |
| Reject competing Session | Gateway | Active Profile bindings | Error response | [API](04_API.md#writes), [SESSIONS](12_SESSIONS.md#acquire) |
| Disconnect preserving state | Gateway | Reference count | Session removed, Profile kept | [SESSIONS](12_SESSIONS.md#release-and-teardown), [STORAGE](06_STORAGE.md#retention) |

Check: complete.

## J-03 Share an active Session

Two Automation Callers connect to one running Session ID, and the first sends `Browser.close`.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| First client connects | Automation Caller | Active Sessions | Session, Client Connection | [SESSIONS](12_SESSIONS.md#acquire) |
| Second client attaches | Automation Caller | Active Sessions | Reference count, Client Connection | [SESSIONS](12_SESSIONS.md#acquire) |
| First sends `Browser.close` | Gateway | Incoming CDP JSON | Synthetic success response | [SESSIONS](12_SESSIONS.md#proxy) |
| First disconnects | Gateway | Reference count | Decremented count, Session kept | [SESSIONS](12_SESSIONS.md#release-and-teardown) |

Check: complete.

## J-04 Route traffic through an Upstream Proxy

An operator or caller sends browser traffic through `http://proxy.example:8080`.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| Configure default `PROXY_URL` | Container Operator | Container env | s6 proxy env, Gateway default | [CONTAINER](11_CONTAINER.md#environment-and-proxy), [OPERATIONS](10_OPERATIONS.md#infrastructure) |
| Optionally override per Session | Automation Caller | Query or form proxy value | Session launch config | [API](04_API.md#tunnels), [SESSIONS](12_SESSIONS.md#provision) |
| Launch Chromium with flag | Gateway | Effective Upstream Proxy | Chromium `--proxy-server` | [SESSIONS](12_SESSIONS.md#provision) |
| Forward outbound requests | Chromium | Target URL | Proxied HTTP or SOCKS traffic | [OVERVIEW](01_OVERVIEW.md#context) |

Check: complete.

## J-05 Launch and inspect a Session in the Cockpit

A Container Operator signs in to the Cockpit, starts a Pinned Session, views it and stops it.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| Sign in at `/login` | Container Operator | Shared secret | `surf_token` cookie | [AUTH](07_AUTH.md#authentication), [APP](05_APP.md#structure) |
| Launch Pinned Session | Container Operator | Durable Profile list | Pinned Session | [APP](05_APP.md#requests), [SESSIONS](12_SESSIONS.md#acquire) |
| Open Page View or Desktop View | Container Operator | Session state, `wayvnc` port | WebSocket stream | [APP](05_APP.md#requests), [CONTAINER](11_CONTAINER.md#display-and-capture) |
| Stop Session | Container Operator | Active Session ID | Session removed | [API](04_API.md#writes), [SESSIONS](12_SESSIONS.md#release-and-teardown) |

Check: complete for the current design, with first-release scope open in [D-0011](../decisions/0011-cockpit-and-vnc-scope.md).

## J-06 Deploy and monitor the Container

A Container Operator starts `surf:0.1.0` on a rootless Linux host with persistent storage and probes.

| Step | By | Reads | Writes | Covered in |
| --- | --- | --- | --- | --- |
| Pull and run image | Container Operator | OCI tag, env vars | Running rootless Container | [DELIVERY](09_DELIVERY.md#releases), [OPERATIONS](10_OPERATIONS.md#deployments) |
| Boot OS services as `surf` | `s6-overlay` | Env vars | D-Bus, Cage, PipeWire, `wayvnc`, Gateway | [CONTAINER](11_CONTAINER.md#supervision-and-privileges) |
| Probe `/health` and `/metrics` | Host runtime | Active Session count | Probe response, metrics text | [API](04_API.md#reads), [OPERATIONS](10_OPERATIONS.md#observability) |

Check: complete.
