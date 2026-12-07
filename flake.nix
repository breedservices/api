{
  description = "Breed API: pure Go media service and Discord Activity host";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      forAllSystems = nixpkgs.lib.genAttrs nixpkgs.lib.platforms.linux;
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          inherit (pkgs) lib;
        in
        {
          default = self.packages.${system}.serve;

          frontend = pkgs.buildNpmPackage {
            pname = "breed-frontend";
            version = "1.0.0";
            src = lib.cleanSourceWith {
              src = ./TS;
              filter =
                path: _type:
                !(lib.hasPrefix (toString ./TS/node_modules) (toString path));
            };
            npmDepsHash = "sha256-vlUswiE/o3fQIkbgaWFDytQ8PRbqT63oMurWTeV0QJs=";
            installPhase = ''
              npm run build -- --outDir $out --emptyOutDir
            '';
          };

          serve = pkgs.buildGoModule {
            pname = "breed-api";
            version = "1.0.0";
            src = lib.cleanSourceWith {
              src = ./.;
              filter =
                path: _type:
                let
                  p = toString path;
                  base = builtins.baseNameOf p;
                  gitDir = toString ./.git;
                in
                !(p == gitDir || lib.hasPrefix (gitDir + "/") p)
                && !(lib.hasPrefix (toString ./result) p)
                && !(lib.hasPrefix (toString ./TS/node_modules) p)
                && !(lib.hasPrefix (toString ./server/ui/assets) p)
                && !(builtins.elem base [
                  "config.json"
                  "keys.json"
                  "games.json"
                  "rps.json"
                  "hangman.json"
                  "memory.json"
                  "wyr.json"
                  "wordrace.json"
                ])
                && !(lib.hasSuffix ".tmp" base);
            };
            vendorHash = "sha256-2sWz8XaSdxNG8N9k1MSAszzWC0+KtmNSqqvqpl4gljc=";
            subPackages = [ "server" ];

            preBuild = ''
              cp ${self.packages.${system}.frontend}/activity.html server/ui/activity.html
              rm -rf server/ui/assets
              cp -r ${self.packages.${system}.frontend}/assets server/ui/assets
            '';

            postInstall = ''
              mv $out/bin/server $out/bin/serve
              mkdir -p $out/share/bapi/fonts
              cp -r fonts/. $out/share/bapi/fonts/
            '';

            meta = {
              description = "Pure Go media/content API service with Discord Activity host";
              mainProgram = "serve";
              license = lib.licenses.mit;
            };
          };
        }
      );

      nixosModules.default = import ./config.nix;
      nixosModules.breed-api = self.nixosModules.default;

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            packages = with pkgs; [
              go
              bun
              yt-dlp
              ffmpeg
              tesseract
            ];
          };
        }
      );
    };
}
