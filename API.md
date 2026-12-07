# Bot API — HTTP Reference

Run `./serve`. Default base URL:

```
http://127.0.0.1:5461
```

All responses are JSON. Errors are returned as:

```json
{ "error": "human readable message" }
```

## Quick start

Health check:

```bash
curl http://127.0.0.1:5461/health
```

Example (search):

```bash
curl -X POST http://127.0.0.1:5461/search/web \
  -H "Content-Type: application/json" \
  -d '{"q":"rust axum","count":5}'
```

Python:

```python
import aiohttp, asyncio

async def main():
    async with aiohttp.ClientSession() as s:
        async with s.post("http://127.0.0.1:5461/search/web",
                          json={"q": "rust axum", "count": 5}) as r:
            print(await r.json())

asyncio.run(main())
```

Node:

```js
const res = await fetch("http://127.0.0.1:5461/search/web", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ q: "rust axum", count: 5 })
});
console.log(await res.json());
```

## Authentication

All API routes need a key from `keys.json`:

```
Authorization: Bearer <key>
```

`limit` in keys.json is requests per minute for that key (fixed window).
Missing or unknown key: 401. Over the limit: 429 with `Retry-After`.

Static pages (`/`, `/sdk.js`, `/docs`, `/health`, `/api/token`) are open
so the Discord Activity and docs page can load.
Activity routes (`/activity/...`) need a Discord Bearer token, verified server-side.

## Python client

```python
from python.client import api_get, api_get_list
data = await api_get("/search/web", {"query": "x", "max_results": 5})
```

## Endpoint list

GET (query string params):

| Route | Purpose |
| --- | --- |
| /health | Liveness |
| /spotify/token | Spotify access token |
| /religion/bible | Bible lookup |
| /religion/bible/random | Random verse |
| /religion/quran | Quran lookup |
| /religion/quran/random | Random ayah |
| /youtube/search | YouTube search |
| /youtube/video | Video metadata |
| /youtube/download | Download media (file response) |
| /soundcloud/search | SoundCloud search |
| /soundcloud/track | Track details |
| /soundcloud/user | User profile |
| /soundcloud/playlist | Playlist details |
| /soundcloud/usertracks | User tracks |
| /soundcloud/related | Related tracks |
| /soundcloud/download/audio | Audio download (file response) |
| /tiktok/latest | Latest TikToks for a user |
| /utility/dominant-color | Dominant color of an image |
| /activity/state | Tic-tac-toe game state (`?instance=&id=`) |
| /fun/quote/fonts | Available quote fonts |

POST (JSON body):

| Route | Purpose |
| --- | --- |
| /search/web | Web search |
| /search/images | Image search |
| /utility/ocr | OCR text from image (`{url}` or `{data_b64}` → `{text}`) |
| /utility/svg | SVG render (image response) |
| /utility/zip | Zip utility (image response) |
| /fun/caption | Image caption (raw PNG/GIF response) |
| /fun/img2gif | Image to GIF (image response) |
| /fun/vid2gif | Video to GIF (raw GIF response) |
| /fun/quote | Quote image |
| /levelling/card | Level card (image response) |
| /levelling/levelup | Level up image |
| /levelling/leaderboard | Leaderboard image |
| /stats/dashboard | Stats dashboard image |
| /api/token | Discord Activity OAuth code exchange (`{code}` → `{access_token}`) |
| /activity/join | Join tic-tac-toe game for an activity instance (`{instance,id,name}`) |
| /activity/move | Make a tic-tac-toe move (`{instance,id,cell}`) |
| /activity/reset | Reset the tic-tac-toe board (`{instance,id}`) |

Activity page is served at `GET /` (Embedded App SDK glue, `/sdk.js` vendored).
Set `discord_client_id`/`discord_client_secret` in config, or env
`DISCORD_CLIENT_ID`/`DISCORD_CLIENT_SECRET`.

## Conventions

- Boolean/numeric query params are coerced (`"true"`, `"false"`, numbers).
- File-producing routes return binary bodies directly.
- Binary image routes return the rendered image directly.
- Long-running routes have per-route timeouts (25s–320s).

## Configuration

See `config.example.json`. Override the config path with `CONFIG`.
Secrets (upload keys, Discord client secret) should never be committed.

## License / usage

This API is provided as-is for bot and automation use. If you expose it
publicly, add rate limiting and authentication at your reverse proxy.