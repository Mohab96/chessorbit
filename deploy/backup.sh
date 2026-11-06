#!/usr/bin/env bash
# Nightly Postgres backup for ChessOrbit. Install:
#   sudo cp deploy/backup.sh /opt/chessorbit/backup.sh
#   crontab -e  ->  15 3 * * * /opt/chessorbit/backup.sh >> /var/log/chessorbit-backup.log 2>&1
set -euo pipefail

DB="${CHESSORBIT_DB:-chessorbit}"
DIR="${BACKUP_DIR:-/var/backups/chessorbit}"
KEEP_DAYS="${KEEP_DAYS:-14}"

mkdir -p "$DIR"
stamp="$(date +%Y%m%d-%H%M%S)"
out="$DIR/$DB-$stamp.dump"

pg_dump --format=custom --no-owner "$DB" > "$out"
find "$DIR" -name '*.dump' -mtime +"$KEEP_DAYS" -delete

echo "backup written: $out"
