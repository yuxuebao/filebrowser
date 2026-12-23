# Active-Passive Deployment on Oracle Cloud (OCI)

本文档描述在现有两台 Oracle Cloud VPS 上部署 File Browser 主备高可用（Active-Passive）服务的正式方案，包括本地角色健康门 `/ready`、OCI Load Balancer / Network Load Balancer 配置、数据同步、故障切换与验证流程。

## 1. Environment Inventory

### 1.1 Compute Nodes

| Item | VPS-A (Active by default) | VPS-B (Standby by default) |
| --- | --- | --- |
| Instance | `<vps-a-instance>` | `<vps-b-instance>` |
| Hostname | `<vps-a-hostname>` | `<vps-b-hostname>` |
| Public IP | `<vps-a-public-ip>` | `<vps-b-public-ip>` |
| Private IP | `<vps-a-private-ip>/24` | `<vps-b-private-ip>/24` |
| Shape | `VM.Standard.E2.1.Micro` | `VM.Standard.E2.1.Micro` |
| Region / AD | `<region>` / `<availability-domain>` | `<region>` / `<availability-domain>` |
| OS / Kernel | Ubuntu 26.04.1 LTS / `7.0.0-1017-oracle` x86_64 | Same |
| Memory / Swap | 951 MiB / 2 GiB swap | 951 MiB / 2 GiB swap |
| Root Disk | 45.5G ext4, ~40G available | 45.5G ext4, ~39G available |
| Existing listeners | `443` xray (vless), `26188` microsocks, `22` sshd | Same |
| `8443` | Free | Free |
| Firewall | iptables-nft persisted by `iptables-persistent` | Same |
| Time sync | chrony active | chrony active |

Both instances are in the same availability domain and the same subnet `<subnet-name> (<subnet-cidr>)`. This provides host-level active-passive redundancy, not cross-AD disaster recovery.

### 1.2 Existing Load Balancers

| Resource | Details |
| --- | --- |
| OCI Load Balancer | `<lb-name>`, public IP `<lb-public-ip>`, flexible 10 Mbps |
| LB existing listeners | TCP `443` -> `xray-bs`; TCP `26188` -> `socks5-bs` |
| LB existing backends | Both VPS private IPs on ports 443 / 26188 |
| OCI Network Load Balancer | `<nlb-name>`, public IP `<nlb-public-ip>`, private IP `<nlb-private-ip>` |
| NLB existing listeners | TCP `443` and TCP `26188` |
| Subnet security list | Allows `22`, `443`, ICMP, `<vcn-cidr>` all protocols, Cloudflare ranges to `26188`; after this deployment also `0.0.0.0/0` TCP `8443`; egress all allowed |

The OCI subnet default security list must be updated in two ways: add an ingress rule allowing TCP `8443` from `0.0.0.0/0` so public clients can reach the LB/NLB listeners, and keep the existing `<vcn-cidr>` all-protocols rule for LB/NLB health checks and backend traffic to VPS ports `8443` and `8081`. Host iptables must allow `8443` and `8081` from `<vcn-cidr>` before the final DROP rule; do not open `8081` publicly.

### 1.3 Certificates and Tools

- No TLS certificates exist on either VPS.
- `rsync` and `lsyncd` are not installed but are available from apt (`rsync 3.5.2`, `lsyncd 2.2.3`).
- No Docker, Nginx, Caddy, Redis, or PostgreSQL; the design intentionally avoids adding them.
- Both VPS use public-key-only SSH; `ubuntu` has passwordless sudo.

## 2. Architecture

