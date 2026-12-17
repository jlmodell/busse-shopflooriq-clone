# Deploying on-prem with Docker

One Linux VM on the floor network runs everything from `compose.yml`: **MongoDB**, the **Go server** (API, scheduler, email, lights, Discord) and the **web app**. No cloud database. `docs/OFFLINE.md` lists what still touches the internet.

> Status: the images' contents were checked piece by piece (static server binary + `sfiq health`, the web image's file layout run in production mode), but `docker compose up` itself has not been run end to end yet. Expect to fix a typo or two on first boot; tell Claude what you see.

## 1. The VM

- Debian 12 or Ubuntu 24.04, 2 vCPU, 4 GB RAM, 40 GB disk (attachments live in MongoDB).
- Static IP or DHCP reservation, and a DNS name people will type (e.g. `shopfloor.bhd-ny.com` → the VM).
- Outbound internet for: SMTP2GO (email), Govee cloud (lights), Discord (log), and — **at build time only** — Docker Hub, the Go/npm registries and Google Fonts.
- Correct clock (`timedatectl` shows NTP active). The plant time zone is set in the app, not the VM.

```bash
# Docker Engine + compose plugin (official convenience script)
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker $USER && newgrp docker
docker compose version
```

## 2. Get the code and configure

```bash
sudo mkdir -p /srv/sfiq && sudo chown $USER /srv/sfiq
git clone https://github.com/jlmodell/busse-shopflooriq-clone /srv/sfiq
cd /srv/sfiq
cp server/.env.example server/.env && chmod 600 server/.env
nano server/.env
```

| Key | Set it to |
|---|---|
| `SESSION_SECRET` | a long random string: `openssl rand -hex 32`. Keeps one-tap email links valid across restarts. |
| `PUBLIC_URL` | exactly what people type, e.g. `https://shopfloor.bhd-ny.com` (used in emails, pop-ups, Discord links) |
| `SECURE_COOKIES` | `true` if `PUBLIC_URL` is https, otherwise `false` (sign-in fails if this is `true` over plain http) |
| `ADMIN_EMAILS` | `jmodell@busseinc.com` (comma-separated; these can always sign in as admin) |
| `SMTP_HOST/PORT/USER/PASS`, `SMTP_FROM` | SMTP2GO relay, from `it@busseinc.com` |
| `GOVEE_API_KEY` | the rotated key |
| `OPS_WEBHOOK_URL` | Discord webhook for IT alerts (also the request log unless one is set in Plant settings or `DISCORD_ACTIVITY_WEBHOOK`) |
| `PLANT_TZ` | `America/New_York` (only the default; Admin → Plant settings wins) |

Leave `MONGO_URI` and `HTTP_ADDR` alone: compose overrides both. Never commit `server/.env`.

## 3. Start it

```bash
cd /srv/sfiq
SFIQ_VERSION=$(git describe --tags --always) docker compose up -d --build
docker compose ps            # mongo, server, web all "healthy"/"running" (first build takes a few minutes)
docker compose logs -f server
```

You should see a 🟢 "Shop Floor server started" post in Discord. The site is on `http://<vm>:3000`.

## 4. Load data (once)

```bash
# Shop Floor IQ export folder copied to the VM (personal data: keep it out of git, delete after)
docker compose run --rm -v /path/to/export:/export:ro server import -dir /export -dry   # preview
docker compose run --rm -v /path/to/export:/export:ro server import -dir /export        # write
# safe to Ctrl+C once it reaches "writing … timer runs"; config is saved by then
```

Already have data in the dev MongoDB or Atlas? Copy it instead of re-importing:

```bash
# on the old machine
mongodump --uri "mongodb://localhost:27017" --db sfiq_dev --archive=sfiq.archive.gz --gzip
# on the VM (after copying the file into /srv/sfiq/backups)
docker compose exec -T mongo mongorestore --archive=/backups/sfiq.archive.gz --gzip --nsFrom 'sfiq_dev.*' --nsTo 'sfiq.*' --drop
docker compose restart server
```

## 5. Front door (name + HTTPS)

The desktop app defaults to `https://shopfloor.bhd-ny.com`, and browsers only keep secure cookies over https, so put a reverse proxy on the VM. Caddy is the least work:

```bash
sudo apt install -y caddy
sudo tee /etc/caddy/Caddyfile <<'CADDY'
shopfloor.bhd-ny.com {
    reverse_proxy 127.0.0.1:3000 {
        flush_interval -1    # live updates (SSE) must not be buffered
    }
}
CADDY
sudo systemctl reload caddy
```

- If the name resolves publicly and ports 80/443 reach the VM, Caddy gets a real certificate by itself.
- Internal-only name: add `tls internal` inside the block and trust Caddy's root CA on the PCs (GPO), or use a DNS-challenge certificate. Without a trusted certificate the desktop app shows a certificate error.
- Then bind the web container to localhost so only Caddy reaches it: in `/srv/sfiq/.env` put `WEB_PORT=127.0.0.1:3000`, and `docker compose up -d`.
- Firewall: allow 80/443 from the floor network only; nothing else needs to be reachable (MongoDB listens on 127.0.0.1 only).

## 6. First-run checklist

1. Sign in as an admin → **Admin → Plant settings**: time zone, Discord webhook → **Send test**.
2. **Admin → Test alerts**: send yourself email + on-screen.
3. **Admin → Andon lights**: Test each light.
4. **Admin → Sign-in & tablets**: pair each station PC (or bookmark `/kiosk/<station>`).
5. Install the desktop app on responders' PCs → tray → *Sign in for alerts*.
6. Raise a real request from a station and watch it climb its ladder.

## 7. Updates, backups, restore

