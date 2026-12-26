# Active-Passive High Availability

This document describes the active-passive (failover) pattern supported by File Browser's built-in readiness gate (`/ready` with `--roleFile`) and online database snapshots (`--snapshotDir`, `--snapshotInterval`, `--snapshotKeep`). It covers functional behaviour and generic deployment guidance only: host inventory, network topology, certificates, private automation scripts and drill records are deployment-specific and intentionally not kept in this repository.

## 1. Overview

1. Two or more nodes run the same File Browser version against the same data directory and the same database lineage.
2. Every node stays registered in the load-balancer backend set at all times.
3. The load balancer health-checks `GET /ready` and routes traffic only to the node that reports `active`.
4. The role is a node-local marker file read on every request, so a switch is an atomic file rename: no load-balancer change and no process restart are required.
5. File data is mirrored from the active node to the standby; metadata (the bbolt database) is transferred as consistent online snapshots, never by copying a live database file.
6. Do not start two independently initialized databases: different JWT signing keys would make sessions issued by one node invalid on the other after failover.

## 2. Endpoints and Flags

### 2.1 Endpoint Semantics

| Endpoint | Purpose | Behavior |
| --- | --- | --- |
| `GET /health` | Process liveness | Always `200 {"status":"OK"}` while the HTTP server is running |
| `GET /ready` | Load-balancer traffic gate | Depends on the local role marker file |

`/ready` behavior when `--roleFile` is set:

| Role marker content | HTTP status | Response body |
| --- | --- | --- |
| `active` (case-insensitive, surrounding whitespace ignored) | `200` | `{"status":"ready","role":"active"}` |
| `standby` | `503` | `{"status":"not_ready","role":"standby"}` |
| Missing file, unreadable file, empty or unknown value | `503` | `{"status":"not_ready","role":"unknown"}` |

When `--roleFile` is empty (default), `/ready` returns `200 {"status":"ready"}` to preserve compatibility for single-instance deployments.

### 2.2 Flags

| Flag | Default | Purpose |
| --- | --- | --- |
| `--roleFile` | empty | Path to the role marker file used by `/ready` (`active` / `standby`); empty means always ready |
| `--healthAddress` | `127.0.0.1` | Listen address for the optional plain HTTP health listener |
| `--healthPort` | empty | Port for the optional plain HTTP health listener; disabled when empty |
| `--snapshotDir` | empty | Directory for online database snapshots; disabled when empty |
| `--snapshotInterval` | `2m` | Interval between online database snapshots (must be positive) |
| `--snapshotKeep` | `30` | Number of online database snapshots to keep (must be at least 1) |

Implementation details:

- The role file is read on every request, so role changes take effect immediately without restarting File Browser.
- `/ready` responses include `Content-Type: application/json` and `Cache-Control: no-store`.
- The role marker is node-local runtime configuration: do not replicate it between nodes and do not include it in database snapshots.
- The plain HTTP health listener exposes only `GET /health` and `GET /ready`. Enable it when the load balancer's health check cannot validate TLS (for example, an HTTPS health check is rejected or the backend certificate is self-signed). Keep it on a private interface and restrict it with the host firewall.

## 3. Role Marker

```text
/etc/filebrowser/role      # content: "active\n" or "standby\n"
owner: root:filebrowser
mode: 0640
```

Role updates must be atomic: write a temporary file in the same directory and rename it over the marker.

```bash
tmp=$(mktemp /etc/filebrowser/.role.XXXXXX)
printf '%s\n' standby > "$tmp"
chown root:filebrowser "$tmp"
chmod 0640 "$tmp"
mv -f "$tmp" /etc/filebrowser/role
```

## 4. Load Balancer and Firewall Guidance

- Register both nodes in the backend set (for example, policy `LEAST_CONNECTIONS` or `ROUND_ROBIN` for an L7 load balancer, `FIVE_TUPLE` for an L4 network load balancer).
- Health check: protocol `HTTP`, URL path `/ready`, expected status `200`, targeting the plain HTTP health listener; a starting point is interval 10s, timeout 3s, retries 3.
- TLS: either terminate TLS at the load balancer or let File Browser terminate TLS itself with `--cert` / `--key` (the controlled exception to the loopback-only guidance in [deployment.md](deployment.md)). In both cases the File Browser listener and the health listener must be reachable only from the load-balancer or private network through host firewall allow-listing — never directly from the public internet.
- If the load balancer preserves client source addresses on backend connections, backend traffic can arrive with public source addresses and be dropped by a firewall that only allows the load-balancer network. Either disable source-address preservation on the backend set or explicitly allow the load balancer's source ranges on the backend ports.
- Keep the public ingress rule on the load balancer; do not open backend ports publicly on the nodes.
- The load balancer routes only to the node whose `/ready` returns `200`, so failover is performed by changing the role markers, without modifying backend membership.