```text
                       Client
                         |
             https://<domain>:8443
                         |
        +----------------+----------------+
        |                                 |
  OCI LB `<lb-name>`                    OCI NLB `<nlb-name>`
  <lb-public-ip>:8443                <nlb-public-ip>:8443
  listener fb-8443                  listener fb-8443
  backend set fb-bs                 backend set fb-bs
  (both VPS backends)               (both VPS backends)
        |                                 |
        +----------------+----------------+
                         |
        +----------------+----------------+
        |                                 |
  VPS-A <vps-a-private-ip>:8443  VPS-B <vps-b-private-ip>:8443
  filebrowser (role=active)      filebrowser (role=standby)
  /srv/filebrowser/...           /srv/filebrowser/...
        |                                 |
        +--- lsyncd/rsync (Active -> Standby) --->
        +--- online DB snapshot sync ------------>
```

Key design points:

1. Both VPS run filebrowser on port `8443` with TLS terminated by filebrowser itself.
2. Both VPS are registered in the LB and NLB backend sets at all times.
3. LB and NLB health checks target `GET /ready` over plain HTTP on port `8081` (internal health listener); public traffic uses HTTPS on `8443`.
4. Each VPS has a local role marker file (`/etc/filebrowser/role`):
   - `active` -> `/ready` returns `200`.
   - `standby` -> `/ready` returns `503`.
   - Missing/unknown marker -> `/ready` returns `503`.
5. The load balancers automatically route only to the node whose `/ready` returns `200`. Failover is performed by atomically changing the role markers, without modifying LB/NLB backend membership.
6. Port `443` remains dedicated to xray and port `26188` to microsocks; only `8443` is added.

## 3. Role Marker and /ready Endpoint

### 3.1 Endpoint Semantics

| Endpoint | Purpose | Behavior |
| --- | --- | --- |
| `GET /health` | Process liveness | Always `200 {"status":"OK"}` while the HTTP server is running |
| `GET /ready` | LB/NLB traffic gate | Depends on local role marker file |

`/ready` behavior when `--roleFile` is set:

| Role marker content | HTTP status | Response body |
| --- | --- | --- |
| `active` (case-insensitive, surrounding whitespace ignored) | `200` | `{"status":"ready","role":"active"}` |
| `standby` | `503` | `{"status":"not_ready","role":"standby"}` |
| Missing file, unreadable file, empty or unknown value | `503` | `{"status":"not_ready","role":"unknown"}` |

When `--roleFile` is empty (default), `/ready` returns `200 {"status":"ready"}` to preserve compatibility for single-instance deployments.

Implementation details:

- Runtime flag: `--roleFile` (environment `FB_ROLE_FILE`).
- The role file is read on every request so role changes take effect immediately without restarting filebrowser.
- Response includes `Content-Type: application/json` and `Cache-Control: no-store`.
- The role marker is node-local and must not be replicated between nodes or included in database snapshots.
- Role updates must be atomic: write a temporary file in the same directory and rename it over `/etc/filebrowser/role`.
- Because OCI Load Balancer backend health checks do not accept the `HTTPS` protocol, an optional plain-HTTP health listener is enabled with `--healthAddress 0.0.0.0 --healthPort 8081`. It exposes only `GET /health` and `GET /ready` and is restricted to `<vcn-cidr>` by host firewall. The public service listener remains HTTPS on `8443`.

### 3.2 Role File Format and Permissions

```text
/etc/filebrowser/role      # content: "active\n" or "standby\n"
owner: root:filebrowser
mode: 0640
```

Example atomic role switch:

```bash
tmp=$(mktemp /etc/filebrowser/.role.XXXXXX)
printf '%s\n' standby > "$tmp"
chown root:filebrowser "$tmp"
chmod 0640 "$tmp"
mv -f "$tmp" /etc/filebrowser/role
```

## 4. Load Balancer Configuration

### 4.1 OCI Load Balancer (`<lb-name>`)

Add without modifying existing `443` / `26188` resources:

