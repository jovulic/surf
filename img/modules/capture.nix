{
  pkgs,
  s6service,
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
            while [ ! -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; do
              echo "Waiting for $WAYLAND_DISPLAY..."
              sleep 1
            done

            echo "Starting wayvnc VNC server..."
            exec wayvnc --render-cursor 127.0.0.1 ${toString vncPort}
          '';
          dependencies = [ cage.service.name ];
        })
      ];
      exec = "";
    };
  };
  service = {
    inherit name;
  };
}
