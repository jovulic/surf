{ pkgs, ... }:
let
  fontRoot = pkgs.runCommand "font-root" { } ''
    # Setup font configuration.
    mkdir -p $out/etc/fonts 
    ln -sf "${pkgs.fontconfig.out}/etc/fonts/fonts.conf" $out/etc/fonts/fonts.conf
    ln -sf "${pkgs.fontconfig.out}/etc/fonts/conf.d" $out/etc/fonts/conf.d

    # Setup DejaVu fonts.
    mkdir -p $out/usr/share/fonts
    ln -snf "${pkgs.dejavu_fonts.out}/share/fonts/"* $out/usr/share/fonts/
    ln -snf "${pkgs.noto-fonts.out}/share/fonts/"* $out/usr/share/fonts/
    ln -snf "${pkgs.noto-fonts-color-emoji.out}/share/fonts/"* $out/usr/share/fonts/
    ln -snf "${pkgs.liberation_ttf.out}/share/fonts/"* $out/usr/share/fonts/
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
      exec = ''
        echo "Updating font cache..."
        fc-cache -frsv
      '';
    };
  };
}
