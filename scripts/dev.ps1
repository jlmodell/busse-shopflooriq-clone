<#
.SYNOPSIS
  Starts the Go (Fiber) API server and the Next.js web app, each in its own window.

.EXAMPLE
  .\scripts\dev.ps1                 # in-memory server seeded from tools\sfiq-export\export
  .\scripts\dev.ps1 -Mongo          # use MongoDB from server\.env instead of -mem
  .\scripts\dev.ps1 -Restart        # stop both, git pull, start both again
  .\scripts\dev.ps1 -Stop           # stop both
  .\scripts\dev.ps1 -ServerOnly     # just restart the Go server (after backend changes)
#>
param(
  [switch]$Mongo,
  [switch]$Restart,
  [switch]$Stop,
  [switch]$ServerOnly,
  [switch]$NoPull,
  [string]$Export = "",
  [string]$AdminEmails = "jmodell@busseinc.com"
)

$ErrorActionPreference = "Stop"
$Root   = Split-Path -Parent $PSScriptRoot
$Server = Join-Path $Root "server"
$Web    = Join-Path $Root "web"
if (-not $Export) { $Export = Join-Path $Root "tools\sfiq-export\export" }
$PidFile = Join-Path $env:TEMP "sfiq-dev-pids.json"

function Stop-Dev([switch]$ServerOnly) {
  if (Test-Path $PidFile) {
    $pids = Get-Content $PidFile | ConvertFrom-Json
    $targets = if ($ServerOnly) { @($pids.server) } else { @($pids.server, $pids.web) }
    foreach ($p in $targets) {
      if ($p) { taskkill /PID $p /T /F 2>$null | Out-Null }
    }
  }
  # Fallback: whatever still holds the ports
  $ports = if ($ServerOnly) { @(8080) } else { @(8080, 3000) }
  foreach ($port in $ports) {
    Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
      ForEach-Object { taskkill /PID $_.OwningProcess /T /F 2>$null | Out-Null }
  }
}

function Start-Server {
  if ($Mongo) {
    $cmd = "go run ./cmd/sfiq"
  } else {
    if (-not (Test-Path $Export)) { Write-Warning "Export folder not found: $Export (starting empty)"; $cmd = "go run ./cmd/sfiq -mem" }
    else { $cmd = "go run ./cmd/sfiq -mem -seed `"$Export`"" }
  }
  $script = "`$host.UI.RawUI.WindowTitle='SFIQ server (Go)'; `$env:ADMIN_EMAILS='$AdminEmails'; Set-Location '$Server'; $cmd"
  (Start-Process powershell -ArgumentList "-NoExit", "-Command", $script -PassThru).Id
}

function Start-Web {
  $script = "`$host.UI.RawUI.WindowTitle='SFIQ web (Next.js)'; Set-Location '$Web'; if (-not (Test-Path node_modules)) { npm install }; npm run dev"
  (Start-Process powershell -ArgumentList "-NoExit", "-Command", $script -PassThru).Id
}

if ($Stop) { Stop-Dev; Remove-Item $PidFile -ErrorAction SilentlyContinue; Write-Host "Stopped."; return }

if ($Restart -or $ServerOnly) { Stop-Dev -ServerOnly:$ServerOnly }

if (-not $NoPull) {
  Push-Location $Root
  $before = git rev-parse HEAD
  git pull --rebase
  $changed = git diff --name-only $before HEAD
  Pop-Location
  if (-not $ServerOnly -and ($changed -match '^web/package(-lock)?\.json$')) {
    Write-Host "web/package.json changed - running npm install"
    Push-Location $Web; npm install; Pop-Location
  }
}

$old = if (Test-Path $PidFile) { Get-Content $PidFile | ConvertFrom-Json } else { $null }
$serverPid = Start-Server
$webPid = if ($ServerOnly -and $old) { $old.web } else { Start-Web }
@{ server = $serverPid; web = $webPid } | ConvertTo-Json | Set-Content $PidFile

Write-Host ""
Write-Host "API:  http://localhost:8080/healthz"
Write-Host "Web:  http://localhost:3000"
if (-not $Mongo) { Write-Host "Mode: in-memory (data and sessions reset on server restart)" }
Start-Sleep -Seconds 6
Start-Process "http://localhost:3000"
