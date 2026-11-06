#!/usr/bin/env bash
# Show which puzzle themes are loaded and how many puzzles each has.
# Usage: scripts/list_puzzle_themes.sh
set -euo pipefail
cd "$(dirname "$0")/.."

DB_URL="${DATABASE_URL:-postgres:///chessorbit?host=/var/run/postgresql}"
psql "$DB_URL" -Atc "
  SELECT theme, count(*) AS puzzles
  FROM puzzles, unnest(themes) AS theme
  GROUP BY theme
  ORDER BY puzzles DESC, theme;"
