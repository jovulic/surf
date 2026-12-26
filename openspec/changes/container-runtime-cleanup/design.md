## Context

Current `img/` modules were built incrementally before the repository adopted its target design in [/doc/engineering/11_CONTAINER.md](/doc/engineering/11_CONTAINER.md) and [/doc/decisions/0008-rootless-container-surf-user.md](/doc/decisions/0008-rootless-container-surf-user.md). The image build currently fails because `pxy/default.nix` has an outdated `vendorHash` after `github.com/a-h/templ` was added, and `img/modules/dbus.nix` uses `pkgs.dbus.overrideAttrs` merely to copy two config files, triggering a full `dbus-1.16.2` source compilation. Meanwhile `img/default.nix` ignores every module's `container.root.exec` field, so font cache generation, `/var/run` symlinking and home-directory ownership hooks never execute.

## Goals / Non-Goals

**Goals:**
- Restore a clean, cached Nix build for `.#pxy` and `.#img-chrome` on `x86_64-linux`.
- Enforce the `surf:surf` (`1001:1001`) privilege model across every application service including `wayvnc` and a working D-Bus session bus.
- Replace dead `container.root.exec` hooks with real derivations or `s6-overlay` oneshots.
- Drop dead bloat (`gst_all_1.*`, `wlrctl`, `wf-recorder`, `slurp`, duplicate `pkgs.cage`, `9222/tcp`, `desktop` config stanza, `~/.config/${browser}-data`).
- Narrow `flake.nix` to `x86_64-linux` and fix the release tag-push git remote in `.github/workflows/release.yml`.

**Non-Goals:**
- Changing Go runtime configuration loading or adding `SURF_SECRET` / `SURF_PROFILES_DIR` env overrides (follow-up change for [D-0009](/doc/decisions/0009-runtime-config-and-auth.md)).
- Changing `/v1/` API routes, `Browser.Endpoint()` or `BrowserManager` locking (follow-up change for [D-0012](/doc/decisions/0012-aip-http-websocket-api.md), [D-0014](/doc/decisions/0014-browser-level-cdp-endpoint.md), [D-0015](/doc/decisions/0015-session-lifecycle-and-storage.md)).
- Vendoring `noVNC` or redesigning the Cockpit UI (follow-up change for [D-0011](/doc/decisions/0011-cockpit-and-vnc-scope.md)).

## Decisions

All design choices already align with [D-0008](/doc/decisions/0008-rootless-container-surf-user.md), [D-0010](/doc/decisions/0010-x86-64-linux-target.md), [D-0016](/doc/decisions/0016-repository-tooling-and-commits.md) and [D-0017](/doc/decisions/0017-podman-container-integration-tests.md). No new architectural decisions are introduced; implementation details follow below:

- **Stock `pkgs.dbus` with `--config-file`:** Stop calling `pkgs.dbus.overrideAttrs` in `img/modules/dbus.nix`. Write `dbus-system.conf` and `dbus-session.conf` via `pkgs.writeText` and pass `--config-file` directly to stock `pkgs.dbus`'s `dbus-daemon`. Add a `dbus-session` longrun depending on `user-init` that executes `s6-setuidgid surf dbus-daemon --session --nofork --address="unix:path=${xdgRuntimeDir}/bus" --config-file="${dbusSessionConf}"`. Update `dbus-session.conf` to drop `<listen>unix:tmpdir=/tmp</listen>` in favor of explicit `--address` (or `unix:path=/run/user/surf/bus`). This avoids rebuilding `dbus` from source while supplying a real session bus at `$XDG_RUNTIME_DIR/bus`.
- **Single `user-init` oneshot for `surf` directories:** Rename `nomad` to `surf` in `img/modules/user.nix` and add a `user-init` s6 oneshot creating `/home/surf`, `/home/surf/.config/surf/profiles` and `/run/user/surf` (`chmod 700`, `chown -R surf:surf`). Remove the redundant `cage-init` chown/mkdir duplication in `img/modules/cage.nix` and unused `browserDataDir` creation in `img/modules/pxy.nix`.
- **Replace dead `container.root.exec` hooks:**
  - `img/modules/s6/default.nix`: create `$out/run` and `$out/var/run -> /run` inside a small `s6Root` derivation.
  - `img/modules/fonts.nix`: add a `fonts-init` s6 oneshot running `fc-cache -fr` after ensuring `/var/cache/fontconfig` exists (falling back to a Nix-generated cache directory if read-only rootfs mode fails during Podman verification).
  - `img/modules/user.nix`: handled by `user-init` oneshot.
  - `img/default.nix`: drop unused `exec` fields cleanly across all modules so nothing falsely claims to run root hooks.
- **Unprivileged `wayvnc`:** Run `capture` service with `exec s6-setuidgid ${user.user.name} wayvnc --render-cursor 127.0.0.1 5900` in `img/modules/capture.nix`, passing `user` from `img/modules/default.nix` (already wired).
- **Lean `img/` and `flake.nix`:** Update `pxy/default.nix` `vendorHash` to `sha256-gn8Jly7bCQnJ0Oy6X6/kc7JyIANbEpNs1fpDxlSUYgI=`. Remove `gst_all_1.*` and `GST_PLUGIN_SYSTEM_PATH_1_0` from `img/default.nix`. Remove `pkgs.wlrctl`, `desktop` stanza and `DEBUG` log default (change to `INFO`) from `img/modules/pxy.nix`. Remove `"9222/tcp"` from `img/default.nix`, `flake.nix` `apps.default`, and `tst/orchestrate.go`. Narrow `flake.nix` `systems` to `[ "x86_64-linux" ]` and drop unused devShell packages (`wf-recorder`, `wlrctl`, `slurp`, `gst_all_1.*`, duplicate `pkgs.cage`). Remove unused `capture_test` from `pxy/justfile`. Fix `jovulic/release-please-action.git` to `jovulic/surf.git` in `.github/workflows/release.yml`.

## Risks / Trade-offs

- **Persistent volume ownership change (`nomad` -> `surf`)** → UID/GID remains `1001:1001`, so existing host mounts owned by `1001:1001` continue to work without chown.
- **Font cache generation inside read-only container root** → Verify during Podman CIT that `fc-cache` succeeds without errors (and prefer a Nix-generated cache dir under `/var/cache/fontconfig` if rootfs writes fail in read-only setups).
- **`dbus-daemon --session` permission to bind `/run/user/surf/bus`** → Enforced by declaring `user-init` as a dependency of `dbus-session` so `/run/user/surf` exists with `surf:surf` ownership before `dbus-session` starts.
- **Removed `pxy/default.nix` `vendorHash` mismatch on future Go edits** → Verified immediately with `nix build .#pxy` and `nix develop -c just cit`.
- **Removing `9222/tcp` breaks callers expecting direct DevTools port** → Port `9222` was never actually bound inside the container; all traffic already goes through `:8080` (`C-01`).
