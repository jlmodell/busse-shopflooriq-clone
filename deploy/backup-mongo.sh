#!/usr/bin/env bash
# Nightly MongoDB dump, keeps 14 days. Cron: 15 2 * * * /opt/sfiq/backup-mongo.sh
set -euo pipefail
DIR=${BACKUP_DIR:-/mnt/synology/backups/sfiq}
mkdir -p "$DIR"
mongodump --uri "${MONGO_URI:-mongodb://127.0.0.1:27017}" --db "${MONGO_DB:-sfiq}" --archive="$DIR/sfiq-$(date +%F).archive.gz" --gzip
find "$DIR" -name 'sfiq-*.archive.gz' -mtime +14 -delete
