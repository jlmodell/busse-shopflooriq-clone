<#
.SYNOPSIS
  Starts the Go (Fiber) API server and the Next.js web app, each in its own window.

.EXAMPLE
  .\scripts\dev.ps1                 # MongoDB from server\.env (sessions/data survive restarts)
  .\scripts\dev.ps1 -Import         # (re)load tools\sfiq-export\export into MongoDB first
  .\scripts\dev.ps1 -Mem            # in-memory server seeded from the export (data lost on restart)
  .\scripts\dev.ps1 -Restart        # stop both, git pull, start both again
  .\scripts\dev.ps1 -Stop           # stop both
  .\scripts\dev.ps1 -ServerOnly     # just restart the Go server (after backend changes)
  .\scripts\dev.ps1 -Watch          # start both, then poll GitHub every 60 s: pull, and restart
                                   # the Go server / reinstall web deps only when those changed
  .\scripts\dev.ps1 -Watch -Interval 30
#>
param(
  [switch]$Mem,
  [switch]$Import,
  [switch]$Restart,
  [switch]$Stop,
  [switch]$ServerOnly,
  [switch]$NoPull,
  [switch]$Watch,
  [int]$Interval = 60,
  [string]$Export = "",
  [string]$AdminEmails = "jmodell@busseinc.com"
)

$ErrorActionPreference = "Stop"
$Root   = Split-Path -Parent $PSScriptRoot
$Server = Join-Path $Root "server"
$Web    = Join-Path $Root "web"
if (-not $Export) { $Export = Join-Path $Root "tools\sfiq-export\export" }
$PidFile = Join-Path $env:TEMP "sfiq-dev-pids.json"

function Kill-Tree($processId) {
  if (-not $processId) { return }
  # via cmd so a "process not found" message can't become a PowerShell error
  cmd /c "taskkill /PID $processId /T /F >nul 2>&1" | Out-Null
}

function Free-Port([int]$port) {
  Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
    ForEach-Object { Kill-Tree $_.OwningProcess }
}

function Stop-Dev([switch]$ServerOnly) {
  if (Test-Path $PidFile) {
    $pids = Get-Content $PidFile | ConvertFrom-Json
    $targets = if ($ServerOnly) { @($pids.server) } else { @($pids.server, $pids.web) }
    foreach ($p in $targets) {
      Kill-Tree $p
    }
  }
  # Fallback: whatever still holds the ports
  $ports = if ($ServerOnly) { @(8080) } else { @(8080, 3000) }
  foreach ($port in $ports) {
    Free-Port $port
  }
}

function Start-Server {
  if (-not $Mem) {
    $cmd = "go run ./cmd/sfiq"
  } else {
    if (-not (Test-Path $Export)) { Write-Warning "Export folder not found: $Export (starting empty)"; $cmd = "go run ./cmd/sfiq -mem" }
    else { $cmd = "go run ./cmd/sfiq -mem -seed `"$Export`"" }
  }
  $script = "`$host.UI.RawUI.WindowTitle='SFIQ server (Go)'; `$env:ADMIN_EMAILS='$AdminEmails'; `$env:HTTP_ADDR='127.0.0.1:8080'; Set-Location '$Server'; $cmd"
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

if ($Import -and -not $Mem) {
  if (-not (Test-Path $Export)) { throw "Export folder not found: $Export" }
  Write-Host "Importing $Export into MongoDB..."
  Push-Location $Server
  $env:ADMIN_EMAILS = $AdminEmails
  go run ./cmd/sfiq import -dir "$Export"
  $code = $LASTEXITCODE
  Pop-Location
  if ($code -ne 0) { throw "import failed (exit $code) - is MongoDB running and MONGO_URI set in server\.env?" }
}

$old = if (Test-Path $PidFile) { Get-Content $PidFile | ConvertFrom-Json } else { $null }
$serverPid = Start-Server
$webPid = if ($ServerOnly -and $old) { $old.web } else { Start-Web }
@{ server = $serverPid; web = $webPid } | ConvertTo-Json | Set-Content $PidFile

Write-Host ""
Write-Host "API:  http://localhost:8080/healthz"
Write-Host "Web:  http://localhost:3000"
if ($Mem) { Write-Host "Mode: in-memory (data and sessions reset on server restart)" } else { Write-Host "Mode: MongoDB (see server\.env MONGO_URI / MONGO_DB)" }
Start-Sleep -Seconds 6
Start-Process "http://localhost:3000"

if (-not $Watch) { return }

# ---- watch loop: runs in this window until Ctrl+C ----
Write-Host ""
Write-Host "Watching origin/main every $Interval s (Ctrl+C to stop watching; servers keep running)."
Push-Location $Root
try {
  while ($true) {
    Start-Sleep -Seconds $Interval
    git fetch --quiet origin 2>$null
    if ($LASTEXITCODE -ne 0) { Write-Host "$(Get-Date -Format T)  fetch failed, will retry"; continue }
    $local  = git rev-parse HEAD
    $remote = git rev-parse '@{u}'
    if ($local -eq $remote) { continue }

    if (git status --porcelain --untracked-files=no) {
      Write-Warning "$(Get-Date -Format T)  new commits, but you have local edits - not pulling. Commit/stash, or run: git pull --rebase"
      continue
    }
    git pull --rebase --quiet
    if ($LASTEXITCODE -ne 0) { Write-Warning "pull failed - fix manually"; continue }
    $changed = git diff --name-only $local HEAD
    git log --oneline "$local..HEAD" | ForEach-Object { Write-Host "  + $_" }

    $pids = Get-Content $PidFile | ConvertFrom-Json
    if ($changed -match '^server/') {
      Write-Host "$(Get-Date -Format T)  server changed - restarting Go server (in-memory data resets)"
      Kill-Tree $pids.server
      Free-Port 8080
      $pids.server = Start-Server
    }
    if ($changed -match '^web/package(-lock)?\.json$') {
      Write-Host "$(Get-Date -Format T)  web dependencies changed - reinstalling and restarting web"
      Kill-Tree $pids.web
      Free-Port 3000
      Push-Location $Web; npm install; Pop-Location
      $pids.web = Start-Web
    } elseif ($changed -match '^web/') {
      Write-Host "$(Get-Date -Format T)  web changed - Next.js reloads it automatically"
    }
    $pids | ConvertTo-Json | Set-Content $PidFile
  }
} finally {
  Pop-Location
}