## 5. File Browser Deployment

### 5.1 Directory Layout

```text
/usr/local/bin/filebrowser
/etc/filebrowser/
├── role                 # active | standby
└── tls/
    ├── fullchain.pem
    └── privkey.pem
/srv/filebrowser/
├── data/                # --root
├── db/                  # filebrowser.db
├── snapshots/           # active node online DB snapshots
├── snapshots-incoming/  # standby pull directory
├── cache/               # local preview cache, not synced
├── backups/             # independent backups, not synced
└── logs/
```

Both nodes use the same `filebrowser` system user/group, the same binary version and the same directory permissions (`0750` dirs, `0640` files).

### 5.2 systemd Unit

```ini
[Unit]
Description=File Browser
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=filebrowser
Group=filebrowser
WorkingDirectory=/srv/filebrowser
ExecStart=/usr/local/bin/filebrowser \
  --address 0.0.0.0 \
  --port 8443 \
  --cert /etc/filebrowser/tls/fullchain.pem \
  --key /etc/filebrowser/tls/privkey.pem \
  --roleFile /etc/filebrowser/role \
  --healthAddress 0.0.0.0 \
  --healthPort 8081 \
  --snapshotDir /srv/filebrowser/snapshots \
  --snapshotInterval 2m \
  --snapshotKeep 30 \
  --root /srv/filebrowser/data \
  --database /srv/filebrowser/db/filebrowser.db \
  --cacheDir /srv/filebrowser/cache \
  --disableExec=true \
  --tokenExpirationTime 2h \
  --log /srv/filebrowser/logs/filebrowser.log
Restart=on-failure
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

Both nodes run the service continuously. The standby node returns `503` from `/ready`, so load-balancer health checks mark it unhealthy and do not route traffic to it.

### 5.3 Database Initialization

1. Initialize the database on the primary node first (quick setup or `config init` + `users add`).
2. Stop File Browser on the primary node.
3. Copy the initialized database to the standby node at `/srv/filebrowser/db/filebrowser.db` with the same ownership and permissions.
4. Start both nodes and verify `settings.Key` is identical (it comes from the same database snapshot).

## 6. Data Synchronization

### 6.1 File Data (Active -> Standby)

- Mirror `/srv/filebrowser/data/` over the private network with `rsync` (for example driven by `lsyncd`).
- Bind the rsync daemon to the private interface and restrict `hosts allow` to the peer's private address. Expose the data directory writable and the snapshot directory read-only.
- Exclude `filebrowser.db`, `cache/`, `snapshots/`, `backups/`, `logs/`, `.filebrowser*` and `*.tmp`.
- Run a periodic full rsync verification to recover from missed inotify events.
- Use `--numeric-ids` and `--chmod=D750,F640`; keep `maxProcesses = 1`; only the active node runs the file sync sender.
- Do not combine `--delay-updates` with `rsyncd` `use chroot = yes` on rsync 3.5.2: concurrent rsync workers sharing the implicit partial directory can fail with `refusing unconfined partial basis`, which makes the sender exit. Keep `use chroot = yes` and avoid `--delay-updates` / parallel workers.
- Reverse the sync direction after failover (stop the sender on the old active node, start it on the new active node); never run bidirectional sync.

### 6.2 Metadata (Online Database Snapshots)

A running bbolt database cannot be copied safely with `cp` / `rsync`. With `--snapshotDir` set, File Browser writes consistent online snapshots:

- Each snapshot is written from a read-only bbolt transaction to a temporary file, `fsync`ed, `chmod 0640` and atomically renamed to `filebrowser-<UTC timestamp>.db`, alongside a `filebrowser-<UTC timestamp>.db.sha256` checksum file (standard `sha256sum -c` format).
- Snapshots are taken immediately at startup and then every `--snapshotInterval` (default `2m`); the newest `--snapshotKeep` (default `30`) snapshots are retained and older ones are pruned together with their checksum files.
- The standby node periodically pulls new snapshots from the active node over the private network, verifies them with `sha256sum -c`, and retains the latest verified N snapshots.
- On failover, stop the standby File Browser if needed, atomically replace `filebrowser.db` with the latest verified snapshot (keeping the previous database as a backup), then start the service.
- Do not let the file sync overwrite `filebrowser.db` or the snapshot directories.

### 6.3 Caching and Uploads

- `--cacheDir` stays node-local and is not synchronized.
- No external cache or database service is required for active-passive operation; incomplete uploads can be retried after failover.
- Optionally use atomic uploads (temp file + fsync + rename) to reduce half-written files during failover.

## 7. Failover Runbook

### 7.1 Planned Switch (Node A -> Node B)

1. Confirm Node A is healthy and reachable for a final sync.
2. Run a final file sync to Node B and verify the latest database snapshot on Node B.
3. Quiesce writes on Node A (set its role to `standby` first, or stop File Browser).
4. On Node B: restore the latest verified database snapshot if it is newer than the local database; confirm the TLS certificate and role file.
5. Set `/etc/filebrowser/role` to `active` on Node B (atomic rename).
6. Set `/etc/filebrowser/role` to `standby` on Node A (if it is still running).
7. Wait for load-balancer health-check convergence (typically well under a minute) and verify `/ready` through the public endpoint.
8. Reverse the sync direction: Node B becomes the sender, Node A the receiver; move the snapshot pull to Node A.
9. Verify login, user list, shares, file listing, upload and download.

### 7.2 Failure Switch (Node A Down)

1. Confirm Node A is actually down via load-balancer health status and monitoring.
2. On Node B: restore the latest verified database snapshot and set its role to `active`.
3. Verify the load balancer marks Node A unhealthy and Node B healthy; test `/ready` through the public endpoint.
4. When Node A recovers, keep its role `standby` and resync its data and database from Node B before returning it to service.

### 7.3 Rollback

Switch roles back in the same order: quiesce writes on the current active node, sync data and database, set the target node active, set the old node standby, wait for health-check convergence, and reverse the sync direction.

### 7.4 Automation

Automatic promotion, watchdog checks and scheduled switchover are deployment-specific and intentionally kept outside this repository. Any automation must preserve the invariants above: exactly one `active` node, atomic role marker updates, verified snapshots before promotion, and explicit restart plus process verification of the file-sync daemon after a switch.

## 8. Verification

### 8.1 Unit and Build Verification

- `go test ./...` and `go vet ./...`.
- Unit tests for `/ready`: unset role file, `active`, `standby`, missing file, unknown value, whitespace/case handling.
- Route test confirming `GET /ready` is registered and returns the expected status.
- Snapshot tests covering atomic write, checksum file, retention/pruning and restore compatibility.

### 8.2 Node Verification

- `systemctl status filebrowser` is active on both nodes.
- `curl -k https://127.0.0.1:8443/health` returns `200` on both nodes.
- `curl -k https://127.0.0.1:8443/ready` returns `200` on the active node and `503` on the standby node.
- `curl http://127.0.0.1:8081/ready` (health listener) shows the same split.
- The host firewall allows the service and health ports only from the load-balancer or private network, and the rules survive reboot.

