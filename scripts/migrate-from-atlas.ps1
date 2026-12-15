<#
.SYNOPSIS
  Copies the sfiq database from MongoDB Atlas into the local MongoDB container.
  Uses the mongodump/mongorestore tools inside the mongo:7 image, so nothing
  extra needs installing.

.EXAMPLE
  .\scripts\migrate-from-atlas.ps1 -AtlasUri "mongodb+srv://user:pass@cluster.xxxx.mongodb.net" -Db sfiq
  .\scripts\migrate-from-atlas.ps1 -AtlasUri ... -Db sfiq_dev -Dev     # into the compose.dev.yml container
#>
param(
  [Parameter(Mandatory)] [string]$AtlasUri,
  [string]$Db = "sfiq",
  [switch]$Dev
)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$file = if ($Dev) { "compose.dev.yml" } else { "compose.yml" }
Push-Location $Root
try {
  docker compose -f $file up -d mongo
  Write-Host "Dumping $Db from Atlas and restoring locally (existing local $Db collections are replaced)..."
  docker compose -f $file exec -T mongo sh -c "mongodump --uri='$AtlasUri' --db='$Db' --archive --gzip | mongorestore --archive --gzip --drop --nsInclude='$Db.*'"
  if ($LASTEXITCODE -ne 0) { throw "migration failed" }
  Write-Host "Done. Point server\.env at mongodb://localhost:27017 (dev) - compose.yml sets it automatically for the server container."
} finally { Pop-Location }
