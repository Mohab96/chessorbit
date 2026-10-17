#!/usr/bin/env bash
# Download the official Lichess puzzle database and import it (spec §9.6).
# Usage: scripts/import_puzzles.sh [limit]
#   limit  optional row cap for quick local imports (e.g. 5000)
set -euo pipefail
cd "$(dirname "$0")/.."

LIMIT="${1:-0}"
URL="https://database.lichess.org/lichess_db_puzzle.csv.zst"
TMPDIR="${TMPDIR:-/tmp}"
ARCHIVE="$TMPDIR/lichess_db_puzzle.csv.zst"
CSV="$TMPDIR/lichess_db_puzzle.csv"

command -v zstd >/dev/null || { echo "zstd is required (apt install zstd)"; exit 1; }

echo "downloading $URL  (about 300 MB)"
curl -fL --retry 3 -o "$ARCHIVE" "$URL"

echo "decompressing to $CSV"
zstd -dc "$ARCHIVE" > "$CSV"
wc -l "$CSV"

args=(-csv "$CSV")
if [ "$LIMIT" != "0" ]; then
  args+=(-limit "$LIMIT")
fi
go run ./cmd/admin import-puzzles "${args[@]}"
