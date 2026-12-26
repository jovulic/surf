{
  pkgs,
  s6service,
  s6oneshot,
  user,
  cage,
  dbus,
  pxy,
  browser ? "chromium",
  browserPkg ? pkgs.ungoogled-chromium,
  ...
}:
let
  name = "pxy";
  browserDataDir = "${user.user.home}/.config/${browser}-data";
  browserPkgs = [ browserPkg ];

  init = s6oneshot.build {
    name = "${name}-init";
    upScript = ''
      mkdir -p "${browserDataDir}"
      chown -R ${user.user.name}:${user.user.name} ${user.user.home}
    '';
  };

  pxyConfig = pkgs.writeText "pxy-config.json" (
    builtins.toJSON {
      log = {
        level = "DEBUG";
        format = "TEXT";
      };
      service = {
        bindAddress = ":8080";
        browser = pkgs.lib.toUpper browser;
      };
      desktop = {
        enableCapture = true;
        method = "external";
        enableInput = true;
      };
    }
  );

  service = s6service.build {
    inherit name;
    runScript = ''
      # Run the Proxy as the user, it will manage the browser
      export HOME=${user.user.home}
      exec s6-setuidgid ${user.user.name} ${pxy}/bin/pxy start --config ${pxyConfig}
    '';
    dependencies = [
      cage.service.name
      dbus.service.name
      init.name
    ];
  };
in
{
  inherit pxy;
  container = {
    root = {
      paths = [
        pkgs.curl
        pkgs.wlrctl
        pxy
        init
        service
      ]
      ++ browserPkgs;
      exec = "";
    };
  };
  service = {
    inherit name;
  };
}
