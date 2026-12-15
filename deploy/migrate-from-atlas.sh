#!/usr/bin/env bash
# Copy a database from Atlas into the local compose MongoDB.
#   ./deploy/migrate-from-atlas.sh 'mongodb+srv://user:pass@cluster.xxxx.mongodb.net' sfiq
set -euo pipefail
URI=${1:?Atlas URI}; DB=${2:-sfiq}
cd "$(dirname "$0")/.."
docker compose up -d mongo
docker compose exec -T mongo sh -c "mongodump --uri='$URI' --db='$DB' --archive --gzip | mongorestore --archive --gzip --drop --nsInclude='$DB.*'"
echo "done"
