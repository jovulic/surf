{
  pkgs,
  s6service,
  user,
  cage,
  dbus,
  proxy,
  timezone,
  pxy,
  browser ? "chromium",
  browserPkg ? pkgs.ungoogled-chromium,
  ...
}:
let
  name = "pxy";
  browserPkgs = [ browserPkg ];

  pxyConfig = pkgs.writeText "pxy-config.json" (
    builtins.toJSON {
      log = {
        level = "INFO";
        format = "TEXT";
      };
      service = {
        bindAddress = ":8080";
        browser = pkgs.lib.toUpper browser;
      };
    }
  );

  service = s6service.build {
    inherit name;
    runScript = ''
      set -eu
      ready=0
      for _ in $(seq 1 50); do
        if [ -S "$XDG_RUNTIME_DIR/bus" ] && [ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; then
          ready=1
          break
        fi
        sleep 0.2
      done
      if [ "$ready" -ne 1 ]; then
        echo "Timed out waiting for D-Bus session or Wayland socket" >&2
        exit 1
      fi

      export HOME=${user.user.home}
      exec s6-setuidgid ${user.user.name} ${pxy}/bin/pxy start --config ${pxyConfig}
    '';
    dependencies = [
      user.init.name
      cage.service.name
      dbus.service.name
      dbus.sessionService.name
      proxy.service.name
      timezone.service.name
    ];
  };
in
{
  inherit pxy;
  container = {
    root = {
      paths = [
        pkgs.curl
        pxy
        service
      ]
      ++ browserPkgs;
    };
  };
  service = {
    inherit name;
  };
}
