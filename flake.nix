{
  description = "Prebuilt Beeper CLI and headless Beeper Server for Linux";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { nixpkgs, ... }: {
    packages = nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" ] (system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
        arch = if system == "x86_64-linux" then "x64" else "arm64";

        mkBinary = { pname, version, url, hash, binary, path, buildInputs ? [ ], wrapperArgs ? [ ] }:
          pkgs.stdenvNoCC.mkDerivation {
            inherit pname version buildInputs;
            src = pkgs.fetchurl { inherit url hash; };
            sourceRoot = ".";
            nativeBuildInputs = [ pkgs.autoPatchelfHook ]
              ++ pkgs.lib.optional (wrapperArgs != [ ]) pkgs.makeWrapper;
            # Preserve the runtime and application data embedded in the executable.
            dontStrip = true;
            installPhase = ''
              install -Dm755 ${path} "$out/bin/${binary}"
            '';
            postFixup = pkgs.lib.optionalString (wrapperArgs != [ ]) ''
              wrapProgram "$out/bin/${binary}" ${pkgs.lib.escapeShellArgs wrapperArgs}
            '';
            meta.mainProgram = binary;
          };

        cli = mkBinary rec {
          pname = "beeper-cli";
          version = "0.6.6";
          url = "https://github.com/beeper/cli/releases/download/v${version}/beeper-cli-${version}-linux-${arch}.tar.gz";
          hash = {
            x64 = "sha256-INFiBwj+io2kUsN/PMalJ0x5ATinjnxO50rUGlnZyf8=";
            arm64 = "sha256-YVkp2/71Y9AR4omASOE2Qcmz9ifmLbH1TnHUUY8omoI=";
          }.${arch};
          binary = "beeper";
          path = "bin/beeper";
          wrapperArgs = [ "--set-default" "BEEPER_SERVER_BIN" (pkgs.lib.getExe server) ];
        };

        server = mkBinary rec {
          pname = "beeper-server";
          version = "4.3.446";
          url = "https://beeper-desktop.download.beeper.com/builds/beeper-server-${version}-linux-${arch}.tar.gz";
          hash = {
            x64 = "sha512-caFE3WlK40mWzJtKMn9kZSjJ6YuhPd5XG2BKg6B/1yROQId03O5/jaAkcyze2v5Qjce937m8rHixEYSYllwjcA==";
            arm64 = "sha512-sQg0Re/IoA+rmC9kdfdRZuDVH2B8BN0/9KuAIr2Cxc7nD01WwzpBLKwTFhVG6+E/l/DsTmhilLcAPm9oTAooKg==";
          }.${arch};
          binary = "beeper-server";
          path = "beeper-server-${version}-linux-${arch}/beeper-server";
          buildInputs = [ pkgs.stdenv.cc.cc.lib ];
        };
      in {
        default = cli;
        beeper-cli = cli;
        beeper-server = server;
      });
  };
}
