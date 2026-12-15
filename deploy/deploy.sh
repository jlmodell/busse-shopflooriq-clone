#!/usr/bin/env bash
# Build and (re)deploy on the VM. Run as root from a checkout: sudo ./deploy/deploy.sh
set -euo pipefail
SRC="$(cd "$(dirname "$0")/.." && pwd)"
DEST=/opt/sfiq

id sfiq >/dev/null 2>&1 || useradd --system --home "$DEST" --shell /usr/sbin/nologin sfiq
mkdir -p "$DEST/server" "$DEST/web"

echo "==> building Go server"
(cd "$SRC/server" && CGO_ENABLED=0 go build -trimpath -o "$DEST/server/sfiq" ./cmd/sfiq)
[ -f "$DEST/server/.env" ] || { cp "$SRC/server/.env.example" "$DEST/server/.env"; echo "!! edit $DEST/server/.env"; }
chmod 600 "$DEST/server/.env"

echo "==> building web"
rsync -a --delete --exclude node_modules --exclude .next "$SRC/web/" "$DEST/web/"
(cd "$DEST/web" && npm ci --no-audit --no-fund && npm run build)

chown -R sfiq:sfiq "$DEST"
install -m 644 "$SRC/deploy/sfiq.service" "$SRC/deploy/sfiq-web.service" /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now sfiq sfiq-web
systemctl restart sfiq sfiq-web
sleep 2
curl -fsS http://127.0.0.1:8080/healthz && echo " api ok"
curl -fsS -o /dev/null -w "web %{http_code}\n" http://127.0.0.1:3000/login
