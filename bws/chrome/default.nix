{ pkgs, ... }:
pkgs.ungoogled-chromium.overrideAttrs (oldAttrs: {
  patches = (oldAttrs.patches or [ ]) ++ [ ];
})
