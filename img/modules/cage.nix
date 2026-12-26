{
  pkgs,
  s6service,
  s6oneshot,
  timezone,
  user,
  dbus,
  ...
}:
let
  name = "cage";
  xdgRuntimeDir = user.user.xdgRuntimeDir;
  waylandDisplay = "wayland-0";

  init = s6oneshot.build {
    name = "${name}-init";
    upScript = ''
      echo "Setting up Cage environment..."
      mkdir -p "${xdgRuntimeDir}"
      chmod 700 "${xdgRuntimeDir}"
      chown ${user.user.name}:${user.user.name} "${xdgRuntimeDir}"
    '';
  };

  appName = "${name}-app";
  appService = s6service.build {
    name = appName;
    runScript = ''
      # We run a dummy process to keep cage alive. The pxy service will start
      # the actual browser which will connect to cage.
      # NOTE: We unset WAYLAND_DISPLAY and DISPLAY to ensure cage does not
      # attempt to run in nested mode.
      unset WAYLAND_DISPLAY
      unset DISPLAY
      s6-setuidgid ${user.user.name} cage -d -m last -- sleep infinity
    '';
    dependencies = [
      dbus.service.name
      init.name
    ];
  };

  ready = s6oneshot.build {
    inherit name;
    type = "oneshot";
    upScript = ''
      echo "cage ready"
    '';
    dependencies = [
      timezone.service.name
      appName
    ];
  };

  cageRoot = pkgs.runCommand "cage-root" { } ''
    mkdir -p $out${xdgRuntimeDir}
  '';
in
{
  container = {
    env = {
      XDG_RUNTIME_DIR = xdgRuntimeDir;
      WAYLAND_DISPLAY = waylandDisplay;
      DBUS_SESSION_BUS_ADDRESS = "unix:path=${xdgRuntimeDir}/bus";
      HOME = user.user.home;
      WLR_BACKENDS = "headless";
      # We do not want cage to fail on startup due to no input devices. We want
      # it to initialize an empty virtual input seat.
      WLR_LIBINPUT_NO_DEVICES = "1";
    };
    root = {
      paths = [
        pkgs.cage
        pkgs.coreutils
        init
        appService
        ready
        cageRoot
      ];
      exec = "";
    };
  };
  service = {
    inherit name;
  };
  runtime = {
    env = {
      XDG_RUNTIME_DIR = xdgRuntimeDir;
      WAYLAND_DISPLAY = waylandDisplay;
    };
  };
}
