{
  description = "Flakes for the simcaddie development tools";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = inputs @ { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      with nixpkgs.legacyPackages.${system}; rec {
        packages = rec {
          release-please = buildNpmPackage rec {
            pname = "release-please";
            version = "17.1.2";
            src = fetchFromGitHub {
              owner = "googleapis";
              repo = "release-please";
              rev = "v${version}";
              hash = "sha256-tyxyyiPE9BkZKLDQATZwySM5qFobBPSGsvYs8gZ2K2k=";
            };
            npmDepsHash = "sha256-NULg1LXGML0J6fEI74hyhT53eFBxpjmyjNn0pIcRApw=";
            dontNpmBuild = true;
          };

          go_1_27_5 =
            let
              version = "1.27.5";
              # New Go releases need a newer bootstrap toolchain than the nixpkgs revision pinned in flake.lock ships,
              # see the "Bootstrap" section of the Go release notes.
              # Self-bootstrap using the official prebuilt binary of the exact version we're building,
              # by setting GOROOT_BOOTSTRAP. Do not edit the version or hashes by hand:
              # run `make go-update-version` (optionally with GO_MINOR=X.Y or GO_VERSION=X.Y.Z),
              # which fetches them from go.dev and also updates devbox.json and go.mod.
              # The hash of each archive must stay on the line directly after the line naming the archive.
              bootstrapArchive = {
                x86_64-linux = {
                  file = "go${version}.linux-amd64.tar.gz";
                  sha256 = "sha256-F0so6u2rBO+YvxTuctJBItFPZvzeYYx2Aoth2fiP/5E=";
                };
                aarch64-linux = {
                  file = "go${version}.linux-arm64.tar.gz";
                  sha256 = "sha256-Zkbw/KQfiAkK7z67/CuTqAszwynxb4oUAwKAnuoOu9s=";
                };
                x86_64-darwin = {
                  file = "go${version}.darwin-amd64.tar.gz";
                  sha256 = "sha256-gwz8eqnKyVfwOQgTG+4qDg5dWyLxWW4rXc3YdA4e5Zc=";
                };
                aarch64-darwin = {
                  file = "go${version}.darwin-arm64.tar.gz";
                  sha256 = "sha256-/D5CrSUzFso4C4x5ZQ5ZSaIHADUkC8uhQCBADu8Z0rA=";
                };
              }.${system};
              goBootstrap = stdenv.mkDerivation {
                pname = "go-bootstrap";
                inherit version;
                src = fetchurl {
                  url = "https://go.dev/dl/${bootstrapArchive.file}";
                  sha256 = bootstrapArchive.sha256;
                };
                dontConfigure = true;
                dontBuild = true;
                installPhase = ''
                  mkdir -p $out
                  cp -a . $out
                '';
              };
            in
            go.overrideAttrs (oldAttrs: {
              inherit version;
              src = fetchurl {
                url = "https://go.dev/dl/go${version}.src.tar.gz";
                hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
              };
              # Skip patches that don't apply to this version
              patches = [ ];
              GOROOT_BOOTSTRAP = "${goBootstrap}";
            });
        };

        formatter = alejandra;
      }
    );
}
