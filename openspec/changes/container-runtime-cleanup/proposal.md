## Why

The `x86_64-linux` OCI container image currently fails to build because `pxy/default.nix` carries a stale `vendorHash` and `img/modules/dbus.nix` overrides `pkgs.dbus` into a full source rebuild. In addition, the runtime container drops privileges inconsistently (`nomad` vs UID 0 `wayvnc`), lacks a listening D-Bus session bus at `$XDG_RUNTIME_DIR/bus`, carries unused GStreamer packages and dead `container.root.exec` hooks, exposes unused port `9222`, and still targets four Nix systems with a broken release tag remote. This change fixes the image build, aligns the container runtime with [D-0008](/doc/decisions/0008-rootless-container-surf-user.md), [D-0010](/doc/decisions/0010-x86-64-linux-target.md), [D-0016](/doc/decisions/0016-repository-tooling-and-commits.md) and [D-0017](/doc/decisions/0017-podman-container-integration-tests.md), and clears the path for subsequent Gateway and Cockpit work (`C-01`, `C-02`, `C-08`, `C-10`, `C-11`, `J-06`, `EP-01`, `EP-04`, `EP-05`).

## What Changes

- Update `pxy/default.nix` `vendorHash` so `.#pxy` and `.#img-chrome` evaluate and build cleanly.
- Rename the Container runtime user from `nomad` to `surf` (`1001:1001`) and drop all application services—including `wayvnc` and a new user D-Bus session bus—to `surf:surf`.
- Replace `pkgs.dbus.overrideAttrs` with stock prebuilt `pkgs.dbus` passing `--config-file`, and replace dead `container.root.exec` hooks in `img/modules/` with real derivations or `s6` oneshots.
- **BREAKING** Remove unused `9222/tcp` exposure from `img/default.nix`, `flake.nix` and `tst/orchestrate.go`, leaving `8080/tcp` as the single Gateway port (`C-01`).
- Remove unused GStreamer (`gst_all_1.*`), `pkgs.wlrctl`, `~/.config/${browser}-data` directory creation, the unused `desktop` JSON stanza from `img/modules/pxy.nix`, and set the baked Container log level from `DEBUG` to `INFO`.
- Narrow `flake.nix` `systems` to `x86_64-linux`, remove unused devShell packages (`wf-recorder`, `wlrctl`, `slurp`, `gst_all_1.*` and duplicate `pkgs.cage`), remove the unused `capture_test` recipe from `pxy/justfile`, and fix the tag-push remote URL in `.github/workflows/release.yml`.

Runtime environment-variable overrides (`SURF_SECRET`, `SURF_PROFILES_DIR`, `PROXY_URL` wiring), `/v1/` API and `BrowserManager` lifecycle hardening, and Cockpit UI / `noVNC` vendoring are out of scope and belong to follow-up changes.

## Capabilities

### New Capabilities
- `container-runtime`: Runtime contract for the `x86_64-linux` Surf Container image—including the `surf` privilege model, supervised OS services (`dbus`, `cage`, `pipewire`, `fonts`, `wayvnc`, `pxy`), single exposed port, startup environment propagation (`TZ`, `PROXY_URL`) and bundled stock `ungoogled-chromium`.

### Modified Capabilities

None. No baseline specs exist under `openspec/specs/` yet.

## Impact

- Affected files: `pxy/default.nix`, `pxy/justfile`, `img/default.nix`, `img/modules/user.nix`, `img/modules/dbus.nix`, `img/modules/cage.nix`, `img/modules/capture.nix`, `img/modules/fonts.nix`, `img/modules/pxy.nix`, `img/modules/s6/default.nix`, `img/modules/default.nix`, `flake.nix`, `tst/orchestrate.go`, `.github/workflows/release.yml`.
- Affected documents: clear resolved `Code to change` items in [D-0008](/doc/decisions/0008-rootless-container-surf-user.md), [D-0010](/doc/decisions/0010-x86-64-linux-target.md), [D-0016](/doc/decisions/0016-repository-tooling-and-commits.md) and [D-0017](/doc/decisions/0017-podman-container-integration-tests.md).
- Operators mounting durable Profile volumes must mount them writable by UID/GID `1001:1001` at `/home/surf/.config/surf/profiles` and connect only on port `8080`.
