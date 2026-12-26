This file describes Surf's on-disk storage. It covers ephemeral scratch directories, durable Profile storage, isolation, schema changes, retention and recovery.

## At a glance

Surf keeps no database of its own. All browser state resides in Chromium `--user-data-dir` directories partitioned into two filesystem stores (C-03, C-04).

| Store | Built on | Holds | Written by |
| --- | --- | --- | --- |
| Ephemeral scratch | Temporary directory (`os.TempDir()`) | Disposable state for one Ephemeral Session | Chromium, removed by Gateway |
| Durable Profiles | Local directory (`~/.config/surf/profiles/` by default) | Persistent cookies, logins, caches and storage per Profile | Chromium |

## Ephemeral scratch

An Ephemeral Session such as `job-42` creates a directory under `os.TempDir()` named `surf-ephemeral-job-42` with owner-only permissions (`0700`). When the Session shuts down or is terminated, the Gateway deletes that directory completely (C-03). Ephemeral Sessions never write into the durable Profiles directory.

## Durable profiles

A Session naming a Profile such as `shopping` creates or reuses `~/.config/surf/profiles/shopping` by default under the `surf` user's home directory (`0700`) unless overridden via [OPERATIONS](10_OPERATIONS.md#infrastructure) ([D-0008](../decisions/0008-rootless-container-surf-user.md)). Operators persist Profiles across Container recreations by mounting a host volume at that path. Listing Profiles scans visible subdirectories of the base path in sorted order.

## Separation

Every Session receives its own `--user-data-dir`, isolating cookies, local storage and IndexedDB across concurrent browsers. `BrowserManager` ensures at most one active Session holds a given durable Profile ID at any moment, preventing Chromium singleton-lock conflicts and corruption (C-04, [D-0015](../decisions/0015-session-lifecycle-and-storage.md)). That invariant is formally checked in [sessions.als](models/sessions.als). Session and Profile IDs must be validated against path traversal so reads and deletes cannot escape their base directories.

## Migrations

Surf maintains no custom metadata schema. Chromium manages and migrates the internal layout of each `--user-data-dir` when upgraded between releases.

## Retention

Ephemeral scratch directories live only as long as their Session and are deleted immediately on stop, termination or Gateway shutdown (C-03). Initialized durable Profile directories persist until removed via `DELETE /v1/profiles/{id}` or directly from the filesystem or mounted volume, while brand-new directories created during a failed cold start are rolled back (C-04).

## Recovery

Ephemeral scratch is disposable and never recovered after exit. Durable Profiles rely on graceful Chromium process-group shutdown (`SIGTERM` before `SIGKILL`) to flush state cleanly, and operators handle backups and snapshots at the mounted volume layer.

## Decisions

These decisions govern filesystem layout and storage ownership.

- [D-0008 Rootless container and surf user](../decisions/0008-rootless-container-surf-user.md)
- [D-0015 Session lifecycle and storage](../decisions/0015-session-lifecycle-and-storage.md)
