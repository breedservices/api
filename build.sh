#!/usr/bin/env bash
set -e
ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

if ! command -v go > /dev/null; then
  echo "go not found in PATH. install golang or run inside nix devShell: nix develop"
  exit 1
fi
for bin in yt-dlp ffmpeg tesseract; do
  if ! command -v "$bin" > /dev/null; then
    echo "warning: $bin not found, some routes need it at runtime" >&2
  fi
done

echo "== Frontend =="
if command -v bun > /dev/null; then
  rm -rf "$ROOT/server/ui/assets"
  (cd "$ROOT/TS" && bun install --frozen-lockfile && bun run build)
elif command -v npm > /dev/null; then
  rm -rf "$ROOT/server/ui/assets"
  (cd "$ROOT/TS" && npm ci --ignore-scripts && npm run build)
else
  echo "warning: bun/npm not found, using existing server/ui assets" >&2
fi

echo "== Go =="
CGO_ENABLED=0 go build -trimpath -o serve ./server
echo "BUILD OK"
