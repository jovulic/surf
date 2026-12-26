## 1. Fix Gateway packaging, flake targets and release workflow

- [x] 1.1 Update `vendorHash` in `pxy/default.nix` to match `pxy/go.mod` and verify `nix build .#pxy --no-link` succeeds.
- [x] 1.2 Narrow `systems` in `flake.nix` to `[ "x86_64-linux" ]`, drop unused devShell packages (`wf-recorder`, `wlrctl`, `slurp`, `gst_all_1.*` and duplicate `pkgs.cage`), remove `-p 9222:9222` from `apps.default` and remove the unused `capture_test` recipe from `pxy/justfile`.
- [x] 1.3 Delete the unused `git remote add gh-token ...` line from `.github/workflows/release.yml` (tags already push to `origin`).
- [x] 1.4 Run `nix develop -c just check` (after staging `flake.nix`) and confirm it passes.

## 2. Align Container modules with surf user and ordered OS services

- [x] 2.1 Update `img/modules/s6/oneshot.nix` and `img/modules/s6/service.nix` to use `pipeline -w { awk ... fflush() }` so wrapped command exit codes, foreground supervision and unbuffered line logging are preserved, and replace the dead `exec` in `img/modules/s6/default.nix` with an `s6Root` derivation creating `/run` and `/var/run -> /run`.
- [x] 2.2 Update `img/modules/user.nix` to accept `s6oneshot`, rename `nomad` to `surf` (`1001:1001`), add non-recursive `user-init` creating `/home/surf`, `/home/surf/.config`, `/home/surf/.config/surf`, `/home/surf/.config/surf/profiles` and `/run/user/surf` (with `chmod 700` on `/run/user/surf` only, `chown` only when UID/GID differs from `1001:1001`), and export `init = { name = init.name; };`.
- [x] 2.3 Update `img/modules/proxy.nix` to write the six proxy env files atomically via temp file + `mv` and export `service = { name = init.name; };`.
- [x] 2.4 Update `img/modules/dbus.nix` to accept `user`, `proxy` and `timezone`, use stock `pkgs.dbus` without `overrideAttrs`, switch `dbus-uuidgen` to `${pkgs.dbus}/bin/dbus-uuidgen`, remove `<pidfile>`, omit pre-touching empty `/etc/machine-id` and remove any zero-byte `/etc/machine-id` before `dbus-uuidgen --ensure`, set `<listen>unix:path=${user.user.xdgRuntimeDir}/bus</listen>` in `dbusSessionConf`, clear stale sockets, run both daemons via `exec ... dbus-daemon --nofork --nopidfile --config-file=...` (without `--system`/`--session`), wire `dbus-session` dependencies (`dbus-init`, `user.init.name`, `proxy.service.name`, `timezone.service.name`), and export `sessionService`.
- [x] 2.5 Update `img/modules/fonts.nix` to use `pkgs.makeFontsConf`, link each font package into its own non-colliding subdirectory under `/usr/share/fonts/`, and generate `/var/cache/fontconfig` declaratively at build time.
- [x] 2.6 Update `img/modules/cage.nix` (remove `cage-init`, `cageRoot`, dummy `ready` oneshot and `s6oneshot`; name the longrun `cage`; add bounded D-Bus socket wait and `exec`; depend on `user.init.name`, `dbus.service.name`, `dbus.sessionService.name`, `proxy.service.name`, `timezone.service.name`), `img/modules/pipewire.nix` (add `dbus.sessionService.name` dep, bounded D-Bus and `pipewire-0` socket waits and `exec`), `img/modules/capture.nix` (add `user` arg, bounded Wayland socket wait and `exec s6-setuidgid surf wayvnc`), and `img/modules/pxy.nix` (remove `pxy-init`, `browserDataDir`, `pkgs.wlrctl`, `desktop` stanza and `s6oneshot`; set `log.level = "INFO"`; add bounded socket wait and deps).
- [x] 2.7 Wire updated module arguments in `img/modules/default.nix`, remove all remaining empty `exec = "";` attributes across all ten `img/modules/*` files, and update `img/default.nix` to remove `gst_all_1.*`, `GST_PLUGIN_SYSTEM_PATH_1_0`, `"9222/tcp"` exposure and the `"/run"` OCI volume.
- [x] 2.8 Run `nix develop -c just format` and `nix develop -c just check` and confirm both pass.

## 3. Update integration tests and verify built Container image

- [x] 3.1 Remove `-p 9222:9222` from `podman run` arguments in `tst/orchestrate.go`.
- [x] 3.2 Run `nix develop -c just cit` and confirm both core (CDP and VNC) and proxy integration suites pass.
- [x] 3.3 Run `podman image inspect` plus a dedicated temporary Container with `TZ=America/New_York` and `PROXY_URL=http://proxy.example:8080` (cleaned up afterward) to verify every scenario in `specs/container-runtime/spec.md`: `surf` (`1001`) ownership of all seven app daemons, `/run/dbus/system_bus_socket`, `/run/user/surf/bus` (matching `DBUS_SESSION_BUS_ADDRESS`), `/run/user/surf/wayland-0`, `/home/surf/.config/surf/profiles` (`1001:1001`), `/run/user/surf` (`0700`), `/etc/fonts/fonts.conf` + non-colliding font subdirs + `/var/cache/fontconfig/*.cache-*`, `/etc/localtime` -> `America/New_York`, all six proxy files in `/run/s6/container_environment`, `ExposedPorts` only `8080/tcp`, `Volumes` excluding `/run`, `amd64`, absent `GST_PLUGIN_SYSTEM_PATH_1_0` / `wlrctl` / `gst-launch-1.0`, `HEALTHCHECK`, `INFO` default logs without `desktop`, `GET /health` `200`, and `execline` `pipeline -w` returning non-zero on failure.
- [x] 3.4 Run `nix develop -c just check` and confirm it passes.

## 4. Update decisions

- [ ] 4.1 Clear resolved `Code to change` items in `/doc/decisions/0008-rootless-container-surf-user.md`, `/doc/decisions/0010-x86-64-linux-target.md`, `/doc/decisions/0016-repository-tooling-and-commits.md` (removing empty `## Code to change` sections), remove bullet 5 and narrow bullet 4 in `/doc/decisions/0009-runtime-config-and-auth.md` to `pxy/internal/config/config.go` and `pxy/config.json`, and remove bullet 1 from `/doc/decisions/0017-podman-container-integration-tests.md`.
- [ ] 4.2 Run `nix develop -c just check` and verify doc links and formatting pass.

## 5. Review before archive

- [ ] 5.1 Run the before-archive review with fresh subagents via the `review-change` skill, as `/doc/engineering/08_SOURCE.md#change-reviews` sets out, and bring all findings to the project owner.
- [ ] 5.2 Apply accepted review edits (making no commit if nothing is accepted) and confirm `nix develop -c just check` passes.
