{ pkgs }:

pkgs.buildGoModule {
  pname = "pxy";
  version = "0.1.0";
  src = ./.;
  vendorHash = "sha256-4mRAA7fuC7gGxQCsLrRJTiSIHPtIBW1vq9/flM9ggLw=";
  subPackages = [ "." ];
}
