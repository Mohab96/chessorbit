#!/usr/bin/env bash
# Fetch a real game PGN (with clocks) into testdata/pgn/ for tests and e2e
# fixtures (spec §12). Usage: scripts/fetch_test_pgn.sh <lichessGameId> [name]
set -euo pipefail
cd "$(dirname "$0")/.."

ID="${1:?usage: fetch_test_pgn.sh <lichessGameId> [name]}"
NAME="${2:-$ID}"
OUT="testdata/pgn/$NAME.pgn"

mkdir -p testdata/pgn
curl -fsSL \
  -H 'Accept: application/x-chess-pgn' \
  "https://lichess.org/game/export/$ID?clocks=1" \
  -o "$OUT"
echo "wrote $OUT"