### 8.3 Load Balancer Verification

- Backend health shows the active node healthy and the standby node unhealthy/offline.
- `curl -k https://<public-endpoint>/ready` returns `200` with `role: active`.

### 8.4 Failover Verification

1. Atomically switch roles: Node A `standby`, Node B `active`.
2. Wait for health-check convergence.
3. Confirm backend health flips: Node A unhealthy, Node B healthy.
4. Confirm the public endpoint still returns `200` and is served by Node B.
5. Restore roles: Node A `active`, Node B `standby`; confirm health and the public endpoint recover.

## 9. Operational Notes

- Treat an initial-password file created during setup as stale once the admin password is changed; never rely on it for later logins.
- The `lsyncd` SysV init script can report `active (exited)` after the daemon is killed externally even though no process is running. Switch and failover operations must restart it explicitly (for example `/etc/init.d/lsyncd restart`) and verify with `pgrep -x lsyncd`.
- `rsync 3.5.2` with `rsyncd` `use chroot = yes` and `--delay-updates` / multiple concurrent workers fails with `refusing unconfined partial basis`; keep `maxProcesses = 1` and drop `--delay-updates`.
- Keep independent off-node backups outside the sync path; create a pre-switch database backup on the node being restored.

## 10. Risks and Operational Notes

| Risk | Mitigation |
| --- | --- |
| Split brain (both nodes active) | Use a single operator/script for role changes; check load-balancer health before switching; never set both nodes active |
| Stale standby database | Periodic snapshot pull + SHA256 verification; final snapshot before a planned switch |
| Self-signed certificate rejected by clients | Deploy a valid certificate for the service domain on both nodes; health checks use the plain HTTP listener and are unaffected |
| Disk exhaustion | Keep business data within budget, monitor usage, keep independent backups outside the sync path |
| Resource limits | Keep both nodes lightweight, avoid extra components, limit image processors and add swap if needed |
| Both nodes in one failure domain | Host-level active-passive only; accept the outage risk of that failure domain |
| Mis-synced database file | Exclude the database and snapshots from file sync; only replace the database from verified snapshots while the service is stopped |

## 11. Status

- `/ready` role gate and online database snapshots are implemented in this repository (`http/`, `snapshot/`) and covered by tests.
- Independent off-node backups, certificate automation and monitoring/alerting are deployment-specific and not part of this repository.
