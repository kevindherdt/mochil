{
  description = "A fast, filesystem-first OPDS 1.2 server";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      # Each output is built per system, so `apps` can look up its own package without assuming
      # the evaluating system is the one being built for.
      eachSystem = f: nixpkgs.lib.genAttrs systems (system: f (import nixpkgs { inherit system; }));
    in
    {
      packages = eachSystem (pkgs: {
        default = pkgs.buildGoModule {
          pname = "mochil";
          # Mirrors VERSION. A `nix profile install` shows this string, so it must not drift.
          version = "0.2.11";
          src = self;
          # go.mod carries three golang.org/x dependencies and there is no vendor/ tree, so the
          # old `vendorHash = null` could never build: buildGoModule needs a hash to fetch them.
          # This placeholder is deliberate — `nix build` refuses it and prints the real hash to
          # paste in. Replace it once, and again after any dependency bump.
          vendorHash = pkgs.lib.fakeHash;
          subPackages = [ "cmd/mochil" ];
          ldflags = [ "-s" "-w" ];
          # The suite assumes a writable cache directory and an unprivileged user.
          doCheck = false;
        };
      });

      apps = eachSystem (pkgs: {
        default = {
          type = "app";
          program = "${self.packages.${pkgs.system}.default}/bin/mochil";
        };
      });

      nixosModules.default = import ./nix/module.nix self;
      nixosModules.mochil = self.nixosModules.default;
    };
}
