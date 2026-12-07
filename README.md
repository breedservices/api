# Bot API

Go HTTP server used by the bot for search, media downloads, image rendering
(captions, quotes, level cards), OCR, and stats images. It also hosts the
Discord Activity page with the games.

The frontend is React + TypeScript built with Vite and Tailwind, in `TS/`.
The built files land in `server/ui/` and are embedded into the Go binary.

Games on the activity page:

- Tic-Tac-Toe, 2 players
- Rock-Paper-Scissors, 2 players
- Hangman, 2 to 10 players, one picks the word, the rest guess
- Memory Match, 2 to 4 players, flip pairs for points
- Would You Rather, 2 to 10 players, vote and reveal
- Word Race, 2 to 10 players, race to guess the 5 letter word

Some routes shell out to `yt-dlp`, `ffmpeg`, and `tesseract`, so those
binaries need to be installed where the server runs.

## Run

```bash
cp config.example.json config.json
cp keys.example.json keys.json
./build.sh
./serve
```

Default port is 5461.

## Config

`config.json` holds settings like the port, Discord Activity credentials,
and extractor options. The path can be changed with the `CONFIG` env var.

Env vars that override config:

| Var | Default | What |
| --- | --- | --- |
| `PORT` | 5461 | HTTP port |
| `CONFIG` | `config.json` | Config file path |
| `KEYS_FILE` | `keys.json` | Keys file path |
| `FONTS_DIR` | `./fonts` | Font directory |
| `TESSDATA_DIR` | system | Tesseract data directory |
| `IMAGEIO_FFMPEG_EXE` | auto | ffmpeg binary |
| `DISCORD_CLIENT_ID` | config | Activity OAuth client id |
| `DISCORD_CLIENT_SECRET` | config | Activity OAuth client secret |
| `GAMES_FILE` | `games.json` | Tic-Tac-Toe save file |
| `RPS_FILE` | `rps.json` | Rock-Paper-Scissors save file |
| `HANGMAN_FILE` | `hangman.json` | Hangman save file |
| `MEMORY_FILE` | `memory.json` | Memory Match save file |
| `WYR_FILE` | `wyr.json` | Would You Rather save file |
| `WORDRACE_FILE` | `wordrace.json` | Word Race save file |

Game save files are created next to the binary and removed when there are
no active games left.

## Keys

Every endpoint except the static pages needs a key.

Keys live in `keys.json`, edited by hand:

```json
{
  "keys": {
    "some-long-random-string": { "limit": 60 },
    "bot-key": { "limit": 600 }
  }
}
```

`limit` is requests per minute for that key, fixed window.
Changes are picked up without a restart.

Send it as a bearer token:

```bash
curl http://127.0.0.1:5461/health -H "Authorization: Bearer some-long-random-string"
```

No key, or an unknown key, gets a 401. Over the limit gets a 429
with a `Retry-After` header.

## Endpoints

Full list with examples is in [API.md](./API.md).
Image routes return raw image bytes, not uploaded URLs.

## Activity

The activity page is served at `/`. To launch it from Discord:

1. Enable Activities in the Discord developer portal.
2. Set a URL mapping: prefix `/` to the public host of this server.
3. Set `discord_client_id` and `discord_client_secret` in config, or env vars.
4. Run `/games` with the bot, or use the app launcher.

## Build

Needs Go and either Bun or npm for the frontend. On Debian/Ubuntu:

```bash
apt install golang-go tesseract-ocr ffmpeg yt-dlp
./build.sh
```

`build.sh` builds the frontend with Bun when present, falls back to npm,
then runs `go build`. It warns if `yt-dlp`, `ffmpeg`, or `tesseract` are
missing, since a few routes need them at runtime.

`update.sh` updates Go deps, the Nix flake lock, yt-dlp and ddgs, then rebuilds.

For frontend-only work:

```bash
cd TS
bun install
bun run dev    # vite dev server
bun run build  # typecheck + build into ../server/ui
```

## Nix

```bash
nix build .#serve
nix develop
```

There is also a NixOS module in `config.nix`:

```nix
services.breed-api = {
  enable = true;
  package = inputs.breed-api.packages.${pkgs.stdenv.hostPlatform.system}.default;
  configFile = /etc/breed-api/config.json;
  keysFile = /etc/breed-api/keys.json;
};
```
