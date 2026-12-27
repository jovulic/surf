This file describes Surf's source repository. It covers directory layout, tooling, local development, testing, coding rules, commits and change reviews.

## At a glance

Surf uses Go for the Gateway and integration harness, Nix for the browser package and OCI image, and `just` inside a Nix dev shell so every check runs through `just check` (T-04, EP-04).

## Layout

The repository splits into four three-letter subsystems plus documents and OpenSpec.

```
surf/
├── bws/        Browser package derivation (stock ungoogled-chromium)
├── doc/        Product, engineering, decision and deferral documents
├── img/        Declarative Nix container modules and image builder
├── openspec/   Detailed specs and reviewable change plans
├── pxy/        Go Gateway, Session manager and embedded Cockpit UI
├── tst/        Go and Podman container integration test harness
├── flake.nix   Pinned dev shell, packages and apps
├── justfile    Root command dispatcher
└── .envrc      direnv hook (use flake .)
```

Each subsystem keeps its own `justfile` delegated by the root `justfile`. Detailed behavior specs and active refinement plans live in `openspec/` rather than inside `doc/`.

## Tooling

All developer tools come from `flake.nix` and `flake.lock`, loaded automatically by direnv via `.envrc`. Agents and CI invoke commands through the dev shell as `nix develop -c just <recipe>`.

The dev shell supplies `just`, `nixfmt`, `go`, `golangci-lint`, `wire`, `templ`, `alloy6`, `openspec` (with telemetry disabled), `podman`, `jq`, `nodejs` and `actionlint`. The root `justfile` runs `just check` (`nixfmt --check` on `flake.nix`, `bws/` and `img/`, `golangci-lint` on `pxy/` and `tst/`, `actionlint` on `.github/workflows/`, and `openspec validate --all --strict`), `just format` (`nixfmt` and `go fmt`), `just test`, `just cit`, `just build`, `just run` and `just model <name>`.

## Local development

Setup and run steps live in the [README](../../README.md). Use `just pxy dev` to run the Gateway directly against `pxy/config.json`, or `just run` to build and boot the full container image on port `8080`. Foreground `just run` (and the README `podman run` example) omits `-it` so `Ctrl+C` forwards `SIGINT` to `/init`, while `just shell` keeps `-it` for an interactive shell.

## Testing

Surf verifies behavior at three levels.

- Unit tests in `pxy/` (`just test`) run both Node (`node --test`) tests for the embedded Page View CDP client and Go tests exercising `BrowserManager` lifecycles, durable vs ephemeral separation, `Browser.close` interception, authentication middleware, login flow, static assets and the VNC TCP bridge (C-03, C-04, C-05, C-06, C-09).
- Container integration tests in `tst/` (`just cit`) build and load the Nix image once across `core` and `proxy` suites in Podman, verifying OCI metadata, `user-init` `SURF_PROFILES_DIR` handling, `TZ`, non-root UID `1001` daemons, sockets, `execline` `pipeline -w`, `cage` wrapper signal handling, absent unused tools, baked `pxy-config.json`, `INFO`-default redacted logs (no `DEBUG`), `SURF_SECRET` authentication, `/health`, live CDP, VNC, a headless browser `noVNC` smoke check, s6 proxy environment files, container-wide `PROXY_URL` routing and per-request `?proxy_server=` override routing against port `8080`, and graceful `SIGINT` and `SIGTERM` shutdown (C-01, C-02, C-08, C-09, C-11, T-02, T-03).
- Formal verification (`just model sessions`) runs [sessions.als](models/sessions.als) with `alloy6` and writes receipts and witnesses under `.alloy/sessions/` (C-03, C-04, C-05, C-06).

## Code

Follow these rules across Go and Nix changes.

- Regenerate Google Wire injectors and Templ components with `just pxy generate` instead of editing `wire_gen.go` or `*_templ.go` by hand (EP-03).
- Guard `BrowserManager` state transitions with locks and atomic counters so concurrent HTTP and WebSocket connections never leak processes or double-close channels (EP-02).
- Pass `ctx` into all `log/slog` calls via `slogctx` so contextual request metadata persists across goroutines.
- Keep comments sparse and explain why rather than what, formatted as complete sentences ending with a period.
- Put one-time container prep in `img/modules/s6/oneshot.nix` callers and persistent application daemons in `img/modules/s6/service.nix` callers running as `surf:surf`, with only the D-Bus system bus remaining container UID 0 (C-02).

## Commits

A commit message is one short lowercase line, with a three-letter type and an optional scope, as [D-0016](../decisions/0016-repository-tooling-and-commits.md) sets out. For example, `dev: add openspec to the dev shell`, or `ftr(pxy): enforce profile id validation`. A `!` after the type or scope marks a breaking change, and `release-please-config.json` maps these types to changelog sections.

| Type | Use for |
| --- | --- |
| `ftr` | Behavior of Surf, new or changed |
| `fix` | Behavior that was wrong, made right |
| `ref` | Code changed, with behavior the same |
| `tst` | Tests alone |
| `doc` | Documents and guides |
| `spc` | OpenSpec proposals and specs, committed on their own |
| `dev` | Everything around Surf itself, including tools, builds and dev environment |
| `fmt` | Formatting alone |
| `add`, `upd`, `del` | A change no type above fits, named by what it does |

## Change reviews

OpenSpec changes go through two reviews using fresh, context-free subagents run via the `review-change` skill. The first review runs before apply, checking whether the proposal, specs, design and tasks hold up. The second runs before archive as the final task group in `tasks.md`, checking that the built code matches the change and documents. Reviewers receive only the change name, and the project owner decides every finding.

## Decisions

These decisions govern repository layout, libraries, tooling and testing.

- [D-0013 Go libraries and portal stack](../decisions/0013-go-libraries-and-portal-stack.md)
- [D-0016 Repository tooling and commits](../decisions/0016-repository-tooling-and-commits.md)
- [D-0017 Podman container integration tests](../decisions/0017-podman-container-integration-tests.md)
