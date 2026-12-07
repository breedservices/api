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

          serve = pkgs.buildGoModule {
            pname = "breed-api";
            version = "1.0.0";
            src = lib.cleanSourceWith {
              src = ./.;
              filter =
                path: _type:
                let
                  p = toString path;
                in
                !(lib.hasPrefix (toString ./.git) p)
                && !(lib.hasPrefix (toString ./result) p);
            };
            vendorHash = "sha256-RTEhJOXb0C9bEcsfvphA6RGwNX/BH5/7Vv+0P89NEzU=";
            subPackages = [ "server" ];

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
              yt-dlp
              ffmpeg
              tesseract
            ];
          };
        }
      );
    };
}
