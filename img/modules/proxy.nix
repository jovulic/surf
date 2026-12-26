# NOTE: We go the environment variable route as alternatives, such as changing
# route table rules, requires capabilities and host access which would make the
# container image less portable.
{
  s6oneshot,
  ...
}:
let
  name = "proxy";

  init = s6oneshot.build {
    name = "${name}-init";
    upScript = ''
      if [ -z "''${PROXY_URL:-}" ]; then
        echo "No PROXY_URL provided, skipping proxy environment configuration."
        exit 0
      fi

      echo "Configuring container-wide proxy environment variables..."

      # Write environment variables to S6-Overlay's environment directory. This
      # ensures all subsequent S6 longruns automatically inherit these proxy
      # settings.
      # We set lowercase for older command-line utilities and upper case for
      # modern applications.
      echo -n "$PROXY_URL" > /run/s6/container_environment/HTTP_PROXY
      echo -n "$PROXY_URL" > /run/s6/container_environment/HTTPS_PROXY
      echo -n "$PROXY_URL" > /run/s6/container_environment/ALL_PROXY
      echo -n "$PROXY_URL" > /run/s6/container_environment/http_proxy
      echo -n "$PROXY_URL" > /run/s6/container_environment/https_proxy
      echo -n "$PROXY_URL" > /run/s6/container_environment/all_proxy

      echo "Proxy environment configuration complete."
    '';
  };
in
{
  container = {
    root = {
      paths = [
        init
      ];
      exec = "";
    };
  };
}
