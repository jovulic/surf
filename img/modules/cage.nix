{
  pkgs,
  s6service,
  timezone,
  proxy,
  user,
  dbus,
  ...
}:
let
  name = "cage";
  xdgRuntimeDir = user.user.xdgRuntimeDir;
  waylandDisplay = "wayland-0";

  service = s6service.build {
    inherit name;
    runScript = ''
      set -eu
      ready=0
      for _ in $(seq 1 50); do
        if [ -S /run/dbus/system_bus_socket ] && [ -S "${xdgRuntimeDir}/bus" ]; then
          ready=1
          break
        fi
        sleep 0.2
      done
      if [ "$ready" -ne 1 ]; then
        echo "Timed out waiting for D-Bus sockets" >&2
        exit 1
      fi

      # Keep cage alive with a dummy child; pxy spawns browser windows that attach to cage.
      # Unset WAYLAND_DISPLAY and DISPLAY so cage does not try to run nested.
      unset WAYLAND_DISPLAY
      unset DISPLAY
      # Forward termination signals to the process group so cage's dummy child exits too.
      exec s6-setuidgid ${user.user.name} ${pkgs.bash}/bin/bash -c '
        stopping=0
        on_term() {
          stopping=1
          trap "" TERM INT
          kill -TERM 0 2>/dev/null || true
        }
        trap on_term TERM INT
        cage -d -m last -- sleep infinity &
        cage_pid=$!
        if [ "$stopping" -eq 1 ]; then
          kill -TERM 0 2>/dev/null || true
          wait "$cage_pid" 2>/dev/null || true
          wait 2>/dev/null || true
          exit 0
        fi
        status=0
        wait "$cage_pid" || status=$?
        if [ "$stopping" -eq 1 ]; then
          wait "$cage_pid" 2>/dev/null || true
          wait 2>/dev/null || true
          exit 0
        fi
        trap "" TERM INT
        kill -TERM 0 2>/dev/null || true
        wait 2>/dev/null || true
        exit "$status"
      '
    '';
    dependencies = [
      user.init.name
      dbus.service.name
      dbus.sessionService.name
      proxy.service.name
      timezone.service.name
    ];
  };
in
{
  container = {
    env = {
      XDG_RUNTIME_DIR = xdgRuntimeDir;
      WAYLAND_DISPLAY = waylandDisplay;
      DBUS_SESSION_BUS_ADDRESS = "unix:path=${xdgRuntimeDir}/bus";
      HOME = user.user.home;
      WLR_BACKENDS = "headless";
      # Initialize an empty virtual input seat when no input devices are attached.
      WLR_LIBINPUT_NO_DEVICES = "1";
    };
    root = {
      paths = [
        pkgs.cage
        pkgs.coreutils
        service
      ];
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
