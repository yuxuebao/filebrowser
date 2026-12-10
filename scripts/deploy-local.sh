#!/usr/bin/env bash
# One-click local deploy of yuxuebao/filebrowser@develop to the GCE VM.
# Run from anywhere:  bash scripts/deploy-local.sh [ref]
# Default ref is the latest origin/develop. Uses gcloud IAP tunnel (no public SSH).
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

say "1/6  Fetch latest code from GitHub ($REF)"
git -C "$REPO_DIR" fetch origin "$REF"
git -C "$REPO_DIR" checkout "$REF"
git -C "$REPO_DIR" pull --ff-only origin "$REF"

say "2/6  Build frontend assets"
cd "$REPO_DIR/frontend"
pnpm install --frozen-lockfile --store-dir /tmp/pnpm-store
# qaxsafe's trash shim blocks vite's emptyOutDir when dist has files; clear it first.
rm -f dist/.gitkeep 2>/dev/null || true
find dist -mindepth 1 -maxdepth 1 -exec rm -rf {} + 2>/dev/null || true
pnpm exec vite build
[ -f dist/index.html ] || { echo "ERROR: frontend build produced no dist/index.html" >&2; exit 1; }

say "3/6  Cross-compile linux/amd64 with embedded frontend"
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

say "4/6  Upload binary and deploy script over IAP"
gcloud compute scp "$BIN" "$VM:/tmp/filebrowser-deploy" \
  --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap --quiet
gcloud compute scp "$REPO_DIR/scripts/deploy-vm-local.sh" "$VM:/tmp/deploy-vm-local.sh" \
  --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap --quiet

say "5/6  Run remote deploy (stop old, migrate, start 8080, configure Caddy, health-check)"
gcloud compute ssh "$VM" \
  --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap --quiet \
  --command 'sudo bash /tmp/deploy-vm-local.sh'

say "6/6  Public endpoint check"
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
echo "============================================================"
