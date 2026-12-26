# NOTE: We go the environment variable route as alternatives, such as changing
# route table rules, requires capabilities and host access which would make the
# container image less portable.
{
  pkgs,
  s6oneshot,
  ...
}:
let
  name = "proxy";

  init = s6oneshot.build {
    name = "${name}-init";
    upScript = ''
      set -eu
      if [ -z "''${PROXY_URL:-}" ]; then
        echo "No PROXY_URL provided, skipping proxy environment configuration."
        exit 0
      fi

      echo "Configuring container-wide proxy environment variables..."

      # Write environment variables atomically into s6-overlay's environment directory.
      for var in HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy; do
        tmp=$(mktemp /run/.proxy.XXXXXX)
        printf '%s' "$PROXY_URL" > "$tmp"
        mv "$tmp" "/run/s6/container_environment/$var"
      done

      echo "Proxy environment configuration complete."
    '';
  };
in
{
  container = {
    root = {
      paths = [
        pkgs.coreutils
        init
      ];
    };
  };
  service = {
    name = init.name;
  };
}
