#!/usr/bin/env bash
# Remote half of the local one-click deploy. Runs on the GCE VM via sudo.
# Assumes /tmp/filebrowser-deploy was uploaded by scripts/deploy-local.sh.
set -euo pipefail

ROOT="/mnt/disks/data/filebrowser-app"
OLD_ROOT="/mnt/disks/data/filebrowser"
BIN="$ROOT/bin/filebrowser"
DB="$ROOT/filebrowser.db"
PWFILE="$ROOT/initial-password.txt"
UNIT="/etc/systemd/system/filebrowser.service"
CADDYFILE="/etc/caddy/Caddyfile"
TS="$(date +%Y%m%d%H%M%S)"

say() { printf '\n===== %s =====\n' "$1"; }

say "1/8  Stop old instances"
systemctl stop filebrowser-dev.service 2>/dev/null || true
systemctl disable filebrowser-dev.service 2>/dev/null || true
systemctl stop filebrowser.service 2>/dev/null || true

say "2/8  Prepare directories"
install -d -m 0750 -o filebrowser -g filebrowser "$ROOT/bin" "$ROOT/files"

say "3/8  Migrate user files (old files/ -> new files/)"
if [ -d "$OLD_ROOT/files" ]; then
  cp -a --no-clobber "$OLD_ROOT/files/." "$ROOT/files/" 2>/dev/null || true
fi
find "$ROOT/files" -exec chown filebrowser:filebrowser {} +
echo "migrated files:"
find "$ROOT/files" -maxdepth 2 -type f | head -20

say "4/8  Install binary"
if [ -f "$BIN" ]; then cp -f "$BIN" "$BIN.previous"; fi
install -m 0755 -o filebrowser -g filebrowser /tmp/filebrowser-deploy "$BIN"
[ "$(head -c4 "$BIN" | od -An -tx1 | tr -d ' \n')" = "7f454c46" ] || {
  echo "ERROR: uploaded file is not an ELF binary" >&2
  exit 1
}
echo "ELF OK"

say "5/8  Initialize bbolt database and admin user"
# Old database is storm format; bbolt cannot read it. Per project policy the
# old DB is kept only as a rollback point, user files are migrated above.
if [ ! -f "$DB" ]; then
  PASSWORD="$(head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 20)"
  [ -n "$PASSWORD" ] || { echo "ERROR: password generation failed" >&2; exit 1; }
  "$BIN" --database "$DB" config init >/dev/null
  "$BIN" --database "$DB" users add admin "$PASSWORD" --perm.admin >/dev/null
  printf '%s\n' "$PASSWORD" > "$PWFILE"
  echo "database created, admin password generated"
else
  echo "existing database preserved"
fi
chown filebrowser:filebrowser "$DB" "$PWFILE"
chmod 0600 "$DB" "$PWFILE"

say "6/8  Install systemd unit (port 8080)"
cat > "$UNIT" <<UNIT_EOF
[Unit]
Description=FileBrowser (local one-click deploy)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=filebrowser
Group=filebrowser
ExecStart=$BIN --root $ROOT/files --database $DB --address 127.0.0.1 --port 8080 --disableExec=true --tokenExpirationTime=2h
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT_EOF
systemctl daemon-reload
systemctl enable filebrowser.service >/dev/null
systemctl restart filebrowser.service

say "7/8  Point Caddy reverse_proxy to 8080"
cp -f "$CADDYFILE" "$CADDYFILE.bak-localdeploy-$TS"
sed -i 's#reverse_proxy 127.0.0.1:8081#reverse_proxy 127.0.0.1:8080#' "$CADDYFILE"
if ! caddy validate --config "$CADDYFILE" 2>&1 | grep -q 'Valid configuration'; then
  echo "ERROR: Caddy config invalid, rolling back" >&2
  cp -f "$CADDYFILE.bak-localdeploy-$TS" "$CADDYFILE"
  exit 1
fi
systemctl reload caddy

say "8/8  Health checks"
ok=0
for i in $(seq 1 30); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/health || true)" = "200" ]; then
    ok=1
    break
  fi
  sleep 1
done
if [ "$ok" != "1" ]; then
  echo "ERROR: health check failed; rolling back binary and Caddy" >&2
  [ -f "$BIN.previous" ] && cp -f "$BIN.previous" "$BIN"
  cp -f "$CADDYFILE.bak-localdeploy-$TS" "$CADDYFILE"
  systemctl reload caddy
  exit 1
fi

JS="$(curl -s http://127.0.0.1:8080/ | grep -o -m1 '/static/assets/[^" ]*\.js' | head -1 || true)"
printf 'health=%s page=%s js=%s\n' \
  "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/health)" \
  "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/)" \
  "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:8080$JS")"

PW="$(cat "$PWFILE")"
printf '{"username":"admin","password":"%s"}' "$PW" > /tmp/fb-login.json
curl -s -X POST http://127.0.0.1:8080/api/login \
  -H 'Content-Type: application/json' -d @/tmp/fb-login.json \
  -o /tmp/fb-login.out -w 'login=%{http_code} bytes=%{size_download}\n'

echo "INITIAL_PASSWORD=$PW"
echo "DEPLOY_OK"
