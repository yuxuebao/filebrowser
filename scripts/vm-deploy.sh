#!/usr/bin/env bash
# Remote deploy helper. Runs as root on the VM, invoked by .github/workflows/deploy-vm.yml
# through IAP. Replaces the develop binary atomically, restarts the service and
# rolls back automatically if the health check fails.
set -Eeuo pipefail

VERSION="${1:-unknown}"
BASE=/mnt/disks/data/fb-develop
BIN="$BASE/bin/filebrowser"
PREV="$BASE/bin/filebrowser.previous"
NEXT="$BASE/bin/filebrowser.next"
UNIT=filebrowser-dev.service
HEALTH_URL=http://127.0.0.1:8081/health

log()  { printf '[fb-deploy] %s\n' "$*"; }
fail() { printf '[fb-deploy] ERROR: %s\n' "$*" >&2; exit 1; }

for f in /tmp/filebrowser /tmp/vm-deploy.sh /tmp/filebrowser-dev.service; do
  [[ -s "$f" ]] || fail "missing upload: $f"
done

# Verify the ELF magic bytes directly: minimal VM images often lack `file`.
[[ "$(head -c 4 /tmp/filebrowser | od -An -tx1 | tr -d ' \n')" == "7f454c46" ]] \
  || fail "/tmp/filebrowser is not an ELF binary"
[[ "$(stat -c %s /tmp/filebrowser)" -gt 10000000 ]] \
  || fail "/tmp/filebrowser is too small to be a real build"

# install -d alone leaves a pre-created $BASE owned by root, which prevents the
# service user from writing its bbolt database. Normalize ownership every run.
install -d -o filebrowser -g filebrowser -m 0750 "$BASE" "$BASE/bin" "$BASE/files"
chown filebrowser:filebrowser "$BASE" "$BASE/bin" "$BASE/files"
install -m 0755 -o filebrowser -g filebrowser /tmp/filebrowser "$NEXT"

# Keep the running version as a rollback point (never touch the old instance).
if [[ -x "$BIN" ]]; then
  cp -p "$BIN" "$PREV"
  chown filebrowser:filebrowser "$PREV"
fi

rollback() {
  trap - ERR
  log "health check failed - rolling back"
  if [[ -x "$PREV" ]]; then
    cp -p "$PREV" "$BIN"
    chown filebrowser:filebrowser "$BIN"
  else
    rm -f "$BIN"
  fi
  systemctl restart "$UNIT" >/dev/null 2>&1 || true
}
trap rollback ERR

mv -f "$NEXT" "$BIN"
chown filebrowser:filebrowser "$BIN"
chmod 0755 "$BIN"

if [[ ! -f "/etc/systemd/system/$UNIT" ]]; then
  install -m 0644 /tmp/filebrowser-dev.service "/etc/systemd/system/$UNIT"
fi
systemctl daemon-reload
systemctl enable --now "$UNIT" >/dev/null
systemctl restart "$UNIT"

ok=0
for _ in $(seq 1 30); do
  if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then ok=1; break; fi
  sleep 1
done
(( ok == 1 )) || fail "health check never passed at $HEALTH_URL"

trap - ERR
log "deployed '$VERSION': $("$BIN" version | head -1)"
