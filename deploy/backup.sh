#!/usr/bin/env bash
# Nightly Postgres backup for Postmortem. Install:
#   sudo cp deploy/backup.sh /opt/postmortem/backup.sh
#   crontab -e  ->  15 3 * * * /opt/postmortem/backup.sh >> /var/log/postmortem-backup.log 2>&1
set -euo pipefail

DB="${POSTMORTEM_DB:-postmortem}"
DIR="${BACKUP_DIR:-/var/backups/postmortem}"
KEEP_DAYS="${KEEP_DAYS:-14}"

mkdir -p "$DIR"
stamp="$(date +%Y%m%d-%H%M%S)"
out="$DIR/$DB-$stamp.dump"

pg_dump --format=custom --no-owner "$DB" > "$out"
find "$DIR" -name '*.dump' -mtime +"$KEEP_DAYS" -delete

echo "backup written: $out"
