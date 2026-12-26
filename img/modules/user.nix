{ pkgs, ... }:
let
  root = "root";
  username = "nomad";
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
in
{
  container = {
    root = {
      paths = [
        pkgs.shadow
        userEtc
      ];
      exec = ''
        chown -R ${username}:${username} ${homeDir}
      '';
    };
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
