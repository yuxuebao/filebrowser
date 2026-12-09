# Upgrading

This fork continues directly from the archived upstream `v2.63.23`. Upgrades are designed to be in-place: replace the binary (or image), keep your data directory, and restart. There is no separate migration command.

## Before you start

1. **Back up the database and config.** The database is a single Bolt file (by default `filebrowser.db`), plus `settings.json` if you use one:
   ```sh
   cp filebrowser.db filebrowser.db.bak
   cp settings.json settings.json.bak   # if present
   ```
   Stop the instance first, or copy while it is idle, so you get a consistent snapshot.
2. **Record your current version.** `filebrowser version` prints the running version; note it so you can roll back to the same upstream release if needed.
3. **Review [SECURITY.md](../SECURITY.md)** and the [Security section](../README.md#security) of the README, especially if you currently allow command execution or expose the app publicly.

## Upgrading from upstream v2.63.23

The on-disk Bolt schema version is **2** and is unchanged by this fork. The fork adds a per-user `tokenEpoch` field; older records that lack it are read as `0`, which is valid, so no data rewrite is required.

Binary install:

```sh
# 1. stop the old service (example with systemd)
sudo systemctl stop filebrowser

# 2. replace the binary with the fork release (see installation.md)
sudo install -m 755 filebrowser /usr/local/bin/filebrowser

# 3. start again — the same --database and --root are reused
sudo systemctl start filebrowser
```

Docker:

```sh
docker compose pull       # compose.yaml pins yuxuebao/filebrowser:v2.63.24
docker compose up -d
```

Your mounted database and config volumes are reused unchanged. After the first login, verify that settings, users, and share links are intact.

## What changes on upgrade

- **Sessions:** every issued JWT now carries a token epoch. Tokens minted by the upstream binary have no epoch and are treated as epoch `0`. Changing a password or calling `POST /api/users/{id}/revoke` bumps the epoch and invalidates all older tokens. See [token revocation](token-revocation.md).
- **Expired share links:** purge logic now removes all expired links on listing instead of skipping some or panicking.
- **Command execution:** runner, hooks, and hook authentication all honor the single `--disable-exec` switch and use an environment allowlist. If you had re-enabled exec on upstream, re-check [command execution](command-execution.md) before turning it back on.

## Compatibility matrix

| From \ To | fork v2.63.24+ | upstream ≤ v2.63.23 |
|-----------|----------------|---------------------|
| fork v2.63.24+ | ✅ in-place | ⚠️ rolling back loses token-epoch revocation; data still readable |
| upstream v2.63.23 | ✅ in-place (no data rewrite) | ✅ |

Database schema version 2 is shared. Downgrading from the fork to an upstream binary will keep files and users readable, but the new `tokenEpoch` field is ignored, so revocations performed on the fork will not be honored until you upgrade again.

## Rolling back

1. Stop the service.
2. Restore the database/config backups taken before the upgrade.
3. Reinstall the previous binary or pinned image tag.
4. Start and verify.

Because schema version did not change, a rollback is a straight file/image swap; no schema downgrade step is needed.

## Future schema changes

If a future release needs a schema change, the database `version` key (currently `2`) will be bumped and this document will gain a numbered migration procedure with its own backup/rollback notes. Until then, treat the data directory as portable between upstream `v2.63.23` and this fork.
