{
  description = "ap515-webui — custom WebUI for the Aruba AP515 (Instant) access point";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = {
    self,
    nixpkgs,
  }: let
    systems = [
      "x86_64-linux"
      "aarch64-linux"
      "x86_64-darwin"
      "aarch64-darwin"
    ];
    forEachSystem = nixpkgs.lib.genAttrs systems;
  in {
    packages = forEachSystem (
      system: let
        pkgs = nixpkgs.legacyPackages.${system};
      in {
        ap515-webui = pkgs.callPackage ./pkgs/ap515-webui.nix {};
        default = self.packages.${system}.ap515-webui;
      }
    );

    apps = forEachSystem (system: {
      default = {
        type = "app";
        program = "${self.packages.${system}.default}/bin/ap515-webui";
      };
    });

    devShells = forEachSystem (
      system: let
        pkgs = nixpkgs.legacyPackages.${system};
      in {
        default = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.just
            pkgs.alejandra
            pkgs.nodejs
          ];
          shellHook = ''
            echo "ap515-webui devShell (go $(go version), just, node)"
          '';
        };
      }
    );

    # Wrapper instead of bare alejandra: `nix fmt` may invoke the
    # formatter without file arguments (stdin filter mode), which
    # alejandra 6 rejects on EOF. Default to this repo's .nix files.
    formatter = forEachSystem (
      system: let
        pkgs = nixpkgs.legacyPackages.${system};
      in
        pkgs.writeShellApplication {
          name = "format-nix";
          runtimeInputs = [pkgs.alejandra];
          text = ''
            if (( $# > 0 )); then
              exec alejandra "$@"
            fi
            exec alejandra flake.nix pkgs/ap515-webui.nix
          '';
        }
    );

    checks = forEachSystem (system: {
      package = self.packages.${system}.default;
    });
  };
}
