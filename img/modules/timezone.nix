{
  pkgs,
  s6oneshot,
  ...
}:
let
  name = "timezone";
  oneshot = s6oneshot.build {
    inherit name;
    type = "oneshot";
    upScript = ''
      if [ -n "''${TZ:-}" ] && [ -e "/usr/share/zoneinfo/''${TZ:-}" ]; then
        ln -sf "/usr/share/zoneinfo/''${TZ}" /etc/localtime
      fi
    '';
  };
  timezoneRoot = pkgs.runCommand "timezone-root" { } ''
    mkdir -p $out/usr/share
    ln -sf ${pkgs.tzdata.out}/share/zoneinfo $out/usr/share/zoneinfo
  '';
in
{
  container = {
    root = {
      paths = [
        timezoneRoot
        oneshot
      ];
      exec = "";
    };
  };
  service = {
    inherit name;
  };
}
