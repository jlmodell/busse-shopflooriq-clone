# Deploying on-prem (Docker — recommended)

Everything runs on one VM on the floor network: **MongoDB, the Go API, and the web app**, via `compose.yml`. No Atlas, no cloud database. See `docs/OFFLINE.md` for what still touches the internet.

```bash
# once: Docker Engine + compose plugin on the VM, then
git clone https://github.com/jlmodell/busse-shopflooriq-clone /srv/sfiq-src
cd /srv/sfiq-src
cp server/.env.example server/.env    # fill in SMTP, GOVEE_API_KEY, OPS_WEBHOOK_URL, ADMIN_EMAILS, PUBLIC_URL
docker compose up -d --build

# load Shop Floor IQ data (export folder copied to the VM; contains personal data, keep out of git)
docker compose run --rm -v /path/to/export:/export:ro server import -dir /export

# coming from Atlas instead? copy it over once:
./deploy/migrate-from-atlas.sh 'mongodb+srv://USER:PASS@CLUSTER.mongodb.net' sfiq

# update
git pull && docker compose up -d --build
```

- Web on port 3000 (`WEB_PORT` to change); put Caddy/nginx in front for a nice name (section 4 below).
- MongoDB data lives in the `sfiq_mongo-data` Docker volume; it's bound to `127.0.0.1:27017` only.
- Backups: `deploy/backup-mongo.sh` nightly via cron, `BACKUP_DIR=/mnt/synology/backups/sfiq`.
- `MONGO_URI` in `server/.env` is ignored by compose (it points the server at the `mongo` container).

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
