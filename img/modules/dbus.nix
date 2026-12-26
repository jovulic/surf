{
  pkgs,
  s6service,
  s6oneshot,
  user,
  proxy,
  timezone,
  ...
}:
let
  name = "dbus";
  sessionName = "${name}-session";

  dbusSystemConf = pkgs.writeText "dbus-system.conf" ''
    <?xml version="1.0" encoding="UTF-8"?>
    <busconfig>
      <type>system</type>
      <auth>EXTERNAL</auth>
      <listen>unix:path=/run/dbus/system_bus_socket</listen>

      <policy context="default">
        <allow user="*"/>
        <deny own="*"/>
        <deny send_type="method_call"/>
        <allow send_type="signal"/>
        <allow send_requested_reply="true" send_type="method_return"/>
        <allow send_requested_reply="true" send_type="error"/>
        <allow receive_type="method_call"/>
        <allow receive_type="method_return"/>
        <allow receive_type="error"/>
        <allow receive_type="signal"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Introspectable"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Properties"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Containers1"/>
        <deny send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus" send_member="UpdateActivationEnvironment"/>
        <deny send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Debug.Stats"/>
        <deny send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.systemd1.Activator"/>
      </policy>

      <policy user="root">
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.systemd1.Activator"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Monitoring"/>
        <allow send_destination="org.freedesktop.DBus" send_interface="org.freedesktop.DBus.Debug.Stats"/>
      </policy>
    </busconfig>
  '';

  dbusSessionConf = pkgs.writeText "dbus-session.conf" ''
    <?xml version="1.0" encoding="UTF-8"?>
    <busconfig>
      <type>session</type>
      <keep_umask/>
      <listen>unix:path=${user.user.xdgRuntimeDir}/bus</listen>
      <auth>EXTERNAL</auth>
      <standard_session_servicedirs/>
      <policy context="default">
        <allow send_destination="*" eavesdrop="true"/>
        <allow eavesdrop="true"/>
        <allow own="*"/>
      </policy>

      <limit name="max_incoming_bytes">1000000000</limit>
      <limit name="max_incoming_unix_fds">250000000</limit>
      <limit name="max_outgoing_bytes">1000000000</limit>
      <limit name="max_outgoing_unix_fds">250000000</limit>
      <limit name="max_message_size">1000000000</limit>
      <limit name="service_start_timeout">120000</limit>
      <limit name="auth_timeout">240000</limit>
      <limit name="pending_fd_timeout">150000</limit>
      <limit name="max_completed_connections">100000</limit>
      <limit name="max_incomplete_connections">10000</limit>
      <limit name="max_connections_per_user">100000</limit>
      <limit name="max_pending_service_starts">10000</limit>
      <limit name="max_names_per_connection">50000</limit>
      <limit name="max_match_rules_per_connection">50000</limit>
      <limit name="max_replies_per_connection">50000</limit>
    </busconfig>
  '';

  init = s6oneshot.build {
    name = "${name}-init";
    upScript = ''
      set -eu
      chmod 1777 /tmp
      mkdir -p /run/dbus
      if [ ! -s /etc/machine-id ]; then
        ${pkgs.dbus}/bin/dbus-uuidgen --ensure=/etc/machine-id
      fi
    '';
  };

  systemService = s6service.build {
    inherit name;
    runScript = ''
      set -eu
      rm -f /run/dbus/system_bus_socket
      exec ${pkgs.dbus}/bin/dbus-daemon --nofork --nopidfile --config-file="${dbusSystemConf}"
    '';
    dependencies = [ init.name ];
  };

  sessionService = s6service.build {
    name = sessionName;
    runScript = ''
      set -eu
      rm -f "${user.user.xdgRuntimeDir}/bus"
      exec s6-setuidgid ${user.user.name} ${pkgs.dbus}/bin/dbus-daemon --nofork --nopidfile --config-file="${dbusSessionConf}"
    '';
    dependencies = [
      init.name
      user.init.name
      proxy.service.name
      timezone.service.name
    ];
  };

  dbusRoot = pkgs.runCommand "dbus-root" { } ''
    mkdir -p $out/var/lib/dbus
    mkdir -p $out/etc
    touch $out/etc/machine-id
    ln -s /etc/machine-id $out/var/lib/dbus/machine-id
  '';
in
{
  container = {
    root = {
      paths = [
        pkgs.dbus
        init
        systemService
        sessionService
        dbusRoot
      ];
    };
  };
  service = {
    inherit name;
  };
  sessionService = {
    name = sessionName;
  };
}
