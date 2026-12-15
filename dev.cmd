@echo off
rem Double-click or run "dev" from the repo root. Passes options through, e.g.:  dev -Restart
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\dev.ps1" %*
