## 1. Expand CIT harness orchestration, runtime assertions and proxy routing

- [ ] 1.1 Refactor `tst/orchestrate.go`, `tst/main.go` and `tst/justfile` (`buildAndLoadImage`, `startContainer`, `all` subcommand, `SURF_SECRET=sk_secret`, `TZ=America/New_York` in `core`, `GET /health` readiness poll, log-before-cleanup on timeout, error-returning test runners with guaranteed `podman rm -f` cleanup).
- [ ] 1.2 Add `tst/main_runtime.go` implementing `podman image inspect` checks, ephemeral `user-init` `SURF_PROFILES_DIR` checks, and running Container assertions (`TZ` `/etc/localtime`, directory ownership and mode, bounded `/proc` polling for all 7 UID `1001` daemons, socket checks as `surf`, `execlineb` `pipeline -w` exit `9` check, absent `wlrctl` and `gst-launch-1.0`, baked `pxy-config.json`, and `INFO`-only redacted `podman logs`).
- [ ] 1.3 Update `tst/main_core.go` to add `GET /health` `200`, auth enforcement (`401` unauthenticated and invalid token on `/v1/browsers` and `:connect`, `200` with valid Bearer token), and clean error returns while keeping `--no-orchestrate` working for HTTP and WebSocket checks.
- [ ] 1.4 Update `tst/main_proxy.go` to verify all six `/run/s6/container_environment` proxy files and run both default `PROXY_URL` (`:48081`, no `?proxy_server=`, target `192.0.2.1`) and override `?proxy_server=` (`:48082`, target `192.0.2.2`) routing tests with non-blocking mock proxies.
- [ ] 1.5 Run `nix develop -c just format`, `nix develop -c just check`, and `nix develop -c just cit` and verify all suites pass.

## 2. Add GitHub Actions CI check and test workflow

- [ ] 2.1 Create `.github/workflows/ci.yml` matching `.github/workflows/release.yml` conventions (`ubuntu-latest`, `actions/checkout@v4`, `cachix/install-nix-action@v31` with `github_access_token`, `permissions` with `contents: read`, pull-request and `push` `main` triggers, `concurrency` cancel-in-progress) running `nix develop -c just check` and `nix develop -c just test`.
- [ ] 2.2 Validate YAML syntax and run `nix develop -c just check`.

## 3. Update delivery and source documents and clear D-0017 code to change

- [ ] 3.1 Update `/doc/engineering/08_SOURCE.md#testing` to describe the expanded `just cit` checks and `/doc/engineering/09_DELIVERY.md#checks` to document `.github/workflows/ci.yml`.
- [ ] 3.2 Update `/doc/decisions/0017-podman-container-integration-tests.md` to record `.github/workflows/ci.yml` in `## Decision` and remove `## Code to change`.
- [ ] 3.3 Run `nix develop -c just check` and verify doc style rules (zero semicolons, max 1 colon per sentence, valid links).

## 4. Before-archive review

- [ ] 4.1 Run the before-archive review using the `review-change` skill (`built-specs` and `built-documents` reviewers) and present all findings to the project owner.
- [ ] 4.2 Apply accepted edits from the review and re-verify with `nix develop -c just check` (and `nix develop -c just cit` if `tst/` changed). Make no commit if nothing is accepted.