| Item | Value |
| --- | --- |
| New listener | `fb-8443`, protocol TCP, port `8443` |
| Default backend set | `fb-bs` |
| Backend set policy | `LEAST_CONNECTIONS` or `ROUND_ROBIN` |
| Backends | `<vps-a-private-ip>:8443` and `<vps-b-private-ip>:8443` (both nodes, weight 1) |
| Health check | Protocol `HTTP`, port `8081`, URL path `/ready`, expected status `200` |
| Health check timing | interval 10s, timeout 3s, retries 3 |

### 4.2 OCI Network Load Balancer (`<nlb-name>`)

Add without modifying existing `443` / `26188` resources:

| Item | Value |
| --- | --- |
| New listener | `fb-8443`, protocol TCP, port `8443` |
| Default backend set | `fb-bs` |
| Backend set policy | `FIVE_TUPLE` (consistent with existing NLB sets) |
| Backends | `<vps-a-private-ip>:8443` and `<vps-b-private-ip>:8443` (both nodes, weight 1) |
| Health check | Protocol `HTTP`, port `8081`, URL path `/ready`, expected status `200` |
| Health check timing | interval 10s, timeout 3s, retries 3 |

The health check uses the plain HTTP listener on port `8081`, so it does not depend on backend certificate validation. The production deployment should still replace the self-signed certificate on port `8443` with a valid certificate for the service domain.

### 4.3 Host Firewall

On both VPS, add an iptables ACCEPT rule before the final DROP rule and persist it:

```bash
sudo iptables -I INPUT 1 -p tcp -s <vcn-cidr> --dport 8443 -j ACCEPT
sudo iptables -I INPUT 1 -p tcp -s <vcn-cidr> --dport 8081 -j ACCEPT
sudo iptables -I INPUT 1 -p tcp -s <vcn-cidr> --dport 873 -j ACCEPT
sudo netfilter-persistent save
```

OCI security list: add ingress TCP `8443` from `0.0.0.0/0` for the public LB/NLB listeners; leave `8081` restricted to `<vcn-cidr>`. Do not expose `8443` or `8081` to `0.0.0.0/0` on the hosts; traffic should enter through LB/NLB only. Existing `443` and `26188` rules stay untouched. The NLB backend set for File Browser must use `is_preserve_source=False` so backend traffic originates from the NLB/VCN address range and remains allowed by the host firewall.

## 5. File Browser Deployment

### 5.1 Directory Layout and User

```text
/usr/local/bin/filebrowser
/etc/filebrowser/
├── role                 # active | standby
├── tls/fullchain.pem
└── tls/privkey.pem
/srv/filebrowser/
├── data/                # --root
├── db/                  # filebrowser.db
├── snapshots/           # active node online DB snapshots
├── snapshots-incoming/  # standby pull directory
├── cache/               # local preview cache, not synced
├── backups/             # independent backups, not synced
└── logs/
```

Both nodes use the same `filebrowser` system user/group (for example UID/GID 990), the same binary version, and the same directory permissions (`0750` dirs, `0640` files).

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

Both nodes run the service continuously. The standby node returns `503` from `/ready`, so LB/NLB health checks mark it unhealthy and do not route traffic to it.

### 5.3 Database Initialization

1. Initialize the database on the primary node first (quick setup or `config init` + `users add`).
2. Stop filebrowser on the primary node.
3. Copy the initialized database to the standby node at `/srv/filebrowser/db/filebrowser.db` with the same ownership/permissions.
4. Start both nodes; verify `settings.Key` is identical because it comes from the same database snapshot.

Do not start two independently initialized databases: different JWT signing keys would make sessions issued by one node invalid on the other after failover.

## 6. Data Synchronization

### 6.1 File Data (Active -> Standby)

