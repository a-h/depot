{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    gitignore = {
      url = "github:hercules-ci/gitignore.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    version = {
      url = "github:a-h/version";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    templ = {
      url = "github:a-h/templ/v0.3.1118";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    xc = {
      url = "github:joerdav/xc";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      gitignore,
      templ,
      version,
      xc,
    }:
    let
      allSystems = [
        "x86_64-linux" # 64-bit Intel/AMD Linux
        "aarch64-linux" # 64-bit ARM Linux
        "x86_64-darwin" # 64-bit Intel macOS
        "aarch64-darwin" # 64-bit ARM macOS
      ];

      forAllSystems =
        f:
        nixpkgs.lib.genAttrs allSystems (
          system:
          f {
            system = system;
            pkgs = import nixpkgs {
              inherit system;
              overlays = [
                (final: prev: {
                  xc = xc.outputs.packages.${system}.xc;
                  version = version.outputs.packages.${system}.default;
                  templ = templ.outputs.packages.${system}.templ;
                  python3WithPip = prev.python3.withPackages (ps: [
                    ps.pip
                  ]);
                })
              ];
            };
          }
        );

      v = builtins.readFile ./.version;

      # Build app.
      app =
        {
          name,
          pkgs,
          system,
        }:
        pkgs.buildGoModule {
          pname = name;
          version = v;
          src = gitignore.lib.gitignoreSource ./.;
          vendorHash = "sha256-iN0RqQ/wgfKHdX3TQTna+9jDWZQC8AogFx52RfHlV0E=";
          subPackages = [ "cmd/${name}" ];
          ldflags = [
            "-s"
            "-w"
          ];
          # Skip tests, we run those as part of CI.
          doCheck = false;
        };

      # Build Docker containers.
      dockerImage =
        {
          name,
          pkgs,
          system,
        }:
        pkgs.dockerTools.streamLayeredImage {
          name = "ghcr.io/a-h/depot";
          tag = "latest";
          contents = [
            pkgs.coreutils
            pkgs.bash
            pkgs.cacert
            pkgs.dockerTools.caCertificates
            pkgs.sqlite
            (app { inherit name pkgs system; })
          ];
          # Write the user files as regular files, because Docker does not follow
          # symlinks into the Nix store when it resolves the user for `docker exec`.
          fakeRootCommands = ''
            mkdir -p etc depot-store
            echo "user:x:1000:1000:user:/home/user:/bin/false" > etc/passwd
            echo "user:x:1000:" > etc/group
            echo "user:!:1::::::" > etc/shadow
            chown 1000:1000 depot-store
          '';
          # The config attribute maps to Docker's container config JSON:
          # https://docs.docker.com/engine/api/v1.41/#operation/ImageBuild
          config = {
            Cmd = [
              "depot"
              "serve"
            ];
            Env = [ "DEPOT_STORE_PATH=/depot-store" ];
            User = "user:user";
            ExposedPorts = {
              "8080/tcp" = { };
            };
          };
        };

      # Development tools used.
      devTools = pkgs: [
        pkgs.crane
        pkgs.gh
        pkgs.git
        pkgs.go
        pkgs.templ
        pkgs.version
        pkgs.xc

        # Used to test the depot system.
        pkgs.nodejs
        pkgs.python3WithPip
        pkgs.seaweedfs
      ];

      name = "depot";
    in
    {
      # `nix build` builds the app.
      # `nix build .#docker-image` builds a script that streams the Docker image to stdout.
      # You will need a Linux system to build and run the script.
      # e.g. nix build .#packages.x86_64-linux.docker-image
      packages = forAllSystems (
        { system, pkgs }:
        rec {
          default = app {
            name = name;
            pkgs = pkgs;
            system = system;
          };
          depot = default;
        }
        // (
          if pkgs.stdenv.hostPlatform.isLinux then
            {
              docker-image = dockerImage {
                name = name;
                pkgs = pkgs;
                system = system;
              };
            }
          else
            { }
        )
      );

      # `nix develop` provides a shell containing required tools.
      devShells = forAllSystems (
        { system, pkgs }: {
          default = pkgs.mkShell {
            buildInputs = (devTools pkgs);
          };
        }
      );
    };
}
