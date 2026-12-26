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
      s6-setuidgid ${user.user.name} pipewire
    '';
    dependencies = [
      dbus.service.name
      cage.service.name
    ];
  };

  wpService = s6service.build {
    name = "wireplumber";
    runScript = ''
      s6-setuidgid ${user.user.name} wireplumber
    '';
    dependencies = [ pwService.name ];
  };

  pulseService = s6service.build {
    name = "pipewire-pulse";
    runScript = ''
      s6-setuidgid ${user.user.name} pipewire-pulse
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
      exec = "";
    };
  };
}