- Install `rsync` and `lsyncd` on both nodes.
- Both nodes run an rsync daemon bound to the private IP on port `873` with `hosts allow` restricted to the peer private IP. Modules: `data` (`/srv/filebrowser/data`, writable) and `snapshots` (`/srv/filebrowser/snapshots`, read-only).
- Primary runs `lsyncd` (`default.rsync`) to `peer::data/` over the private network to mirror `/srv/filebrowser/data/`.
- Exclude `filebrowser.db`, `cache/`, `snapshots/`, `backups/`, `logs/`, `.filebrowser*`, and `*.tmp`.
- Run a periodic full rsync verification to recover from missed inotify events.
- Use `--numeric-ids` and `--chmod=D750,F640`, and keep `maxProcesses = 1`; only one node runs `lsyncd` at a time.
- Do not combine `--delay-updates` with `rsyncd` `use chroot = yes` on rsync 3.5.2: concurrent rsync workers sharing the implicit partial directory can fail with `refusing unconfined partial basis`, which makes lsyncd exit. Keep `use chroot = yes` and avoid `--delay-updates` / parallel workers.
- Reverse the sync direction after failover (stop lsyncd on old active, start it on new active); never run bidirectional sync.

### 6.2 Metadata (Online Database Snapshots)

A running bbolt database cannot be copied safely with `cp`/`rsync`. Add an in-process online snapshot capability to filebrowser:

- Flags: `--snapshotDir`, `--snapshotInterval`, `--snapshotKeep`.
- Implementation: bbolt read-only `View` transaction + `tx.WriteTo()` to a temporary file, `fsync`, atomic rename, and SHA256 checksum file.
- Snapshot interval: 1-5 minutes (2 minutes recommended).
- Standby periodically pulls snapshots from the primary over the private network, verifies SHA256, and retains the latest N snapshots.
- On failover, stop standby filebrowser if needed, atomically replace `filebrowser.db` with the latest verified snapshot, then start the service.

### 6.3 Caching and Uploads

- `--cacheDir` stays node-local and is not synchronized.
- Redis is not required for active-passive operation; incomplete uploads can be retried after failover.
- Optionally add atomic uploads (temp file + fsync + rename) to reduce half-written files during failover.

## 7. Failover Runbook

### 7.1 Planned Switch (VPS-A -> VPS-B)

1. Confirm VPS-A is healthy and reachable for final sync.
2. Run a final file sync to VPS-B and verify the latest database snapshot on VPS-B.
3. Stop or quiesce writes on VPS-A (stop filebrowser or set its role to `standby` first).
4. On VPS-B: restore the latest verified DB snapshot if newer than local DB; confirm TLS certificate and role file.
5. Set `/etc/filebrowser/role` to `active` on VPS-B (atomic rename).
6. Set `/etc/filebrowser/role` to `standby` on VPS-A (if it is still running).
7. Wait for LB/NLB health check convergence (up to ~30s) and verify `/ready` through both LB and NLB.
8. Reverse lsyncd/rsync direction: VPS-B becomes sender, VPS-A becomes receiver.
9. Verify login, user list, shares, file listing, upload and download.

### 7.2 Failure Switch (VPS-A Down)

1. Confirm VPS-A is actually down via LB/NLB health status and monitoring.
2. On VPS-B: restore the latest verified DB snapshot, set role to `active`.
3. Verify LB/NLB mark VPS-A unhealthy and VPS-B healthy; test `/ready` via both public endpoints.
4. Isolate VPS-A when it recovers: keep its role `standby` and resync its data/DB from VPS-B before returning it to service.

### 7.3 Rollback

Switch roles back in the same order: stop writes on the current active node, sync data/DB, set the target node active, set the old node standby, wait for health check convergence, reverse sync direction.

### 7.4 Automated Watchdog and Scheduled Switch

Both nodes run `fb-ha-watchdog.timer` every 15 seconds (after a 30-second boot delay), executing `/usr/local/bin/fb-ha-agent.sh watch`:

