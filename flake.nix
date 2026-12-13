{
  description = "A small Go utility for checking Nix Darwin packages for updates";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    utils.url = "github:numtide/flake-utils";
  };
  outputs =
    {
      nixpkgs,
      utils,
      ...
    }:
    utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in
      {
        devShells.default = pkgs.mkShell {
          nativeBuildInputs = with pkgs; [
            delve
            go
            golangci-lint
            gopls
            gotest
            go-tools
            govulncheck
          ];
        };
        formatter = pkgs.nixfmt;
      }
    );
}
