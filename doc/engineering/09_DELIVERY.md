This file describes how Surf is built, checked and released as a container image.

## At a glance

Changes move from commits on `main` through Nix builds and Release Please tags to published `x86_64-linux` images on GitHub Container Registry (C-11, T-04). This diagram shows the release path.

```mermaid
flowchart LR
  Commit["Commit on main"] --> RP["Release Please"]
  RP --> Tag["Version tag and CHANGELOG"]
  Tag --> Build["nix run .#build (x86_64-linux)"]
  Build --> Push["podman push to ghcr.io"]
```

## Build

Nix evaluates and builds three primary outputs for `x86_64-linux` only (C-11, [D-0010](../decisions/0010-x86-64-linux-target.md)). It compiles the Go Gateway via `buildGoModule` in `pxy/default.nix`, pulls stock `pkgs.ungoogled-chromium` from `bws/chrome/` (C-10, [D-0007](../decisions/0007-stock-ungoogled-chromium.md)) and assembles the layered OCI image with `dockerTools.streamLayeredImage` in `img/default.nix` ([D-0001](../decisions/0001-nix-container-packaging.md)).

## Checks

Before merging, contributors run `just check`, `just test` and, for container changes, `just cit` ([SOURCE](08_SOURCE.md#testing), [D-0016](../decisions/0016-repository-tooling-and-commits.md), [D-0017](../decisions/0017-podman-container-integration-tests.md)). `.github/workflows/ci.yml` runs `nix develop -c just check` on pull requests and pushes to `main` on `ubuntu-latest`, while `just test` and `just cit` run locally.

## Releases

`.github/workflows/release.yml` runs Release Please on pushes to `main` using `release-please-config.json`, `version.txt` and `CHANGELOG.md`. When a release is created, the workflow moves major and minor tags, builds the image via `nix run .#build` and pushes tagged layers to `ghcr.io/jovulic/surf` with Podman.

## Decisions

These decisions shape packaging, target platforms and release automation.

- [D-0001 Nix container packaging](../decisions/0001-nix-container-packaging.md)
- [D-0007 Stock ungoogled-chromium](../decisions/0007-stock-ungoogled-chromium.md)
- [D-0010 Target x86_64-linux only](../decisions/0010-x86-64-linux-target.md)
- [D-0016 Repository tooling and commits](../decisions/0016-repository-tooling-and-commits.md)
- [D-0017 Podman container integration tests](../decisions/0017-podman-container-integration-tests.md)