- **Standby promotion**: a standby node promotes itself after `FB_WATCH_FAILURE_THRESHOLD=6` consecutive peer failures (`/health` or `/ready` via the private network), i.e. about 90 seconds. It restores the newest verified snapshot from `/srv/filebrowser/snapshots-incoming` and fences the peer if reachable.
- **Active node `lsyncd` guard**: checks the real process with `pgrep -x lsyncd` (not SysV `systemctl is-active`, which can falsely report `active (exited)`), and restarts `lsyncd` via `/etc/init.d/lsyncd restart` (with `rsyncd` ensured running) when the process is missing.
- **Both nodes `rsyncd` guard**: checks `systemctl is-active rsyncd` and that TCP port `873` is listening; if either is unhealthy, restarts `rsyncd` with a 60-second cooldown to avoid restart loops. systemd's `Restart=on-failure` remains the first layer for process crashes.
- **Scheduled switchover**: `fb-ha-scheduled-switch.timer` is disabled on both nodes, so there is no automatic daily switchover. Planned switches are performed manually with `fb-switchover.sh`; if the timer is re-enabled, it runs at 08:00 node-local time, only the node reporting `active` runs `fb-switchover.sh`, and a switchover marker suppresses watchdog actions during the planned switch.
- **Dual-active resolution**: if both nodes report `active`, the side with the older `/etc/filebrowser/active_since` demotes to `standby`.

## 8. Verification Plan

### 8.1 Unit and Build Verification

- `go test ./...` and `go vet ./...`.
- Unit tests for `/ready`: empty role file config, `active`, `standby`, missing file, unknown value, whitespace/case handling.
- Route test confirming `GET /ready` is registered and returns expected status.

### 8.2 Node Verification

- `systemctl status filebrowser` active on both nodes.
- `curl -k https://127.0.0.1:8443/health` returns 200 on both nodes.
- `curl -k https://127.0.0.1:8443/ready` returns 200 on VPS-A and 503 on VPS-B.
- `curl http://127.0.0.1:8081/ready` returns 200 on VPS-A and 503 on VPS-B.
- `iptables -S INPUT | grep -E '8443|8081'` shows both ACCEPT rules and survives reboot via netfilter-persistent.

### 8.3 Load Balancer Verification

- LB backend health for `fb-bs`: VPS-A healthy, VPS-B unhealthy/offline.
- NLB backend health for `fb-bs`: VPS-A healthy, VPS-B unhealthy/offline.
- `curl -k https://<lb-public-ip>:8443/ready` returns 200.
- `curl -k https://<nlb-public-ip>:8443/ready` returns 200.

### 8.4 Failover Verification

1. Atomically switch roles: VPS-A `standby`, VPS-B `active`.
2. Wait for health check convergence.
3. Confirm LB/NLB backend health flips: VPS-A unhealthy, VPS-B healthy.
4. Confirm both public endpoints still return 200 and are served by VPS-B.
5. Restore roles: VPS-A `active`, VPS-B `standby`; confirm health and public endpoints recover.

### 8.5 Full Data Failover Drill (completed 2026-12-16)

A full planned-switch drill was executed with real business changes through the public LB API:

1. **Pre-state**: VPS-A `active` / `/ready` 200, VPS-B `standby` / `/ready` 503; `lsyncd` running on VPS-A and snapshot-pull timer running on VPS-B.
2. **Business changes**: Created a temporary user and uploaded a test file through the public LB API; verified the new user could log in and read the file.
3. **Replication checks**:
   - The test file appeared on VPS-B with matching content, ownership, and permissions.
   - VPS-A generated a fresh online snapshot; VPS-B pulled it, passed `sha256sum -c`, and the snapshot contained the newly created user.
4. **A -> B switch**:
   - Set VPS-A role to `standby` (ready 503), ran a final file rsync A -> B, waited for a fresh DB snapshot, and restored it on VPS-B.
   - Started VPS-B filebrowser, promoted it to `active` (ready 200), and reversed `lsyncd` / snapshot-pull timer roles.
   - LB and NLB health checks converged to VPS-A unhealthy / VPS-B healthy; public LB and NLB `/ready` endpoints returned 200 `active`.
   - Verified login, user list, directory listing, and file download through both public LB and NLB endpoints.
   - Uploaded a new file through VPS-B after failover; it synced back to VPS-A, and VPS-A pulled the new snapshot generated by VPS-B.
