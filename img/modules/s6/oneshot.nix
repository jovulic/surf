# documentation: https://skarnet.org/software/s6-rc/s6-rc-compile.html
{ pkgs, lib, ... }:
{
  build =
    {
      name,
      type ? "oneshot",
      upScript,
      downScript ? null,
      dependencies ? [ ],
    }:
    let
      upScriptFile = pkgs.writeScript "${name}-up-script" ''
        #!${pkgs.bash}/bin/bash
        ${upScript}
      '';
      upFile = pkgs.writeText "${name}-up" ''
        #!${pkgs.execline}/bin/execlineb -P
        pipeline -w { awk "{ print \"[${name}] \" \$0; fflush() }" }
        fdmove -c 2 1
        /command/s6-envdir /run/s6/container_environment
        ${upScriptFile}
      '';

      downScriptFile =
        if downScript != null then
          pkgs.writeScript "${name}-down-script" ''
            #!${pkgs.bash}/bin/bash
            ${downScript}
          ''
        else
          null;
      downFile =
        if downScriptFile != null then
          pkgs.writeText "${name}-down" ''
            #!${pkgs.execline}/bin/execlineb -P
            pipeline -w { awk "{ print \"[${name}] \" \$0; fflush() }" }
            fdmove -c 2 1
            /command/s6-envdir /run/s6/container_environment
            ${downScriptFile}
          ''
        else
          null;
    in
    pkgs.runCommand name { } ''
      mkdir -p $out/etc/s6-overlay/s6-rc.d/user/contents.d
      mkdir -p $out/etc/s6-overlay/s6-rc.d/${name}/dependencies.d

      # User bundle.
      touch $out/etc/s6-overlay/s6-rc.d/user/contents.d/${name}

      # Type.
      echo -n "${type}" > $out/etc/s6-overlay/s6-rc.d/${name}/type

      # Up.
      cp ${upFile} $out/etc/s6-overlay/s6-rc.d/${name}/up
      chmod +x $out/etc/s6-overlay/s6-rc.d/${name}/up

      # Down.
      ${lib.optionalString (downFile != null) ''
        cp ${downFile} $out/etc/s6-overlay/s6-rc.d/${name}/down
        chmod +x $out/etc/s6-overlay/s6-rc.d/${name}/down
      ''}

      # Dependencies.
      ${lib.concatMapStrings (dep: ''
        touch $out/etc/s6-overlay/s6-rc.d/${name}/dependencies.d/${dep}
      '') dependencies}
    '';
}
