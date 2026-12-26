{
  pkgs,
  s6oneshot,
  ...
}:
let
  root = "root";
  username = "surf";
  uid = "1001";
  gid = "1001";
  homeDir = "/home/${username}";
  xdgDir = "/run/user/${username}";

  etcPasswdContent = ''
    ${root}:x:0:0:${root}:/${root}:/bin/nologin
    ${username}:x:${uid}:${gid}:${username}:${homeDir}:/bin/sh
  '';
  etcGroupContent = ''
    ${root}:x:0:
    ${username}:x:${gid}:
  '';
  etcShadowContent = ''
    ${root}:*:19700:0:99999:7:::
    ${username}:*:19700:0:99999:7:::
  '';

  userEtc = pkgs.runCommand "user-etc" { } ''
    mkdir -p $out/etc

    echo "${etcPasswdContent}" > $out/etc/passwd
    chmod 0644 $out/etc/passwd

    echo "${etcGroupContent}" > $out/etc/group
    chmod 0644 $out/etc/group

    echo "${etcShadowContent}" > $out/etc/shadow
    chmod 0600 $out/etc/shadow

    mkdir -p $out/root
    mkdir -p $out${homeDir}
  '';

  init = s6oneshot.build {
    name = "user-init";
    upScript = ''
      set -eu
      ensure_dir() {
        local dir="$1"
        mkdir -p "$dir"
        if [ "$(stat -c '%u:%g' "$dir")" != "${uid}:${gid}" ]; then
          chown ${uid}:${gid} "$dir"
        fi
      }

      ensure_dir "${homeDir}"
      ensure_dir "${homeDir}/.config"
      ensure_dir "${homeDir}/.config/surf"
      ensure_dir "${homeDir}/.config/surf/profiles"
      ensure_dir "${xdgDir}"
      chmod 700 "${xdgDir}"

      if [ -n "''${SURF_PROFILES_DIR:-}" ]; then
        case "$SURF_PROFILES_DIR" in
          /*) ensure_dir "$SURF_PROFILES_DIR" ;;
        esac
      fi
    '';
  };
in
{
  container = {
    root = {
      paths = [
        pkgs.shadow
        pkgs.coreutils
        userEtc
        init
      ];
    };
  };
  init = {
    name = init.name;
  };
  user = {
    name = username;
    uid = uid;
    gid = gid;
    home = homeDir;
    xdgRuntimeDir = xdgDir;
    env = {
      HOME = homeDir;
    };
  };
}
