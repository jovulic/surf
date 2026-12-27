{ pkgs }:

pkgs.buildGoModule {
  pname = "pxy";
  version = "0.1.0";
  src = ./.;
  vendorHash = "sha256-gn8Jly7bCQnJ0Oy6X6/kc7JyIANbEpNs1fpDxlSUYgI=";
  subPackages = [ "." ];
}
