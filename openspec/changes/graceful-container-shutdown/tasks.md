## 1. Fix cage shutdown signal forwarding, foreground podman flags and CIT shutdown checks

- [x] 1.1 Update `img/modules/cage.nix` with the `surf` `bash` process-group `TERM`/`INT` forwarding wrapper.
- [x] 1.2 Drop `-it` from `flake.nix` (`apps.default`) and `README.md` Usage example (keeping `-it` in `apps.shell`).
- [x] 1.3 Add `testCageWrapper` (stub `cage` probe for unexpected exit propagation, direct `SIGTERM`, and direct `SIGINT`), `testGracefulSIGINTShutdown` (exit within 5 seconds, non-`137` exit code, all eight `s6-rc` services stopped), and `testGracefulSIGTERMShutdown` (`podman stop -t 5`, `<= 5s`, no `SIGKILL` warning, non-`137` exit code, all eight `s6-rc` services stopped) in `tst/main_runtime.go` and `tst/main.go`.
- [x] 1.4 Stage changes and run `nix develop -c just format`, `nix develop -c just check`, `nix develop -c just cit`, and a live foreground `SIGINT` test of `just run` (via `setsid`).

## 2. Update container and testing documentation

- [x] 2.1 Update `/doc/engineering/11_CONTAINER.md#display-and-capture` and `/doc/engineering/08_SOURCE.md#testing`.
- [x] 2.2 Run `nix develop -c just check` and verify doc style rules (zero semicolons, max 1 colon per sentence, valid links).

## 3. Before-archive review

- [x] 3.1 Run the before-archive review using the `review-change` skill (`built-specs` and `built-documents` reviewers) and present all findings to the project owner.
- [x] 3.2 Apply accepted edits from the review, re-verify with `nix develop -c just check` (and `nix develop -c just cit` if code changed), and archive. Make no review commit if nothing is accepted.
