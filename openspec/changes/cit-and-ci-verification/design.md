## Context

Earlier changes implemented container hardening, runtime configuration and authentication, API and Session hardening, and Cockpit UI polish. Their unit tests run in `pxy/`, while `tst/` remained minimal: it omits `SURF_SECRET`, polls `HEAD /`, rebuilds the Nix image twice under `just cit`, skips runtime/metadata/`user-init` assertions, and never tests `PROXY_URL` without `?proxy_server=`. `.github/workflows/release.yml` also handles releases only. This change completes the remaining items listed in [D-0017](/doc/decisions/0017-podman-container-integration-tests.md).

## Goals / Non-Goals

**Goals:**

- Build and load the Nix OCI image once across `core` and `proxy` suites in `just cit`, with guaranteed Container cleanup on failure.
- Verify image metadata, `user-init` `SURF_PROFILES_DIR` behavior, `TZ`, ownership and modes, UID `1001` across all seven application daemons, socket accessibility, `execline` `pipeline -w`, absent unused tools, baked `pxy-config.json`, `INFO`-only redacted logs, `SURF_SECRET` auth enforcement, six s6 proxy env files, default `PROXY_URL` routing, and `?proxy_server=` override routing.
- Add `.github/workflows/ci.yml` matching `.github/workflows/release.yml` conventions to run `nix develop -c just check` and `nix develop -c just test` on pull requests and pushes to `main`.
- Update `/doc/engineering/08_SOURCE.md`, `/doc/engineering/09_DELIVERY.md`, and `/doc/decisions/0017-podman-container-integration-tests.md`.

**Non-Goals:**

- Running `just cit` inside GitHub Actions (Podman image builds and boots stay local for v1).
- Changing runtime behavior in `bws/`, `img/`, or `pxy/`.
- Adding automated browser-side `noVNC` rendering tests unless requested (see Open Questions).

## Decisions

1. **Single build and load across suites.** Split orchestration in `tst/orchestrate.go` into `buildAndLoadImage(ctx)` and `startContainer(ctx, imageTag, envVars, extraArgs)` with an `all` subcommand in `tst/main.go` invoked by `tst/justfile` for `suite="all"`. Suite runners return `error` instead of calling `log.Fatalf` so deferred `podman rm -f surf-cit-test` always executes. On readiness timeout, `podman logs surf-cit-test` is captured before cleanup runs.
2. **`/proc/[0-9]*` inspection instead of `ps -eo uid`.** The Container ships BusyBox `ps`, which rejects `-o uid`. Reading `/proc/[0-9]*/status` (`Uid:`), `comm`, and `cmdline` reliably checks real and effective numeric UID `1001` and distinguishes session-bus `dbus-daemon` (`dbus-session.conf`) from root's system bus (`dbus-system.conf`). Polling up to 15 seconds avoids races because `pipewire`, `wireplumber`, `pipewire-pulse`, and `wayvnc` start in parallel with `pxy` after `cage`.
3. **Top-level `Healthcheck` decoding in `podman image inspect`.** Podman places `Healthcheck` at `.[0].Healthcheck` and leaves `.[0].Config.Healthcheck` as `null`. Decoding top-level `Healthcheck` with a fallback to `Config.Healthcheck` works across Podman and Docker-shaped output.
4. **Ephemeral `user-init` invocation for `SURF_PROFILES_DIR`.** Booting full `/init` with a relative `SURF_PROFILES_DIR` fails in `pxy`'s `BuildConfig`. Running an ephemeral `podman run --rm --entrypoint /bin/sh <imageTag>` invoking `/etc/s6-overlay/s6-rc.d/user-init/up` directly with `/run/s6/container_environment/SURF_PROFILES_DIR` verifies existing-dir non-recursive chown, new-dir creation, and relative-path skip cleanly.
5. **Baked wrapper inspection plus live `execlineb` probe.** Checking `pipeline -w ` in `/etc/s6-overlay/s6-rc.d/user-init/up` and `/etc/s6-overlay/s6-rc.d/pxy/run`, then executing the `execlineb` binary referenced on line 1 of `user-init/up` with a command exiting `9`, proves both the wrapper template and `execlineb` semantics without modifying image services.
6. **Two mock proxies and non-blocking channels for `PROXY_URL` vs `?proxy_server=`.** Using `0.0.0.0:48081` (default) and `0.0.0.0:48082` (override), distinct Session IDs (`test-proxy-default` and `test-proxy-override`), non-blocking buffered channel sends, and distinct RFC 5737 targets (`192.0.2.1` and `192.0.2.2`) prevents unrelated Chromium traffic from causing false positives or blocking HTTP handlers.
7. **Run `just check` and `just test` in `.github/workflows/ci.yml`.** `devShells.default` already supplies `bws.chrome` and `nodejs`, and Go unit tests pass `--no-sandbox --headless=new` with fake shims, so running both commands in CI gives fast PR verification matching `/doc/engineering/09_DELIVERY.md#checks`. This matches the existing `actions/checkout@v4` and `cachix/install-nix-action@v31` setup in `.github/workflows/release.yml`.
8. **Include `specs/cit-and-ci/spec.md` for OpenSpec 1.3.1 strict validation.** `/openspec/config.yaml` notes specs cover Surf's own behavior while developer tooling belongs in `SOURCE`, `design.md`, and `tasks.md`. However, OpenSpec 1.3.1's `openspec validate --all --strict` (run by `just check`) rejects any active change without at least one delta spec. Including `specs/cit-and-ci/spec.md` keeps `just check` green and gives `built-specs` a verifiable contract for `tst/` and `.github/workflows/ci.yml`. On archive, the owner can either merge it or pass `--skip-specs`.

## Risks / Trade-offs

- **Nix build time inside `just cit` →** Building and loading once via `go run . all` halves build/load overhead compared to separate `core` and `proxy` invocations.
- **Parallel s6 service startup timing →** Bounded 15-second `/proc` polling tolerates `wireplumber`, `pipewire-pulse`, or `wayvnc` finishing `exec` shortly after `GET /health` returns `200`.
- **Host firewall or port conflicts on `48081`/`48082` →** Both ports bind `0.0.0.0` only for the duration of the `proxy` suite and shut down via `defer`.

## Migration Plan

No runtime migration is required. Once merged, `just cit` exercises the expanded harness and `.github/workflows/ci.yml` runs automatically on pull requests and pushes to `main`.

## Open Questions

1. Should `tst/main_core.go:testVNC()` stay protocol-only (binary `RFB` handshake over `:vnc`), or also add a lightweight headless-browser `noVNC` smoke test loading Cockpit Desktop View or `/vnc`?
2. Should `.github/workflows/ci.yml` run both `nix develop -c just check` and `nix develop -c just test`, or only `nix develop -c just check`?
3. When archiving this change, should `specs/cit-and-ci/spec.md` be merged into `openspec/specs/` or archived with `--skip-specs`?
