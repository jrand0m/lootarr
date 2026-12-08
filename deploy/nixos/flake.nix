# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

{
  description = "lootarr media automation server: release binaries and a NixOS service";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-25.05";

  outputs = { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;
      version = "0.7.0";
      base = "https://github.com/jrand0m/lootarr/releases/download/v${version}";
      # release archives and their SHA256SUMS entries (just release pins updates both)
      archives = {
        x86_64-linux = {
          url = "${base}/lootarr-linux-amd64.tar.gz";
          sha256 = "ebcf430eb3b212989195afe7bd45e99a734c50779e15736c5f46b37fdf398b20";
        };
        aarch64-linux = {
          url = "${base}/lootarr-linux-arm64.tar.gz";
          sha256 = "718d10078aaa00e26790a62fce7b622844c81cee56cb2c25695eff83279d1258";
        };
        x86_64-darwin = {
          url = "${base}/lootarr-darwin-amd64.tar.gz";
          sha256 = "040ee3ee2a5dcf583f758cb769f1caf6f0d783d87666ad4b9b3e1889b8a84fc0";
        };
        aarch64-darwin = {
          url = "${base}/lootarr-darwin-arm64.tar.gz";
          sha256 = "db451ad7e3e9dfab34ee03942bca219f1d11d1ff74bf0ed13fada420957b0020";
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
            license = lib.licenses.agpl3Plus;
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
