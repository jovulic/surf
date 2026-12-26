## 1. Fix Gateway packaging, flake targets and release workflow

- [ ] 1.1 Update `vendorHash` in `pxy/default.nix` to match `pxy/go.mod` and verify `nix build .#pxy` succeeds.
- [ ] 1.2 Narrow `systems` in `flake.nix` to `[ "x86_64-linux" ]`, drop unused devShell packages (`wf-recorder`, `wlrctl`, `slurp`, `gst_all_1.*` and duplicate `pkgs.cage`), remove `-p 9222:9222` from `apps.default` and remove the unused `capture_test` recipe from `pxy/justfile`.
- [ ] 1.3 Fix the tag-push git remote URL in `.github/workflows/release.yml` from `jovulic/release-please-action.git` to `jovulic/surf.git`.
- [ ] 1.4 Run `nix develop -c just check` and confirm it passes.

## 2. Align Container modules with surf user and authentic OS services

- [ ] 2.1 Rename runtime user `nomad` to `surf` (`1001:1001`) in `img/modules/user.nix`, add a `user-init` s6 oneshot creating `/home/surf`, `/home/surf/.config/surf/profiles` and `/run/user/surf` (`0700`, owned by `surf:surf`) and remove the dead `exec` field.
- [ ] 2.2 Stop using `pkgs.dbus.overrideAttrs` in `img/modules/dbus.nix` by passing `--config-file` to stock `pkgs.dbus`, and add a `dbus-session` longrun depending on `user-init` that runs as `surf` listening on `/run/user/surf/bus` (matching `DBUS_SESSION_BUS_ADDRESS`).
- [ ] 2.3 Update `img/modules/capture.nix` to run `wayvnc` as `surf` via `s6-setuidgid`, and update `img/modules/cage.nix` dependencies to use `user-init`, `dbus` and `dbus-session`.
- [ ] 2.4 Replace dead `container.root.exec` hooks in `img/modules/s6/default.nix` (create `/run` and `/var/run -> /run` symlink in a derivation) and `img/modules/fonts.nix` (add `fonts-init` oneshot running `fc-cache -fr` with `s6oneshot` passed from `img/modules/default.nix`).
- [ ] 2.5 Clean `img/modules/pxy.nix` (remove unused `browserDataDir` creation, `pkgs.wlrctl` and `desktop` JSON stanza; set default log level to `INFO`; depend on `user-init`, `cage`, `dbus` and `dbus-session`) and `img/default.nix` (remove `gst_all_1.*`, `GST_PLUGIN_SYSTEM_PATH_1_0` and `9222/tcp` exposure).
- [ ] 2.6 Update `img/justfile` format/check targets if needed, run `nix develop -c just check` and confirm it passes.

## 3. Update integration tests and verify built Container image

- [ ] 3.1 Remove `-p 9222:9222` from `podman run` arguments in `tst/orchestrate.go`.
- [ ] 3.2 Run `nix develop -c just cit` and confirm both core (CDP and VNC) and proxy integration suites pass.
- [ ] 3.3 Inspect the running Container inside Podman to verify `surf` owns `dbus-daemon --session`, `cage`, `pipewire`, `wireplumber`, `pipewire-pulse`, `wayvnc` and `pxy`, that `/run/user/surf/bus` and `/run/user/surf/wayland-0` sockets exist, that `TZ` and `PROXY_URL` propagate, that `ExposedPorts` contains only `8080/tcp` and that `GET /health` returns `200`.
- [ ] 3.4 Run `nix develop -c just check` and confirm it passes.

## 4. Update decisions

- [ ] 4.1 Remove the resolved `Code to change` bullets from `/doc/decisions/0008-rootless-container-surf-user.md`, `/doc/decisions/0010-x86-64-linux-target.md`, `/doc/decisions/0016-repository-tooling-and-commits.md` and `/doc/decisions/0017-podman-container-integration-tests.md` (deleting `## Code to change` where empty).
- [ ] 4.2 Run `nix develop -c just check` and verify doc links and formatting pass.

## 5. Review before archive

- [ ] 5.1 Run the before-archive review with fresh subagents via the `review-change` skill, as `/doc/engineering/08_SOURCE.md#change-reviews` sets out, and bring all findings to the project owner.
- [ ] 5.2 Apply accepted review edits (making no commit if nothing is accepted) and confirm `nix develop -c just check` passes.
