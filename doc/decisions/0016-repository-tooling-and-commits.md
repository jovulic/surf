# D-0016 Repository tooling and commits

**Status:** DECIDED
**Area:** SOURCE, DELIVERY

## Context

Contributors and coding agents need pinned tool versions, one standard verification command, a clear place for detailed specs and refinement changes and consistent commit formatting across Go and Nix subsystems (T-04, EP-04).

## Decision

- Provide developer tools through the root Nix flake dev shell loaded via direnv, including `just`, `nixfmt`, `go`, `golangci-lint`, `wire`, `templ`, `alloy6` and `openspec` (with telemetry disabled), as described in [SOURCE](../engineering/08_SOURCE.md).
- Run common workflows through root `justfile` recipes (`just check`, `just format`, `just test`, `just cit`, `just model`).
- Plan behavior and code changes with OpenSpec in `openspec/`, and use three-letter Conventional Commit types including `spc`.

## Code to change

- Remove unused leftover packages (`wf-recorder`, `wlrctl`, `slurp`, `gst_all_1.*` and duplicate `pkgs.cage`) from `flake.nix` devShell and remove the unused `capture_test` recipe from `pxy/justfile`.

## Why

- The flake, `just` and three-letter commit types are the standard across the team's repositories, keeping Conventional Commits' scopes and `!` while reading evenly in a log.
- OpenSpec separates detailed specs and reviewable refinement changes from high-level design documents.

## Consequences

- Agents and CI invoke tools via `nix develop -c just <recipe>` so direnv is not required.
- Any new or changed `flake.nix` must be staged with `git add` before plain `nix develop` sees it.
