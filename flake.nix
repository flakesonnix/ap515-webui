{
  description = "ap515-webui — custom WebUI for the Aruba AP515 (Instant) access point";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forEachSystem = nixpkgs.lib.genAttrs systems;
    in
    {
      packages = forEachSystem (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          ap515-webui = pkgs.callPackage ./pkgs/ap515-webui.nix { };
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
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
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

      formatter = forEachSystem (system: nixpkgs.legacyPackages.${system}.alejandra);

      checks = forEachSystem (system: {
        package = self.packages.${system}.default;
      });
    };
}
