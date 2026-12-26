This file describes the things Surf works with, as concepts. For each concept, it says what it is, what identifies it, how it relates to others, how it changes over its life and what must always hold. It says nothing of how each is stored.

## At a glance

Surf's concepts fall into three groups covering the runtime boundary, Session state and interactive inspection. In the entity diagram below, `||` means exactly one, `o|` means zero or one, `o{` means zero or more and `|{` means one or more.

| Concept | Group | What it is |
| --- | --- | --- |
| [Container](#runtime) | Runtime | Deployable `x86_64-linux` OCI image hosting OS services, Chromium and the Gateway |
| [Gateway](#runtime) | Runtime | Single-port control plane managing Sessions, Profiles, API routes and tunnels |
| [Upstream Proxy](#runtime) | Runtime | External HTTP or SOCKS server carrying outbound browser traffic |
| [Session](#sessions-and-profiles) | Sessions and Profiles | Live Chromium process managed under a unique Session ID |
| [Profile](#sessions-and-profiles) | Sessions and Profiles | Named durable state holding cookies, logins and site storage across Sessions |
| [Ephemeral Session](#sessions-and-profiles) | Sessions and Profiles | Session without a Profile whose temporary state vanishes on stop |
| [Pinned Session](#sessions-and-profiles) | Sessions and Profiles | Session marked to remain active with zero Client Connections |
| [Client Connection](#sessions-and-profiles) | Sessions and Profiles | Active CDP or VNC WebSocket attached to a Session |
| [Cockpit](#inspection) | Inspection | Embedded web dashboard for launching, viewing and stopping Sessions |
| [Page View](#inspection) | Inspection | Single-tab viewport stream delivered over CDP |
| [Desktop View](#inspection) | Inspection | Container-wide graphical stream delivered over VNC |

## Runtime

The runtime group describes the boundary around every Surf deployment.

A **Container** is one deployable `x86_64-linux` OCI image such as `surf:0.1.0` that hosts the authentic Linux OS foundation, stock `ungoogled-chromium` and one Gateway (C-02, C-10, C-11). It is identified by its image tag and digest.

The **Gateway** is the single-port control plane running inside a Container (C-01). It accepts requests from Automation Callers and Container Operators, enforces optional authentication and owns every active Session (EP-02).

An **Upstream Proxy** is an external HTTP or SOCKS server such as `http://proxy.example:8080` (C-08). A Container may define one default Upstream Proxy, and an individual Session may override it at creation time.

## Sessions and Profiles

This group covers how browser processes relate to durable state, temporary storage and connected clients. The formal invariants and transitions are verified in [sessions.als](models/sessions.als). This diagram shows the relationships between Gateway, Session, Profile and Client Connection.

```mermaid
erDiagram
  GATEWAY ||--o{ SESSION : manages
  GATEWAY ||--o{ PROFILE : sees
  PROFILE o|--o| SESSION : binds
  SESSION ||--o{ CLIENT_CONNECTION : serves
```

A **Session** is a managed Chromium instance identified by a unique Session ID such as `job-42` inside one Gateway. A Session runs either headless or headful, holds at most one durable Profile, and starts in `INACTIVE`, moves to `ACTIVE` when launched and passes through `TERMINATING` when stopped. This diagram shows the lifecycle states of one Session.

```mermaid
stateDiagram-v2
  [*] --> INACTIVE
  INACTIVE --> ACTIVE : Launch or first connect
  ACTIVE --> ACTIVE : Client attach, disconnect (remaining or pinned), or pin
  ACTIVE --> TERMINATING : Last unpinned disconnect, terminate, or shutdown
  TERMINATING --> INACTIVE : Process stopped and scratch cleared
```

A **Profile** is a named durable browser identity such as `shopping` that holds cookies, logins and site storage across Sessions (C-04). It is identified by its Profile ID. At most one `ACTIVE` Session may bind a given Profile at any time, and stopping that Session leaves the Profile intact.

An **Ephemeral Session** is a Session created without a Profile (C-03). It owns temporary scratch state created on launch and deleted during `TERMINATING`. Every Session binds either one durable Profile or one temporary scratch location, never both and never neither.

A **Pinned Session** is an `ACTIVE` Session explicitly launched or pinned for ongoing operator access (C-06). It remains `ACTIVE` even with zero Client Connections until terminated or until the Gateway shuts down.

A **Client Connection** is an active WebSocket tunnel carrying CDP commands or VNC frames to a Session (C-05). Multiple Client Connections may attach to one Session simultaneously. A client's `Browser.close` ends only that Client Connection and never terminates a Session that still has other clients or is pinned.

## Inspection

This group covers the human-facing surfaces built for watching and driving running Sessions. Whether these surfaces remain in the first release is open in [D-0011](../decisions/0011-cockpit-and-vnc-scope.md).

The **Cockpit** is the embedded web dashboard served by the Gateway for starting Pinned Sessions, listing active Sessions, choosing a Profile such as `shopping` and opening live views (J-05).

**Page View** is a single-tab interactive viewport stream rendered from CDP screencast frames and mouse or keyboard events.

**Desktop View** is a full-compositor graphical stream carrying the Container's single Cage Wayland surface over VNC. Because one Container hosts one compositor, concurrent headful Sessions share that visual desktop.

## Decisions

Only one decision directly shapes these concepts today.

- [D-0011 Cockpit and VNC scope for the first release](../decisions/0011-cockpit-and-vnc-scope.md)