```bash
# update
cd /srv/sfiq && git pull && SFIQ_VERSION=$(git describe --tags --always) docker compose up -d --build
docker image prune -f

# nightly backup at 02:15, 14 days kept, copied to the Synology share
( crontab -l 2>/dev/null; echo '15 2 * * * BACKUP_DIR=/mnt/synology/backups/sfiq /srv/sfiq/deploy/backup-mongo.sh >> /var/log/sfiq-backup.log 2>&1' ) | crontab -

# restore a backup (replaces current data)
docker compose exec -T mongo mongorestore --archive=/backups/sfiq-2026-12-17.archive.gz --gzip --drop
docker compose restart server
```

Sign-ins survive updates and restarts (they're in MongoDB). Requests raised while the server is down are not captured, so update outside production hours.

## 8. When something's wrong

| Symptom | Look at |
|---|---|
| `mongo` exits at once with code 132 | The VM's CPU has no AVX (`grep -c avx /proc/cpuinfo` prints 0). Proxmox: VM → Hardware → Processors → Type `host`, then stop/start the VM. Or `echo MONGO_TAG=4.4 >> .env` and `docker compose up -d` |
| `server` keeps restarting | `docker compose logs server` (usually a bad `.env` value or MongoDB not healthy yet) |
| Can sign in on http but not https (or the reverse) | `SECURE_COOKIES` must match `PUBLIC_URL`'s scheme |
| No emails | logs show "EMAIL DOWN"; check SMTP values; queued alerts send when it's back. Admin → Sign-in & tablets can issue a sign-in code meanwhile |
| Board doesn't update live | proxy buffering: keep `flush_interval -1` (nginx: `proxy_buffering off;`) |
| Links in emails point to the wrong place | `PUBLIC_URL`, then `docker compose up -d` |
| Is it healthy? | `docker compose ps`, or `docker compose exec server /sfiq health; echo $?` (0 = healthy) |

## Local development MongoDB (Windows)

Docker Desktop, then from the repo root:

```powershell
docker compose -f compose.dev.yml up -d
```

and in `server\.env`: `MONGO_URI=mongodb://localhost:27017`, `MONGO_DB=sfiq_dev`. Then `.\dev -Restart -Watch -Import` once. To copy what you already loaded into Atlas: `.\scripts\migrate-from-atlas.ps1 -AtlasUri "mongodb+srv://..." -Db sfiq_dev -Dev`.

---

# Alternative: systemd without Docker


Target: one Debian/Ubuntu VM (2 vCPU, 2–4 GB RAM) on the floor network. MongoDB on the same VM or your existing Mongo host.

## 1. Prereqs (once)
```bash
sudo apt install -y git rsync curl
# Go 1.26+ (https://go.dev/dl) and Node 22 (NodeSource) — versions must match server/go.mod and web/package.json
# MongoDB 7 (https://www.mongodb.com/docs/manual/administration/install-on-linux/) or point MONGO_URI at an existing server
git clone https://github.com/jlmodell/busse-shopflooriq-clone /srv/sfiq-src
```

## 2. Deploy / update
```bash
cd /srv/sfiq-src && git pull && sudo ./deploy/deploy.sh
```
First run copies `.env.example` to `/opt/sfiq/server/.env` — fill it in, then `sudo systemctl restart sfiq`:

| Key | Value |
|---|---|
| `MONGO_URI`, `MONGO_DB` | `mongodb://127.0.0.1:27017`, `sfiq` |
| `SMTP_HOST/PORT/USER/PASS` | SMTP2GO (`mail.smtp2go.com`, 2525 or 587, SMTP2GO user — not M365) |
| `SMTP_FROM` | `it@busseinc.com` |
| `ADMIN_EMAILS` | `jmodell@busseinc.com` (comma-separated) |
| `PUBLIC_URL` | the URL people open, e.g. `http://shopfloor.busse.local` (used in emails and pairing links) |
| `GOVEE_API_KEY` | the **new** (rotated) key |
| `OPS_WEBHOOK_URL` | the **new** Discord webhook |
| `SECURE_COOKIES` | `true` only once served over HTTPS |

## 3. Load Shop Floor IQ config (once, and again if you re-export)
Copy the export folder to the VM (it contains personal data — don't put it in git), then:
```bash
cd /opt/sfiq/server && sudo -u sfiq ./sfiq import -dir /path/to/export -dry   # preview
cd /opt/sfiq/server && sudo -u sfiq ./sfiq import -dir /path/to/export        # write
```
Re-importing overwrites queue/station/andon settings edited in Admin (MVP behavior).

## 4. Front door
Point DNS `shopfloor.busse.local` at the VM and proxy port 80/443 → `127.0.0.1:3000` (Caddy, nginx, or the UniFi gateway). The web app proxies `/api/v1/*` to the Go server; nothing else needs to reach port 8080. For SSE through nginx, set `proxy_buffering off;` on `/api/v1/stream`.

Caddy example (`/etc/caddy/Caddyfile`):
```
shopfloor.busse.local {
    tls internal
    reverse_proxy 127.0.0.1:3000 {
        flush_interval -1
    }
}
```

## 5. Backups
`deploy/backup-mongo.sh` → cron nightly to the Synology share (14-day retention).

## 6. Cutover checklist
- [ ] Rotate Govee key + Discord webhook (old ones were shared in chat), put new ones in `.env`
- [ ] Import, then check each queue's email recipients and timers in Admin
- [ ] Pair every station tablet from Admin → "Pair a station tablet"
- [ ] Test every light from Admin → "Test light"
- [ ] Turn off the old andons@busseinc.com email bridge so the two systems don't fight over the lights
- [ ] Run both systems in parallel for a day if possible; SFIQ paid service ends 2027-01-16
