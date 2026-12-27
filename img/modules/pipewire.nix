{
  pkgs,
  s6service,
  user,
  cage,
  dbus,
  ...
}:
let
  name = "pipewire";

  pwService = s6service.build {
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

      exec s6-setuidgid ${user.user.name} pipewire
    '';
    dependencies = [
      dbus.service.name
      dbus.sessionService.name
      cage.service.name
    ];
  };

  wpService = s6service.build {
    name = "wireplumber";
    runScript = ''
      set -eu
      ready=0
      for _ in $(seq 1 50); do
        if [ -S "$XDG_RUNTIME_DIR/pipewire-0" ]; then
          ready=1
          break
        fi
        sleep 0.2
      done
      if [ "$ready" -ne 1 ]; then
        echo "Timed out waiting for pipewire-0 socket" >&2
        exit 1
      fi

      exec s6-setuidgid ${user.user.name} wireplumber
    '';
    dependencies = [ pwService.name ];
  };

  pulseService = s6service.build {
    name = "pipewire-pulse";
    runScript = ''
      set -eu
      ready=0
      for _ in $(seq 1 50); do
        if [ -S "$XDG_RUNTIME_DIR/pipewire-0" ]; then
          ready=1
          break
        fi
        sleep 0.2
      done
      if [ "$ready" -ne 1 ]; then
        echo "Timed out waiting for pipewire-0 socket" >&2
        exit 1
      fi

      exec s6-setuidgid ${user.user.name} pipewire-pulse
    '';
    dependencies = [ pwService.name ];
  };
in
{
  container = {
    root = {
      paths = [
        pkgs.pipewire
        pkgs.wireplumber
        pwService
        wpService
        pulseService
      ];
    };
  };
}
