{
  description = "Beeper CLI, headless server and BPR MCP probe";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  outputs =
    { self, nixpkgs }:
    let
      systems = nixpkgs.lib.genAttrs [
        "x86_64-linux"
        "aarch64-linux"
      ];
    in
    {
      packages = systems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          upstream = import ./nix/beeper.nix { inherit pkgs; };
        in
        upstream
        // {
          default = upstream.beeper-cli;
          bpr-gateway = pkgs.buildGoModule {
            pname = "bpr-gateway";
            version = "0.1.0";
            src = pkgs.lib.fileset.toSource {
              root = ./.;
              fileset = pkgs.lib.fileset.unions [
                ./go.mod
                ./go.sum
                ./cmd
              ];
            };
            vendorHash = "sha256-oYqWsxyYrHrEfGwRWuCo68oFWfwPLdZrBDdazEN00Og=";
            env = {
              CGO_ENABLED = "0";
              GOMEMLIMIT = "400MiB";
            };
            enableParallelBuilding = false;
            meta.mainProgram = "bpr-gateway";
          };
        }
      );
      hooddyModules.default = import ./nix/hooddy.nix { inherit self; };
      homeManagerModules = {
        beeper = import ./nix/home-manager.nix { inherit self; };
        default = self.homeManagerModules.beeper;
      };
    };
}
