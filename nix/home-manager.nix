{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.beeper;
  packages = self.packages.${pkgs.stdenv.hostPlatform.system};

  # systemd expands specifiers in both settings, but variables only in Exec*.
  quote = value: lib.replaceStrings [ "%" ] [ "%%" ] (builtins.toJSON value);
  execArg = value: lib.replaceStrings [ "$" ] [ "$$" ] (quote value);
in
{
  options.services.beeper = {
    enable = lib.mkEnableOption "the headless Beeper Server as a systemd user service";

    package = lib.mkOption {
      type = lib.types.package;
      default = packages.beeper-server;
      defaultText = lib.literalExpression "packages.beeper-server";
      description = "Beeper Server package to run.";
    };

    cliPackage = lib.mkOption {
      type = lib.types.package;
      default = packages.beeper-cli;
      defaultText = lib.literalExpression "packages.beeper-cli";
      description = "Beeper CLI package to install in the user profile.";
    };

    profile = lib.mkOption {
      type = lib.types.strMatching "[a-zA-Z0-9_-][a-zA-Z0-9_.-]*";
      default = "server";
      description = "Beeper CLI target name used for the unit and default data directory.";
    };

    port = lib.mkOption {
      type = lib.types.ints.between 1024 65535;
      default = 23374;
      description = "Loopback API port. Match the port assigned to the CLI target.";
    };

    dataDir = lib.mkOption {
      type = lib.types.strMatching "/[^\r\n]+";
      default = "${config.home.homeDirectory}/.beeper/profiles/server/${cfg.profile}";
      defaultText = "~/.beeper/profiles/server/<profile>";
      description = "Absolute path to the persistent profile managed by Beeper.";
    };
  };

  config = lib.mkIf cfg.enable {
    home.packages = [ cfg.cliPackage ];

    # Keep the CLI's profile layout. Only one supervisor should own this unit.
    systemd.user.services."beeper-profile-${cfg.profile}" = {
      Unit.Description = "Beeper Server (${cfg.profile})";
      Service = {
        UMask = "0077";
        ExecStartPre = "${pkgs.coreutils}/bin/mkdir -p -- ${execArg cfg.dataDir}";
        ExecStart = lib.concatStringsSep " " [
          (lib.getExe cfg.package)
          "--host=127.0.0.1"
          "--port=${toString cfg.port}"
          (execArg "--data-dir=${cfg.dataDir}")
        ];
        Environment = [ (quote "BEEPER_SERVER_DATA_DIR=${cfg.dataDir}") ];
        Restart = "always";
        RestartSec = "5s";
      };
      Install.WantedBy = [ "default.target" ];
    };
  };
}
