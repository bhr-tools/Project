{
  description = "Project — deadlines, the next steps of each project, and what to do today";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
    kit = {
      url = "github:bhr-tools/kit";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs = { self, nixpkgs, flake-utils, kit }:
    let
      systemOutputs = flake-utils.lib.eachSystem [ "x86_64-linux" "aarch64-linux" ] (system:
        let pkgs = import nixpkgs { inherit system; };
        in {
          packages = rec {
            project = pkgs.buildGoModule {
              pname = "project";
              version = "0.3.0";
              src = ./.;
              subPackages = [ "cmd/server" ];
              vendorHash = null; # vendor/ is committed (the kit is private)
              postInstall = ''mv "$out/bin/server" "$out/bin/project"'';
              meta = {
                description = "Project — deadlines, the next steps of each project, and what to do today";
                homepage = "https://github.com/bhr-tools/Project";
                mainProgram = "project";
              };
            };
            default = project;
          };
          devShells.default = pkgs.mkShell { buildInputs = with pkgs; [ go gopls sqlite ]; };
        });

      # Multi-instance NixOS module, shared by the apps (kit/nix/app-module.nix).
      nixosModule = kit.lib.mkAppModule {
        name = "project";
        title = "Project";
        package = pkgs: self.packages.${pkgs.stdenv.hostPlatform.system}.default;
        # The former module's data directory: the database is taken over
        # (and kept as project.db.v1-backup) on the first start.
        dataDir = name: "/var/lib/project-${name}";
        extraOptions = { lib, ... }: {
          timeZone = lib.mkOption {
            type = lib.types.str;
            default = "Europe/Paris";
            description = "Time zone that decides what 'today' is.";
          };
        };
        extraServiceConfig = inst: { Environment = [ "TZ=${inst.timeZone}" ]; };
      };
    in
    systemOutputs // {
      nixosModules.default = nixosModule;
      nixosModules.project = nixosModule;
    };
}
