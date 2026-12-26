{
  description = "A containerized browser.";

  inputs = {
    nixpkgs.url = "nixpkgs/nixos-26.05";
  };

  outputs =
    { ... }@inputs:
    let
      inherit (inputs) nixpkgs;
      inherit (inputs.nixpkgs) lib;
      systems = [
        "aarch64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
        "x86_64-linux"
      ];
      eachSystem =
        f:
        lib.genAttrs systems (
          system:
          f {
            pkgs = import nixpkgs {
              inherit system;
              config.allowUnfree = true;
            };
            inherit system;
          }
        );
      version = lib.strings.removeSuffix "\n" (builtins.readFile ./version.txt);
      commitHashShort =
        if (builtins.hasAttr "shortRev" inputs.self) then
          inputs.self.shortRev
        else
          inputs.self.dirtyShortRev;
      containerRegistry = "ghcr.io/jovulic";
    in
    {
      formatter = eachSystem ({ pkgs, ... }: pkgs.nixfmt-tree);
      devShells = eachSystem (
        { pkgs, ... }:
        let
          bws = pkgs.callPackage ./bws { };
        in
        {
          default = pkgs.mkShell {
            packages = [
              pkgs.git
              pkgs.bash
              pkgs.just
              pkgs.nixfmt
              pkgs.go
              pkgs.golangci-lint
              pkgs.alloy6
              pkgs.openspec
              pkgs.podman
              bws.chrome
              pkgs.gotools
              pkgs.wire
              pkgs.templ
              pkgs.wf-recorder
              pkgs.cage
              pkgs.wlrctl
              pkgs.psmisc
              pkgs.slurp
              pkgs.jq
              pkgs.gst_all_1.gstreamer
              pkgs.gst_all_1.gst-plugins-base
              pkgs.gst_all_1.gst-plugins-good
              pkgs.gst_all_1.gst-plugins-bad
              pkgs.gst_all_1.gst-plugins-ugly
              pkgs.gst_all_1.gst-libav
              pkgs.cage
            ];
            OPENSPEC_TELEMETRY = "0";
            shellHook = ''
              timezone=$(readlink -f /etc/localtime | sed 's/\/.*zoneinfo\///')
              export TZ="$timezone"
            '';
          };
        }
      );
      packages = eachSystem (
        { pkgs, ... }:
        let
          pxy = pkgs.callPackage ./pxy { };
          bws = pkgs.callPackage ./bws { };
          mkImg =
            browser:
            let
              browserPkg = bws.chrome;
            in
            pkgs.callPackage ./img {
              inherit
                nixpkgs
                version
                commitHashShort
                pxy
                browser
                browserPkg
                ;
            };
        in
        {
          default = mkImg "chrome";
          img-chrome = mkImg "chrome";
          pxy = pxy;
          chrome = bws.chrome;
        }
      );
      apps = eachSystem (
        { pkgs, ... }:
        let
          createApp = text: {
            type = "app";
            program = "${
              pkgs.writeShellApplication {
                name = "script";
                inherit text;
              }
            }/bin/script";
          };

          # Helper to generate tags and scripts for a browser.
          mkImgApp =
            browser: isDefault:
            let
              local = "localhost/surf:${version}-${commitHashShort}-${browser}";
              suffixes = [ "-${browser}" ] ++ (lib.optional isDefault "");
              remoteTags = lib.concatMap (suffix: [
                "${containerRegistry}/surf:${version}-${commitHashShort}${suffix}"
                "${containerRegistry}/surf:${version}${suffix}"
              ]) suffixes;
            in
            {
              inherit local;
              build = ''
                "$(nix build .#img-${browser} --print-out-paths)" | podman load
                ${lib.concatMapStrings (tag: "podman tag \"${local}\" \"${tag}\"\n") remoteTags}'';
              push = lib.concatMapStrings (tag: "podman push \"${tag}\"\n") remoteTags;
            };
          chrome = mkImgApp "chrome" true;
        in
        {
          default = createApp ''
            "$(nix build .#img-chrome --print-out-paths)" | podman load
            exec podman run -e TZ="$TZ" -p 8080:8080 -p 9222:9222 --rm -it "${chrome.local}"
          '';
          shell = createApp ''
            "$(nix build .#img-chrome --print-out-paths)" | podman load
            exec podman run -e TZ="$TZ" --rm -it "${chrome.local}" /bin/sh
          '';
          build = createApp chrome.build;
          push = createApp chrome.push;
        }
      );
    };
}
