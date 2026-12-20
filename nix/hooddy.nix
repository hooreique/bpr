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
    enable = lib.mkEnableOption "BPR MCP gateway";
    enableYolo = lib.mkEnableOption "all native Beeper MCP tools with independent full-access OAuth approval";
    domain = lib.mkOption { type = lib.types.strMatching "[a-zA-Z0-9][a-zA-Z0-9.-]*[.][a-zA-Z]+"; };
    port = lib.mkOption {
      type = lib.types.ints.between 1024 65535;
      default = 3003;
    };
  };
  config = lib.mkIf (cfg.enable && cfg.enableYolo) {
    hooddy.services.bpr = {
      unit = ''
        [Unit]
        Description=BPR MCP gateway

        [Service]
        ExecStart=${gateway}/bin/bpr-gateway --port ${toString cfg.port} --issuer https://${cfg.domain} --yolo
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
        @bpr path /yolo/* /.well-known/oauth-authorization-server/yolo /.well-known/oauth-protected-resource/yolo/mcp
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
