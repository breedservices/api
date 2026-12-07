# Bot API

Small HTTP server in Go. use it for search, media downloads,
image rendering (captions, quotes, level cards), OCR, and stats images.
It also serves Discord Activity page with games and more!.

Pure Go. Some routes shell out to `yt-dlp`, `ffmpeg`, and `tesseract`,
so those binaries need to be installed where it runs.

## Run

```bash
cp config.example.json config.json
cp keys.example.json keys.json
./build.sh
./serve
```

Default port is 5461.

## Config

`config.json` holds settings like the port and upload keys.
The path can be changed with the `CONFIG` env var.

Env vars that override config:

| Var | Default | What |
| --- | --- | --- |
| `PORT` | 5461 | HTTP port |
| `CONFIG` | `config.json` | Config file path |
| `KEYS_FILE` | `keys.json` | Keys file path |
| `FONTS_DIR` | `./fonts` | Font directory |
| `TESSDATA_DIR` | system | Tesseract data directory |
| `IMAGEIO_FFMPEG_EXE` | auto | ffmpeg binary |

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

The bot sends its key automatically when
`social_api.key` is set in the bot config.

## Endpoints

Full list with examples is in [API.md](./API.md).
Image routes return raw image bytes, not uploaded URLs.

## Build

Needs Go. On Debian/Ubuntu:

```bash
apt install golang-go tesseract-ocr ffmpeg yt-dlp
./build.sh
```

`build.sh` prints a warning if `yt-dlp`, `ffmpeg`, or `tesseract`
are missing, since a few routes need them at runtime.

## Nix

```bash
nix build .#serve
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
