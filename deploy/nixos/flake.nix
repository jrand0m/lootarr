# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

{
  description = "lootarr media automation server: release binaries and a NixOS service";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-25.05";

  outputs = { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;
      version = "0.16.1";
      base = "https://github.com/jrand0m/lootarr/releases/download/v${version}";
      # release archives and their SHA256SUMS entries (just release pins updates both)
      archives = {
        x86_64-linux = {
          url = "${base}/lootarr-linux-amd64.tar.gz";
          sha256 = "56e5626640030487c6a70b8a13405d922dd8d5ae6da81fada3be21d42c88647d";
        };
        aarch64-linux = {
          url = "${base}/lootarr-linux-arm64.tar.gz";
          sha256 = "e24e589ebccca147e3d385f705b31b8cffab54b7b20e4bd62959cb0146fe9337";
        };
        x86_64-darwin = {
          url = "${base}/lootarr-darwin-amd64.tar.gz";
          sha256 = "57a37db6722e7e57780715174cea86708815bd775b756fb6821811a3db04b4c9";
        };
        aarch64-darwin = {
          url = "${base}/lootarr-darwin-arm64.tar.gz";
          sha256 = "8cf81cba1af76442608abe418ec5cadc5efe2d6b503d526158630209fe2c3b37";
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
