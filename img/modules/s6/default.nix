{ pkgs, ... }:
let
  s6OverlayNoarch =
    let
      version = "3.2.0.2";
    in
    pkgs.fetchurl {
      url = "https://github.com/just-containers/s6-overlay/releases/download/v${version}/s6-overlay-noarch.tar.xz";
      sha256 = "sha256-bbzeFYo+eLm7FB17y1zLQh5WNSO6u+LGRHDnb0/QLa4=";
    };

  s6OverlayArch =
    let
      version = "3.2.0.2";
      arch = "x86_64";
    in
    pkgs.fetchurl {
      url = "https://github.com/just-containers/s6-overlay/releases/download/v${version}/s6-overlay-${arch}.tar.xz";
      sha256 = "sha256-WSiUVqsXYeJ3vUVqlec3wGsD7emRWL6yTxKxZakE9Hg=";
    };

  s6OverlayUnpacked = pkgs.runCommand "s6-overlay-unpacked" { } ''
    mkdir -p $out
    tar -C $out -xf ${s6OverlayNoarch}
    tar -C $out -xf ${s6OverlayArch}
  '';

  s6Root = pkgs.runCommand "s6-root" { } ''
    mkdir -p $out/run $out/var
    ln -s /run $out/var/run
  '';
in
{
  container = {
    root = {
      paths = [
        pkgs.busybox
        pkgs.execline
        pkgs.s6
        s6OverlayUnpacked
        s6Root
      ];
    };
    config = {
      path = "/command";
    };
  };
}
