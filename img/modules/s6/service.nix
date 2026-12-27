# documentation: https://skarnet.org/software/s6-rc/s6-rc-compile.html
{ pkgs, lib, ... }:
{
  build =
    {
      name,
      type ? "longrun",
      runScript,
      finishScript ? ''
        if test "$1" -eq 256 ; then
          err=$((128 + $2))
        else
          err="$1"
        fi
        echo "$err" > /run/s6-linux-init-container-results/exitcode
      '',
      dependencies ? [ ],
    }:
    let
      runScriptFile = pkgs.writeScript "${name}-run-script" ''
        #!${pkgs.bash}/bin/bash
        ${runScript}
      '';
      runFile = pkgs.writeText "${name}-run" ''
        #!${pkgs.execline}/bin/execlineb -P
        pipeline -w { awk "{ print \"[${name}] \" \$0; fflush() }" }
        fdmove -c 2 1
        /command/s6-envdir /run/s6/container_environment
        ${runScriptFile}
      '';
      finishFile =
        if finishScript != null then
          pkgs.writeText "${name}-finish" ''
            #!${pkgs.bash}/bin/bash
            ${finishScript}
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

      # Run.
      cp ${runFile} $out/etc/s6-overlay/s6-rc.d/${name}/run
      chmod +x $out/etc/s6-overlay/s6-rc.d/${name}/run

      # Finish.
      ${lib.optionalString (finishFile != null) ''
        cp ${finishFile} $out/etc/s6-overlay/s6-rc.d/${name}/finish
        chmod +x $out/etc/s6-overlay/s6-rc.d/${name}/finish
      ''}

      # Dependencies.
      ${lib.concatMapStrings (dep: ''
        touch $out/etc/s6-overlay/s6-rc.d/${name}/dependencies.d/${dep}
      '') dependencies}
    '';
}
