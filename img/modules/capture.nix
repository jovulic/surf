{
  pkgs,
  s6service,
  user,
  cage,
  ...
}:
let
  name = "capture";
  vncPort = 5900;
in
{
  container = {
    root = {
      paths = [
        pkgs.wayvnc
        (s6service.build {
          inherit name;
          runScript = ''
            set -eu
            ready=0
            for _ in $(seq 1 50); do
              if [ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; then
                ready=1
                break
              fi
              sleep 0.2
            done
            if [ "$ready" -ne 1 ]; then
              echo "Timed out waiting for $WAYLAND_DISPLAY" >&2
              exit 1
            fi

            echo "Starting wayvnc VNC server..."
            exec s6-setuidgid ${user.user.name} wayvnc --render-cursor 127.0.0.1 ${toString vncPort}
          '';
          dependencies = [ cage.service.name ];
        })
      ];
    };
  };
  service = {
    inherit name;
  };
}
