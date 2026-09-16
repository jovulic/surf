{ pkgs, ... }:
{
  chrome = pkgs.callPackage ./chrome { };
}
