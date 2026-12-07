{ config, lib, pkgs, ... }:

let
  cfg = config.services.breed-api;
in
{
  options.services.breed-api = {
    enable = lib.mkEnableOption "Breed API service (Go media API and Discord Activity host)";

    package = lib.mkOption {
      type = lib.types.package;
      description = "serve package. Usually the flake output: breed-api.packages.\${pkgs.stdenv.hostPlatform.system}.default";
    };

    port = lib.mkOption {
      type = lib.types.port;
      default = 5461;
      description = "HTTP port. Matches PORT which overrides config.json.";
    };

    configFile = lib.mkOption {
      type = lib.types.path;
      description = "Path to config.json. See config.example.json in the api repo.";
    };

    keysFile = lib.mkOption {
      type = lib.types.path;
      description = "Path to keys.json. See keys.example.json in the api repo.";
    };

    environmentFile = lib.mkOption {
      type = lib.types.nullOr lib.types.path;
      default = null;
      description = ''
        Optional systemd environment file for secrets, e.g.
        DISCORD_CLIENT_ID, DISCORD_CLIENT_SECRET.
      '';
    };

    fontsDir = lib.mkOption {
      type = lib.types.path;
      default = "${cfg.package}/share/bapi/fonts";
      description = "Font directory served to render routes.";
    };

    tessdataDir = lib.mkOption {
      type = lib.types.path;
      default = "${pkgs.tesseract}/share/tessdata";
      description = "Tesseract tessdata directory (TESSDATA_DIR).";
    };

    user = lib.mkOption {
      type = lib.types.str;
      default = "breed-api";
      description = "System user running the service.";
    };
  };

  config = lib.mkIf cfg.enable {
    users.users.${cfg.user} = {
      isSystemUser = true;
      group = cfg.user;
      description = "Breed API service user";
    };
    users.groups.${cfg.user} = { };

    systemd.services.breed-api = {
      description = "Breed API (Go media service, Discord Activity host)";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];

      environment = {
        PORT = toString cfg.port;
        CONFIG = cfg.configFile;
        KEYS_FILE = cfg.keysFile;
        FONTS_DIR = cfg.fontsDir;
        TESSDATA_DIR = cfg.tessdataDir;
        MALLOC_ARENA_MAX = "2";
        GAMES_FILE = "/var/lib/breed-api/games.json";
        RPS_FILE = "/var/lib/breed-api/rps.json";
        HANGMAN_FILE = "/var/lib/breed-api/hangman.json";
        MEMORY_FILE = "/var/lib/breed-api/memory.json";
        WYR_FILE = "/var/lib/breed-api/wyr.json";
        WORDRACE_FILE = "/var/lib/breed-api/wordrace.json";
        PATH = lib.makeBinPath [
          pkgs.yt-dlp
          pkgs.ffmpeg
          pkgs.tesseract
          pkgs.uv
        ];
      };

      serviceConfig = {
        Type = "simple";
        ExecStart = "${cfg.package}/bin/serve";
        User = cfg.user;
        Group = cfg.user;
        StateDirectory = "breed-api";
        Restart = "on-failure";
        RestartSec = 5;
        EnvironmentFile = lib.mkIf (cfg.environmentFile != null) cfg.environmentFile;

        NoNewPrivileges = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = "read-only";
        PrivateDevices = true;
        ProtectKernelTunables = true;
        ProtectControlGroups = true;
        RestrictSUIDSGID = true;
      };
    };
  };
}
