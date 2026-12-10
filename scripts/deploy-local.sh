#!/usr/bin/env bash
# One-click local deploy of yuxuebao/filebrowser@develop to the GCE VM.
# Run from anywhere:  bash scripts/deploy-local.sh [ref]
# Default ref is the latest origin/develop. Uses gcloud IAP tunnel (no public SSH).
#
# All deployment logic lives in THIS file on the local machine. The remote half
# is piped to `sudo bash -s` over stdin, so no script is ever written to the VM.
set -euo pipefail

PROJECT="${GCP_PROJECT:-project-bd4896c9-df4f-4f16-bcd}"
ZONE="${GCP_ZONE:-us-west1-b}"
VM="${GCP_VM:-instance-2}"
REF="${1:-develop}"
REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD_DIR="/tmp/fb-deploy-build"
BIN="$BUILD_DIR/filebrowser"
PUB_URL="https://35.212.245.102:8443"

say() { printf '\n===== %s =====\n' "$1"; }

say "1/5  Fetch latest code from GitHub ($REF)"
git -C "$REPO_DIR" fetch origin "$REF"
git -C "$REPO_DIR" checkout "$REF"
git -C "$REPO_DIR" pull --ff-only origin "$REF"

say "2/5  Build frontend assets"
cd "$REPO_DIR/frontend"
pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store
# The local safe-delete shim blocks vite's emptyOutDir on a large dist tree.
# Move the previous build aside instead of bulk-deleting it; dist is gitignored.
if [ -d dist ] && [ -n "$(ls -A dist 2>/dev/null)" ]; then
  mv dist "/tmp/fb-dist-old-$(date +%Y%m%d%H%M%S)"
fi
mkdir -p dist
pnpm exec vite build
[ -f dist/index.html ] || { echo "ERROR: frontend build produced no dist/index.html" >&2; exit 1; }
# dist/.gitkeep is tracked; vite's emptyOutDir removes it. Restore it so the
# deploy never leaves the local working tree dirty.
[ -f dist/.gitkeep ] || : > dist/.gitkeep

say "3/5  Cross-compile linux/amd64 with embedded frontend"
cd "$REPO_DIR"
mkdir -p "$BUILD_DIR"
VERSION="$(git describe --tags --abbrev=0 --match='v*' 2>/dev/null | cut -c2- || echo dev)"
COMMIT="$(git rev-parse --short HEAD)"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath \
  -ldflags="-s -w -X github.com/filebrowser/filebrowser/v2/version.Version=${VERSION} -X github.com/filebrowser/filebrowser/v2/version.CommitSHA=${COMMIT}" \
  -o "$BIN" .
grep -aq 'public/index.html' "$BIN" || {
  echo "ERROR: frontend assets not embedded in binary" >&2
  exit 1
}
echo "built version=${VERSION} commit=${COMMIT} size=$(stat -c %s "$BIN")"

say "4/5  Upload binary over IAP (no script is copied to the VM)"
gcloud compute scp "$BIN" "$VM:/tmp/filebrowser-deploy" \
  --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap --quiet

say "5/5  Run remote deploy from stdin (stop old, migrate, start 8080, Caddy, health-check)"
gcloud compute ssh "$VM" \
  --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap --quiet \
  --command 'sudo bash -s' <<'REMOTE'
set -euo pipefail

ROOT="/mnt/disks/data/filebrowser-app"
OLD_ROOT="/mnt/disks/data/filebrowser"
BIN="$ROOT/bin/filebrowser"
DB="$ROOT/filebrowser.db"
PWFILE="$ROOT/initial-password.txt"
UNIT="/etc/systemd/system/filebrowser.service"
CADDYFILE="/etc/caddy/Caddyfile"
UPLOAD="/tmp/filebrowser-deploy"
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
install -m 0755 -o filebrowser -g filebrowser "$UPLOAD" "$BIN"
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

# Login check uses stdin: no plaintext password or JWT file is written on the VM.
PW="$(cat "$PWFILE")"
LOGIN_RESULT="$(printf '{"username":"admin","password":"%s"}' "$PW" \
  | curl -s -X POST http://127.0.0.1:8080/api/login \
      -H 'Content-Type: application/json' --data-binary @- \
      -o /dev/null -w '%{http_code} bytes=%{size_download}')"
echo "login=$LOGIN_RESULT"
echo "INITIAL_PASSWORD=$PW"

# Nothing from the local side stays on the VM.
rm -f "$UPLOAD" /tmp/deploy-vm-local.sh /tmp/fb-login.json /tmp/fb-login.out \
      /tmp/fb-login-resp.json /tmp/r1.json /tmp/r2.json /tmp/r3.json /tmp/r4.json
echo "DEPLOY_OK"
REMOTE

say "Public endpoint check"
for i in $(seq 1 10); do
  CODE="$(curl -k -s -o /dev/null -w '%{http_code}' "$PUB_URL/" || true)"
  [ "$CODE" = "200" ] && break
  sleep 2
done
echo "public GET / -> HTTP ${CODE}"

echo
echo "============================================================"
echo "FileBrowser deployed from ${REF} (${COMMIT})"
echo "URL:                   ${PUB_URL}"
echo "Initial admin password: see INITIAL_PASSWORD= line above"
echo "Password file (VM):    /mnt/disks/data/filebrowser-app/initial-password.txt"
echo "Note: password is generated once; re-running keeps the existing DB/admin."
echo "Note: no deployment script is stored on the VM."
echo "============================================================"
