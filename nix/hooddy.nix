{ self }:
{
  lib,
  config,
  pkgs,
  ...
}:
let
  cfg = config.services.bpr;
  addr = "127.0.0.1:${toString cfg.port}";
  gateway = self.packages.${pkgs.stdenv.hostPlatform.system}.bpr-gateway;
in
{
  options.services.bpr = {
    enable = lib.mkEnableOption "public synthetic BPR MCP probe";
    enableYolo = lib.mkEnableOption "all native Beeper MCP tools with independent full-access OAuth approval";
    enableRead = lib.mkEnableOption "separate OAuth access to one Beeper test chat";
    useCliToken = lib.mkEnableOption "use of the local Beeper CLI server token, including read/write tokens";
    domain = lib.mkOption { type = lib.types.strMatching "[a-zA-Z0-9][a-zA-Z0-9.-]*[.][a-zA-Z]+"; };
    port = lib.mkOption {
      type = lib.types.ints.between 1024 65535;
      default = 3003;
    };
  };
  config = lib.mkIf cfg.enable {
    hooddy.services.bpr = {
      unit = ''
        [Unit]
        Description=BPR MCP gateway

        [Service]
        ExecStart=${gateway}/bin/bpr-gateway --port ${toString cfg.port} --issuer https://${cfg.domain}${lib.optionalString cfg.enableYolo " --yolo"}${lib.optionalString cfg.enableRead " --read"}${
          lib.optionalString (cfg.enableRead && cfg.useCliToken) " --use-cli-token"
        }
        UMask=0077
        Restart=on-failure
        RestartSec=3
        Environment=GOMEMLIMIT=64MiB
        MemoryMax=128M
        NoNewPrivileges=true

        [Install]
        WantedBy=default.target
      '';
      healthCheck = {
        url = "http://${addr}/healthz";
        timeoutSeconds = 30;
      };
    };
    hooddy.sites.bpr.config = ''
      ${cfg.domain} {
        @bpr path /mcp /oauth/mcp /authorize /confirm /token /register /read/* /yolo/* /.well-known/oauth-*
        handle @bpr {
          reverse_proxy ${addr} {
            header_up Host {upstream_hostport}
            header_down Cache-Control "no-store"
          }
        }
        handle {
          respond 404
        }
      }
    '';
  };
}
