#!/usr/bin/env bash
# Copy a database from Atlas into the local compose MongoDB (replaces what's there).
#   ./deploy/migrate-from-atlas.sh 'mongodb+srv://user:pass@cluster.xxxx.mongodb.net' ATLAS_DB [LOCAL_DB]
# ATLAS_DB = the MONGO_DB you used against Atlas (e.g. sfiq_dev); LOCAL_DB defaults to sfiq.
set -euo pipefail
URI=${1:?Atlas URI}; FROM=${2:?Atlas database name}; TO=${3:-${MONGO_DB:-sfiq}}
cd "$(dirname "$0")/.."
docker compose up -d mongo
docker compose exec -T mongo sh -c "mongodump --uri='$URI' --db='$FROM' --archive --gzip | mongorestore --archive --gzip --drop --nsInclude='$FROM.*' --nsFrom='$FROM.*' --nsTo='$TO.*'"
docker compose restart server
echo "done: $FROM (Atlas) -> $TO (local). Sign in again; old sign-ins came across with the data."
