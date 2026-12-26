{
  pkgs,
  pxy,
  browser ? "chromium",
  browserPkg ? pkgs.ungoogled-chromium,
  ...
}:
let
  s6 = pkgs.callPackage ./s6 { };
  s6service = pkgs.callPackage ./s6/service.nix { };
  s6oneshot = pkgs.callPackage ./s6/oneshot.nix { };
  timezone = pkgs.callPackage ./timezone.nix { inherit s6oneshot; };
  user = pkgs.callPackage ./user.nix { inherit s6oneshot; };
  proxy = pkgs.callPackage ./proxy.nix { inherit s6oneshot; };
  dbus = pkgs.callPackage ./dbus.nix {
    inherit
      s6service
      s6oneshot
      user
      proxy
      timezone
      ;
  };
  pipewire = pkgs.callPackage ./pipewire.nix {
    inherit
      s6service
      user
      cage
      dbus
      ;
  };
  cage = pkgs.callPackage ./cage.nix {
    inherit
      s6service
      timezone
      proxy
      user
      dbus
      ;
  };
  fonts = pkgs.callPackage ./fonts.nix { };
  capture = pkgs.callPackage ./capture.nix {
    inherit
      s6service
      user
      cage
      ;
  };
  pxyMod = pkgs.callPackage ./pxy.nix {
    inherit
      pxy
      s6service
      user
      cage
      dbus
      proxy
      timezone
      browser
      browserPkg
      ;
  };
  enabledModules = [
    s6
    timezone
    user
    dbus
    proxy
    pipewire
    cage
    fonts
    capture
    pxyMod
  ];
in
{
  inherit s6;
  inherit timezone;
  inherit user;
  inherit dbus;
  inherit proxy;
  inherit pipewire;
  inherit cage;
  inherit fonts;
  inherit capture;
  pxy = pxyMod;
  inherit enabledModules;
}
