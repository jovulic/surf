This file is the entry point to Surf's documents. It says what each one covers, how they fit together and how to keep them consistent.

## Purpose

The product documents say what Surf is, who it is for, why it exists and what it promises. The engineering documents say how it is built. Decisions record each choice and why it was made, and deferred items record work left for later on purpose. The documents describe the design Surf is built toward, whether or not it is built yet. Detail that matters only to someone writing the code lives in `openspec/` and the source code.

## Index

This table lists every document in reading order.

| Pillar | Document | Contents |
| --- | --- | --- |
| Product | [PRODUCT](product/01_PRODUCT.md) | Vision, users, concepts, journeys, tenets, constraints, non-goals and terms |
| Engineering | [OVERVIEW](engineering/01_OVERVIEW.md) | Context, building blocks, main flow and technology table |
| Engineering | [PRINCIPLES](engineering/02_PRINCIPLES.md) | Design-shaping facts and engineering principles |
| Engineering | [DOMAIN](engineering/03_DOMAIN.md) | Runtime, Session, Profile and Inspection concepts and invariants |
| Engineering | [API](engineering/04_API.md) | Single-port `/v1/` HTTP routes, AIP custom methods and WebSocket tunnels |
| Engineering | [APP](engineering/05_APP.md) | Embedded Cockpit UI and standalone Page View and Desktop View pages |
| Engineering | [STORAGE](engineering/06_STORAGE.md) | Ephemeral scratch directories and durable on-disk Profiles |
| Engineering | [AUTH](engineering/07_AUTH.md) | Optional shared-secret authentication across HTTP, WebSockets and UI |
| Engineering | [SOURCE](engineering/08_SOURCE.md) | Repository layout, Nix tooling, testing, code rules, commits and reviews |
| Engineering | [DELIVERY](engineering/09_DELIVERY.md) | Nix builds, checks and GHCR releases for `x86_64-linux` |
| Engineering | [OPERATIONS](engineering/10_OPERATIONS.md) | Rootless deployment, runtime env configuration, rollouts and observability |
| Engineering | [CONTAINER](engineering/11_CONTAINER.md) | `s6-overlay`, `surf` user, Cage, PipeWire, D-Bus, fonts, `wayvnc` and browser |
| Engineering | [SESSIONS](engineering/12_SESSIONS.md) | `BrowserManager` lifecycle, pinning, sharing and CDP/VNC proxying |
| Engineering | [FLOWS](engineering/13_FLOWS.md) | Step-by-step walk of every journey through the design |
| Engineering | [Models](engineering/models/README.md) | Formal Alloy model verifying Session lifecycle and Profile isolation invariants |
| Logs | [Decisions](decisions/README.md) | Every decision, with its status and a one-line summary |
| Logs | [Deferred](deferred/README.md) | Work left for later on purpose, and when it would be worth doing |

## Reading paths

Use these short paths depending on what you need to do.

- To learn Surf, read [PRODUCT](product/01_PRODUCT.md), then [OVERVIEW](engineering/01_OVERVIEW.md) and [FLOWS](engineering/13_FLOWS.md).
- To change Session lifecycle or API routing, read [OVERVIEW](engineering/01_OVERVIEW.md), [DOMAIN](engineering/03_DOMAIN.md), [API](engineering/04_API.md), [SESSIONS](engineering/12_SESSIONS.md) and [sessions.als](engineering/models/sessions.als).
- To change the Container image or services, read [PRINCIPLES](engineering/02_PRINCIPLES.md), [CONTAINER](engineering/11_CONTAINER.md), [OPERATIONS](engineering/10_OPERATIONS.md) and their linked decisions.

## Area map

Because Surf has more than eight engineering documents, this table maps each product journey to the engineering documents that carry it out.

| Journey | Engineering documents |
| --- | --- |
| J-01 Run an Ephemeral Session | [API](engineering/04_API.md), [AUTH](engineering/07_AUTH.md), [STORAGE](engineering/06_STORAGE.md), [SESSIONS](engineering/12_SESSIONS.md) |
| J-02 Reuse a durable Profile | [API](engineering/04_API.md), [STORAGE](engineering/06_STORAGE.md), [SESSIONS](engineering/12_SESSIONS.md) |
| J-03 Share an active Session | [API](engineering/04_API.md), [SESSIONS](engineering/12_SESSIONS.md) |
| J-04 Route traffic through an Upstream Proxy | [API](engineering/04_API.md), [OPERATIONS](engineering/10_OPERATIONS.md), [CONTAINER](engineering/11_CONTAINER.md), [SESSIONS](engineering/12_SESSIONS.md) |
| J-05 Launch and inspect a Session in the Cockpit | [APP](engineering/05_APP.md), [AUTH](engineering/07_AUTH.md), [CONTAINER](engineering/11_CONTAINER.md), [SESSIONS](engineering/12_SESSIONS.md) |
| J-06 Deploy and monitor the Container | [DELIVERY](engineering/09_DELIVERY.md), [OPERATIONS](engineering/10_OPERATIONS.md), [CONTAINER](engineering/11_CONTAINER.md) |

## IDs

Numbered items carry an ID whose prefix says what they are. Cite them in designs, tickets and reviews, such as "violates C-03".

| Prefix | Meaning | Defined in |
| --- | --- | --- |
| `P-nn` | User role | [PRODUCT](product/01_PRODUCT.md#users) |
| `J-nn` | Journey | [PRODUCT](product/01_PRODUCT.md#journeys) |
| `T-nn` | Tenet | [PRODUCT](product/01_PRODUCT.md#tenets) |
| `C-nn` | Constraint | [PRODUCT](product/01_PRODUCT.md#constraints) |
| `EP-nn` | Engineering principle | [PRINCIPLES](engineering/02_PRINCIPLES.md#principles) |
| `D-nnnn` | Decision | [Decisions](decisions/README.md) |
| `DF-nn` | Deferred item | [Deferred](deferred/README.md) |

IDs are never reused or renumbered. A moved or removed item keeps its ID as a one-line note of what happened to it.

## Example world

Examples across these documents follow one small world. A Container Operator deploys one Surf Container (`surf:0.1.0`) configured with optional Upstream Proxy `http://proxy.example:8080`. An Automation Caller runs Ephemeral Sessions such as `job-42` alongside durable Profile `shopping`.

## Maintenance

Follow these rules whenever editing documents under `doc/`.

- **Where things go.** The product document holds what the project owner signs off, and every commitment to users as a `C-nn` or `J-nn`. Engineering documents hold how it is built and cite each commitment's ID.
- **Each fact once.** Link to where a fact lives rather than restating it.
- **One term per thing,** defined once in bold where it is first explained, and listed in [Terms](product/01_PRODUCT.md#terms).
- **Documents explain, decisions argue.** A document says what is and links to the decision behind it. Reasons, worked examples, untested figures and code examples belong in decisions.
- **Current design only.** Open questions are OPEN decisions. Deferred work is a deferred item, mentioned only by decisions.
- **One shape per kind of document.** Each opens with a sentence saying what it covers, then At a glance, its own sections, then Decisions.
- **Plain writing.** Short sentences, one idea each. At most one colon per sentence, and no semicolons joining clauses. Links sit on the words they explain, and IDs appear as trailing tags.
- **Examples** use the example world, keys appear as code, tables include example rows and diagrams use Mermaid.
- **Numbering.** Documents are numbered in reading order. Inserting one renumbers those after it, and every link is updated in the same change.
