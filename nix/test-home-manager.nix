# Run from the repository root with nix eval --impure --expr 'import ./nix/test-home-manager.nix {}'
{
  bpr ? builtins.getFlake (toString ../.),
  hm ? builtins.getFlake "github:nix-community/home-manager/a1645f40777620c4bd2b6d854b290c2fc354a266",
  system ? builtins.currentSystem,
  nixpkgs ? hm.inputs.nixpkgs,
}:
let
  pkgs = nixpkgs.legacyPackages.${system};
  packages = bpr.packages.${system};
  evaluate =
    module: settings:
    (hm.lib.homeManagerConfiguration {
      inherit pkgs;
      modules = [
        module
        {
          home = {
            username = "test";
            homeDirectory = "/home/test";
            stateVersion = "25.05";
          };
          services.beeper = settings;
        }
      ];
    }).config;
  disabled = evaluate bpr.homeManagerModules.default { };
  enabled = evaluate bpr.homeManagerModules.default { enable = true; };
  custom = evaluate bpr.homeManagerModules.beeper {
    enable = true;
    profile = "work";
    port = 24444;
    dataDir = "/home/test/Beeper 100% $work";
    package = pkgs.hello;
    cliPackage = pkgs.hello;
  };
  unit = enabled.systemd.user.services.beeper-profile-server;
  work = custom.systemd.user.services.beeper-profile-work;
in
assert !(disabled.systemd.user.services ? beeper-profile-server);
assert !(builtins.elem packages.beeper-cli disabled.home.packages);
assert builtins.elem packages.beeper-cli enabled.home.packages;
assert pkgs.lib.getExe packages.beeper-cli == "${packages.beeper-cli}/bin/beeper-cli";
assert unit.Install.WantedBy == [ "default.target" ];
assert
  unit.Service.ExecStart == [
    ''${packages.beeper-server}/bin/beeper-server --host=127.0.0.1 --port=23374 "--data-dir=/home/test/.beeper/profiles/server/server"''
  ];
assert builtins.elem pkgs.hello custom.home.packages;
assert
  work.Service.ExecStart == [
    ''${pkgs.hello}/bin/hello --host=127.0.0.1 --port=24444 "--data-dir=/home/test/Beeper 100%% $$work"''
  ];
assert work.Service.Environment == [ ''"BEEPER_SERVER_DATA_DIR=/home/test/Beeper 100%% $work"'' ];
enabled.home.activationPackage.drvPath