5. **Rollback to VPS-A**: Repeated the same sequence in reverse; restored VPS-A from VPS-B's latest verified snapshot, promoted VPS-A, restored sync direction, and re-verified business access through LB and NLB.
6. **Cleanup**: Deleted the temporary user and test files through the API, waited for a clean snapshot, pulled and restored it on VPS-B, and verified only the original admin user remains.
7. **Final state**: VPS-A `active` / 200, VPS-B `standby` / 503; `lsyncd` active on VPS-A only; snapshot-pull timer active on VPS-B only; LB/NLB route traffic to VPS-A.

Observations from the drill:

- `/srv/filebrowser/db/initial-password.txt` no longer matched the current admin password; a temporary admin account was created for the drill and deleted afterward. Treat the initial password file as stale after the admin password is changed.
- `lsyncd`'s SysV init script can report `active (exited)` after the daemon is killed externally even though no process is running. Switch/failover operations must restart it explicitly (for example `/etc/init.d/lsyncd restart`) and verify with `pgrep -x lsyncd`.
- The HA watchdog now guards `lsyncd` with `pgrep -x lsyncd` on the active node and `rsyncd` service/port `873` on both nodes, auto-restarting them when unhealthy. `FB_WATCH_FAILURE_THRESHOLD` was raised from 3 to 6 (about 90 seconds to auto-failover).
- `rsync 3.5.2` with `rsyncd` `use chroot = yes` and `--delay-updates` / multiple concurrent rsync workers failed with `refusing unconfined partial basis`, causing `lsyncd` to exit. The lsyncd config now uses `maxProcesses = 1` and no `--delay-updates`; `use chroot = yes` is retained.
- Pre-switch database backups were created under `/srv/filebrowser/backups/` on the node being restored; keep or clean them according to the backup policy.

## 9. Risks and Operational Notes

| Risk | Mitigation |
| --- | --- |
| Split brain (both nodes active) | Use a single operator/script for role changes; check LB/NLB health before switching; never set both active |
| Stale standby database | Periodic snapshot pull + SHA256 verification; final snapshot before planned switch |
| Self-signed certificate rejected by clients | Deploy a valid domain certificate to both nodes; health checks use the plain HTTP listener and are unaffected |
| Disk exhaustion on 45G root disk | Keep business data within budget, monitor usage, independent backups outside the sync path |
| Resource limits (1 GiB RAM / 0.25 OCPU) | Keep both services lightweight, avoid extra components, limit image processors, use swap |
| Same AD / same subnet | Host-level HA only; accept regional/AD outage risk |
| Existing xray/microsocks disruption | Never modify existing listeners/backend sets or ports 443/26188; back up LB/NLB JSON before changes |
| Mis-synced database file | Exclude DB and snapshots from file sync; only replace DB from verified snapshots while service is stopped |

## 10. Implementation Phases

1. **Phase 1 (completed 2026-12-16)**: Implement `/ready` role gate with tests and documentation; build and deploy to both nodes with self-signed TLS; configure host firewall, role markers, systemd, LB and NLB with both backends; verify health gating and failover via role switch.
2. **Phase 2 (completed 2026-12-16)**: Implement in-process online DB snapshots (`--snapshotDir`, `--snapshotInterval`, `--snapshotKeep`) and snapshot pull/restore automation on the standby node.
3. **Phase 3 (in progress)**: lsyncd/rsync file synchronization is configured and verified. Full data failover drill completed 2026-12-16 (A -> B and rollback to A with user/file changes and LB/NLB business verification). Remaining: independent off-node backups, certificate automation, and monitoring/alerting.
