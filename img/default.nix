{
  pkgs,
  lib,
  version,
  commitHashShort,
  pxy,
  browser ? "chromium",
  browserPkg ? null,
  ...
}:
let
  validBrowsers = [
    "chrome"
    "chromium"
  ];
  # Enforce strict validation of the browser name.
  validationCheck =
    if !lib.elem browser validBrowsers then
      throw "Unrecognized browser '${browser}'. Must be one of: ${lib.concatStringsSep ", " validBrowsers}"
    else
      null;
  # Resolve the package with strict explicit mapping.
  resolvedBrowserPkg = builtins.seq validationCheck (
    if browserPkg != null then
      browserPkg
    else if browser == "chrome" || browser == "chromium" then
      pkgs.ungoogled-chromium
    else
      throw "Unrecognized browser mapping"
  );

  modules = pkgs.callPackage ./modules {
    inherit
      pxy
      browser
      ;
    browserPkg = resolvedBrowserPkg;
  };

  # A small derivation to ensure /tmp exists with correct permissions.
  tmpDir = pkgs.runCommand "tmp-dir" { } ''
    mkdir -p $out/tmp
    chmod 1777 $out/tmp
  '';

  mergeContainerPaths = mods: lib.concatLists (lib.map (mod: mod.container.root.paths) mods);
  mergeContainerEnv =
    mods: lib.foldl' lib.mergeAttrs { } (lib.map (mod: mod.container.env or { }) mods);
in
pkgs.dockerTools.streamLayeredImage {
  name = "surf";
  tag = "${version}-${commitHashShort}-${browser}";

  contents = [
    pkgs.dockerTools.caCertificates
    pkgs.gst_all_1.gstreamer
    pkgs.gst_all_1.gst-plugins-base
    pkgs.gst_all_1.gst-plugins-good
    pkgs.gst_all_1.gst-plugins-bad
    pkgs.gst_all_1.gst-plugins-ugly
    pkgs.gst_all_1.gst-libav
    tmpDir
  ]
  ++ mergeContainerPaths modules.enabledModules;

  config = {
    Labels = {
      "org.opencontainers.image.source" = "https://github.com/jovulic/surf";
      "org.opencontainers.image.description" = "A containerized browser.";
    };
    ExposedPorts = {
      "8080/tcp" = { };
      "9222/tcp" = { };
    };
    Volumes = {
      "/tmp" = { };
      "/run" = { };
    };
    Healthcheck = {
      Test = [
        "CMD-SHELL"
        "curl -f http://localhost:8080/health || exit 1"
      ];
      Interval = 10 * 1000 * 1000 * 1000; # 10s
      Timeout = 5 * 1000 * 1000 * 1000; # 5s
      Retries = 3;
      StartPeriod = 30 * 1000 * 1000 * 1000; # 30s
    };
    Env = [
      "PATH=${modules.s6.container.config.path}:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
      "TZ=Etc/UTC"
      "GST_PLUGIN_SYSTEM_PATH_1_0=/lib/gstreamer-1.0"
    ]
    ++ lib.mapAttrsToList (k: v: "${k}=${v}") (mergeContainerEnv modules.enabledModules);
    Entrypoint = [ "/init" ];
  };
}
