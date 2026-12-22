# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

{
  description = "lootarr media automation server: release binaries and a NixOS service";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-25.05";

  outputs = { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;
      version = "0.17.0";
      base = "https://github.com/jrand0m/lootarr/releases/download/v${version}";
      # release archives and their SHA256SUMS entries (just release pins updates both)
      archives = {
        x86_64-linux = {
          url = "${base}/lootarr-linux-amd64.tar.gz";
          sha256 = "a49dca9f5c9ce113feaff9f79181aecc7502b74d4a3552ab7b13cb8c3548af56";
        };
        aarch64-linux = {
          url = "${base}/lootarr-linux-arm64.tar.gz";
          sha256 = "73003387a2fbdee5dc7b1c0951bc65fa980f6cc5b6a8bdc0208a77fa3da9ebc7";
        };
        x86_64-darwin = {
          url = "${base}/lootarr-darwin-amd64.tar.gz";
          sha256 = "533a4658b2dc2737ba871bb31fcc1f45a4b007fdb148362772554ef3cb4c8c9e";
        };
        aarch64-darwin = {
          url = "${base}/lootarr-darwin-arm64.tar.gz";
          sha256 = "c514fec2ce55ea699b6957b22a3eecfae544c62bf00b31fa488ed48b52d22e16";
        };
      };
      systems = builtins.attrNames archives;
      linuxSystems = lib.filter (lib.hasSuffix "-linux") systems;
      forSystems = sys: f: lib.genAttrs sys (system: f nixpkgs.legacyPackages.${system});

      # the static release binary, unchanged
      mkLootarr = pkgs:
        pkgs.stdenvNoCC.mkDerivation {
          pname = "lootarr";
          inherit version;
          src = pkgs.fetchurl archives.${pkgs.stdenv.hostPlatform.system};
          sourceRoot = ".";
          dontConfigure = true;
          dontBuild = true;
          dontStrip = true;
          installPhase = ''
            runHook preInstall
            install -Dm0755 lootarr-*/lootarr $out/bin/lootarr
            install -Dm0644 lootarr-*/LICENSE $out/share/licenses/lootarr/LICENSE
            runHook postInstall
          '';
          doInstallCheck = true;
          installCheckPhase = "$out/bin/lootarr version";
          meta = {
            description = "Media automation server in one static binary";
            homepage = "https://github.com/jrand0m/lootarr";
            license = {
              spdxId = "PolyForm-Strict-1.0.0";
              fullName = "PolyForm Strict License 1.0.0";
              url = "https://polyformproject.org/licenses/strict/1.0.0/";
            };
            sourceProvenance = [ lib.sourceTypes.binaryNativeCode ];
            platforms = systems;
            mainProgram = "lootarr";
          };
        };

      # a minimal system using the module, for the checks
      exampleSystem = system:
        lib.nixosSystem {
          inherit system;
          modules = [
            self.nixosModules.default
            {
              boot.isContainer = true;
              system.stateVersion = "25.05";
              services.lootarr = {
                enable = true;
                openFirewall = true;
                mediaPaths = [ "/srv/media" ];
              };
            }
          ];
        };
    in
    {
      packages = forSystems systems (pkgs: rec {
        lootarr = mkLootarr pkgs;
        default = lootarr;
      });

      overlays.default = final: _prev: { lootarr = mkLootarr final; };

      nixosModules.lootarr = import ./module.nix self;
      nixosModules.default = self.nixosModules.lootarr;

      checks = forSystems linuxSystems (pkgs:
        let
          sys = exampleSystem pkgs.stdenv.hostPlatform.system;
          etc = sys.config.environment.etc."lootarr/lootarr.yml".source;
        in
        {
          package = self.packages.${pkgs.stdenv.hostPlatform.system}.lootarr;
          unit = sys.config.systemd.units."lootarr.service".unit;
          # the generated lootarr.yml passes lootarr's own validation
          config = pkgs.runCommand "lootarr-config-check" { } ''
            ${lib.getExe self.packages.${pkgs.stdenv.hostPlatform.system}.lootarr} config validate --configFile=${etc}
            touch $out
          '';
        });
    };
}
