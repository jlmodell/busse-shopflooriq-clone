#!/usr/bin/env bash
# Nightly MongoDB dump from the compose container; keeps 14 days.
# Cron: 15 2 * * * /srv/sfiq-src/deploy/backup-mongo.sh
# Copies land in ./backups (mounted into the container) and BACKUP_DIR (e.g. the Synology share).
set -euo pipefail
cd "$(dirname "$0")/.."
DB=${MONGO_DB:-sfiq}
NAME="sfiq-$(date +%F).archive.gz"
docker compose exec -T mongo mongodump --db="$DB" --archive="/backups/$NAME" --gzip
if [ -n "${BACKUP_DIR:-}" ]; then mkdir -p "$BACKUP_DIR" && cp "backups/$NAME" "$BACKUP_DIR/"; fi
find backups ${BACKUP_DIR:+"$BACKUP_DIR"} -name 'sfiq-*.archive.gz' -mtime +14 -delete
