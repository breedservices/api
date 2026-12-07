#!/usr/bin/env bash
set -e
ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

if command -v go > /dev/null; then
  echo "== go deps =="
  go get -u ./...
  go mod tidy
fi

if command -v nix > /dev/null; then
  echo "== nix flake lock =="
  nix flake update || true
  echo "warning: flake.nix vendorHash/npmDepsHash may need refresh from build error output"
fi

if command -v npm > /dev/null && [ -d "$ROOT/TS" ]; then
  (cd "$ROOT/TS" && npm install --package-lock-only --ignore-scripts) || true
fi

if command -v uv > /dev/null; then
  echo "== uv tools =="
  uv tool upgrade yt-dlp || true
  uv tool upgrade ddgs || true
elif command -v yt-dlp > /dev/null; then
  echo "== yt-dlp =="
  yt-dlp -U || true
fi

echo "== rebuild =="
./build.sh
echo "updated, restart ./serve to pick up changes"
