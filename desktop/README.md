# Busse Shop Floor for Windows

One `.exe` (no installer, no `.env`): the whole site in a window, plus a tray icon
that pops up Windows notifications with **On my way / Accept / Open board** when a
request is waiting on you. Nothing runs locally; it talks to the central server.

- **Downloads:** GitHub Releases → `BusseShopFloor-x64.exe` (normal Windows 11 PCs) or
  `BusseShopFloor-x86.exe` (32-bit; runs on 64-bit Windows too).
- **First run:** opens the site and adds itself to *Start with Windows* (tray menu to turn off).
- **Alerts:** tray icon → *Sign in for alerts…* → sign in. The PC keeps a 180-day token
  (shows as a "desktop" session). Old requests (>30 min) aren't popped on startup.
- **Server address:** baked in at build (`SFIQ_SERVER_URL` repo variable); override from
  the tray → *Server address…* (saved in `%APPDATA%\BusseShopFloor\config.json`).
- **Needs:** Microsoft Edge WebView2 Runtime (built into Windows 11).
- **Pop-up name:** registers "Busse Shop Floor" for your Windows user on start (HKCU\Software\Classes\AppUserModelId\Busse.ShopFloor); falls back to the PowerShell label if Windows refuses it.

Release: `git tag v0.1.0 && git push origin v0.1.0`.
Local build: `GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" .`
