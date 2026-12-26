## 1. Expand CIT harness orchestration, runtime assertions, noVNC smoke test and proxy routing

- [x] 1.1 Refactor `tst/orchestrate.go`, `tst/main.go` and `tst/justfile` (`buildAndLoadImage`, `startContainer` without `--rm`, `all` subcommand, `SURF_SECRET=sk_secret`, `TZ=America/New_York` in `core`, `GET /health` readiness poll with liveness check for fast crash-log capture, `signal.NotifyContext`, per-suite scoped `podman rm -f` cleanup, and error-returning runners).
- [x] 1.2 Add `tst/main_runtime.go` implementing `podman image inspect` checks, ephemeral `user-init` `SURF_PROFILES_DIR` checks (creating `/run/s6/container_environment` first), running Container assertions (`TZ` `/etc/localtime`, directory ownership and mode, bounded 15s `/proc` polling for all 7 UID `1001` daemons, socket checks as `surf`, `execlineb -P -c` `pipeline -w` exit `9` with `[probe] failing`, absent `wlrctl` and `gst-launch-1.0`, baked `pxy-config.json`), and `testRuntimeLogs` (`INFO`-only, `token=REDACTED`, no verbatim secret).
- [x] 1.3 Update `tst/main_core.go` to add `GET /health` `200`, auth enforcement (`401` unauthenticated and invalid Bearer on `/v1/browsers`, `401` unauthenticated on `:connect`, `200` with valid Bearer), headless CDP `testNoVNCSmoke` loading `/vnc?id=test-core` with the `surf_token` cookie, post-request `testRuntimeLogs` in orchestrated mode, and clean error returns while keeping `--no-orchestrate` working.
- [x] 1.4 Update `tst/main_proxy.go` to verify all six `/run/s6/container_environment` proxy files and run default `PROXY_URL` (`:48081`, no `?proxy_server=`, `192.0.2.1`) and override `?proxy_server=` (`:48082`, `192.0.2.2`) routing checks with mutex-protected hit slices, sequential Session close, 500 ms negative-check settle window, and 3s `Shutdown` timeout with `Close()` fallback.
- [x] 1.5 Run `nix develop -c just format`, `nix develop -c just check`, and `nix develop -c just cit` and verify all suites pass.

## 2. Add actionlint and GitHub Actions CI check workflow

- [x] 2.1 Add `pkgs.actionlint` to `flake.nix`, add `actionlint` to root `justfile` `check:`, and create `.github/workflows/ci.yml` matching `.github/workflows/release.yml` conventions (`ubuntu-latest`, `actions/checkout@v4`, `cachix/install-nix-action@v31` with `github_access_token`, `permissions` with `contents: read`, pull-request and `push` `main` triggers, `concurrency` cancel-in-progress) running `nix develop -c just check` only.
- [x] 2.2 Stage `flake.nix` and run `nix develop -c just format` and `nix develop -c just check`, verifying `actionlint` passes on both `.github/workflows/ci.yml` and `.github/workflows/release.yml`.

## 3. Update source, delivery and decision documents

- [x] 3.1 Update `/doc/engineering/08_SOURCE.md` (`#tooling` for `actionlint`, `#testing` for expanded `just cit` checks with trailing IDs `C-01, C-02, C-08, C-09, C-11, T-02, T-03`) and `/doc/engineering/09_DELIVERY.md#checks` (document `.github/workflows/ci.yml` running `just check` while `just test` and `just cit` stay local).
- [x] 3.2 Update `/doc/decisions/0016-repository-tooling-and-commits.md` to list `actionlint` in `## Decision`, and update `/doc/decisions/0017-podman-container-integration-tests.md` (`## Context`, `## Decision`, `## Why`, `## Consequences`) to record `.github/workflows/ci.yml` running `just check` with a link to `D-0016`, explain why `just test` and `just cit` remain local for v1, and remove `## Code to change`.
- [x] 3.3 Run `nix develop -c just check` and verify doc style rules (zero semicolons, max 1 colon per sentence, valid links).

## 4. Before-archive review

- [x] 4.1 Run the before-archive review using the `review-change` skill (`built-specs` and `built-documents` reviewers) and present all findings to the project owner.
- [x] 4.2 Apply accepted edits from the review, re-verify with `nix develop -c just check` (and `nix develop -c just cit` if `tst/` changed), and archive with `openspec archive cit-and-ci-verification --skip-specs -y`. Make no review commit if nothing is accepted.
