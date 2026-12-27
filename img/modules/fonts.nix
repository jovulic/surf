{ pkgs, ... }:
let
  fontPackages = [
    {
      name = "dejavu";
      pkg = pkgs.dejavu_fonts;
    }
    {
      name = "noto";
      pkg = pkgs.noto-fonts;
    }
    {
      name = "noto-emoji";
      pkg = pkgs.noto-fonts-color-emoji;
    }
    {
      name = "liberation";
      pkg = pkgs.liberation_ttf;
    }
  ];

  fontDirs = map (f: f.pkg) fontPackages;

  fontsConf = pkgs.makeFontsConf {
    fontDirectories = fontDirs;
  };

  fontRoot = pkgs.runCommand "font-root" { } ''
    mkdir -p $out/etc/fonts $out/usr/share/fonts $out/var/cache/fontconfig
    ln -sf "${fontsConf}" $out/etc/fonts/fonts.conf
    ln -sf "${pkgs.fontconfig.out}/etc/fonts/conf.d" $out/etc/fonts/conf.d

    ${pkgs.lib.concatMapStrings (f: ''
      ln -s "${f.pkg}/share/fonts" "$out/usr/share/fonts/${f.name}"
    '') fontPackages}

    cat > fonts-build.conf <<EOF
    <?xml version="1.0"?>
    <!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
    <fontconfig>
      <cachedir>$out/var/cache/fontconfig</cachedir>
      ${pkgs.lib.concatMapStrings (f: "<dir>${f.pkg}</dir>\n") fontPackages}
    </fontconfig>
    EOF

    FONTCONFIG_FILE="$PWD/fonts-build.conf" ${pkgs.fontconfig.bin}/bin/fc-cache -frv
    ls "$out/var/cache/fontconfig"/*.cache-* >/dev/null
  '';
in
{
  container = {
    root = {
      paths = [
        pkgs.fontconfig
        pkgs.dejavu_fonts
        pkgs.noto-fonts
        pkgs.noto-fonts-color-emoji
        pkgs.liberation_ttf
        fontRoot
      ];
    };
  };
}
