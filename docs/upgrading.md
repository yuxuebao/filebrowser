# Upgrading

This fork continues directly from the archived upstream `v2.63.23`.

> **Database format change (this release):** the storage backend now uses a native bbolt layout (`config`, `users`, `shares` buckets with JSON values) instead of the storm/v3 object mapping. The on-disk format is **not** compatible with databases written by upstream or earlier fork builds. There is no in-place data migration: a fresh database must be initialized and users/share links recreated. See [Upgrading from storm-based builds](#upgrading-from-storm-based-builds) below.

## Before you start

1. **Back up the database and config.** The database is a single Bolt file (by default `filebrowser.db`), plus `settings.json` if you use one:
   ```sh
   cp filebrowser.db filebrowser.db.bak
   cp settings.json settings.json.bak   # if present
   ```
   Stop the instance first, or copy while it is idle, so you get a consistent snapshot.
2. **Record your current version.** `filebrowser version` prints the running version; note it so you can identify the exact previous build.
3. **Review [SECURITY.md](../SECURITY.md)** and the [Security section](../README.md#security) of the README, especially if you currently allow command execution or expose the app publicly.

## Upgrading from 2.63.25 to 2.64.1

`2.64.1` keeps the native bbolt layout introduced in `2.63.25`, so this is an
in-place upgrade: stop the service, replace the binary (or the image tag), start
it again. Settings, users and share links carry over unchanged.

The `2.63.x` releases (`2.63.24`, `2.63.25`) have been withdrawn and are no
longer maintained, so `2.64.1` is the supported target for every older build.

## Upgrading from storm-based builds (upstream ≤ v2.63.23, or earlier fork builds)

The fork no longer reads the storm/v3 object layout. Upgrading requires a fresh database:

```sh
# 1. stop the old service (example with systemd)
sudo systemctl stop filebrowser

# 2. move the old database aside (keep it as a backup, do not delete it)
mv filebrowser.db filebrowser.db.storm-backup

# 3. replace the binary with the fork release (see installation.md)
sudo install -m 755 filebrowser /usr/local/bin/filebrowser

# 4. initialize a fresh database with the native bbolt layout
filebrowser config init --database filebrowser.db

# 5. re-add users and share links, then start again
sudo systemctl start filebrowser
```

Docker (volumes):

```sh
docker compose down
# remove or rename the old database volume, then recreate it
docker compose up -d
```

After the first login, re-create your users and share links. File paths themselves are untouched — only the metadata database changes.

## What changes on upgrade

- **Storage format:** native bbolt buckets with JSON values; `storm/v3` is no longer a dependency. Admin IDs auto-increment and are never recycled; usernames stay unique across all users.
- **Sessions:** every issued JWT carries a token epoch. Changing a password or calling `POST /api/users/{id}/revoke` bumps the epoch and invalidates all older tokens. See [token revocation](token-revocation.md).
- **Expired share links:** purge logic removes all expired links on listing instead of skipping some or panicking.
- **Command execution:** runner, hooks, and hook authentication all honor the single `--disableExec` switch and use an environment allowlist. If you had re-enabled exec on upstream, re-check [command execution](command-execution.md) before turning it back on.

## Compatibility matrix

| From \ To | 2.64.x (native bbolt) | 2.63.25 (native bbolt) | upstream ≤ v2.63.23 / 2.63.24 (storm) |
|-----------|------------------------|-------------------------|-----------------------------------------|
| 2.64.x (native bbolt) | ✅ in-place | ⚠️ rollback only | ❌ old binaries cannot read the new format |
| 2.63.25 (native bbolt) | ✅ in-place | ✅ in-place | ❌ |
| upstream ≤ v2.63.23 / 2.63.24 (storm) | ⚠️ fresh database + re-create users/shares | ⚠️ fresh database | ✅ in-place |

Database schema version is `2` in both layouts, but the key/value encoding differs. Files on disk are portable; the metadata database is not.

## Rolling back

1. Stop the service.
2. Restore the storm-format `filebrowser.db` backup taken before the upgrade.
3. Reinstall the previous binary or pinned image tag.
4. Start and verify settings, users, and share links.

A rollback is a file/image swap plus restoring the old database; no schema downgrade step is needed.

## Future schema changes

If a future release needs another schema change, this document will gain a numbered migration procedure. Routine changes that preserve the bbolt layout remain in-place upgrades.
