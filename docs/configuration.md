# Configuration Reference

This page lists the default values of every user-facing configuration option in
this fork and explains where each value can be set. Defaults are taken from the
flag registrations in `cmd/` (`root.go`, `config.go`, `users.go`) and the
constants in `settings/` and `http/`. The generated [CLI reference](cli/filebrowser.md)
contains the same flags in `--help` form.

> [!NOTE]
> The kebab-case spellings such as `--disable-exec` and `--token-expiration-time`
> are **deprecated aliases** kept for backward compatibility. They still work,
> but print a deprecation notice and will be removed in v3.0.0. Use the
> camelCase names below.

## How configuration is resolved

Values are resolved in this order, highest priority first:

1. Command-line flags
2. Environment variables — `FB_` + the flag name in UPPER_SNAKE_CASE
   (for example `--disableExec` → `FB_DISABLE_EXEC`,
   `--tokenExpirationTime` → `FB_TOKEN_EXPIRATION_TIME`).
   `--config` itself cannot be set through the environment.
3. Configuration file — `.filebrowser.{json,toml,yaml,yml}` searched in `./`,
   `$HOME/` and `/etc/filebrowser/`, or the path given by `--config`
4. Database values
5. Built-in defaults

Only the **runtime flags** below can be set through flags, environment
variables or the config file. Authentication, signup, permissions, branding and
other instance-wide settings live in the database and are changed with
`filebrowser config set` or the web UI. See
[Authentication](authentication.md) and [Command Execution](command-execution.md)
for the security implications of the relevant options.

## Runtime flags and defaults

### Startup, storage and logging

| Flag | Default | Meaning |
| --- | --- | --- |
| `--config`, `-c` | `""` | Config file path; auto-discovery when empty |
| `--database`, `-d` | `./filebrowser.db` | Database path (native bbolt format on `develop`) |
| `--root`, `-r` | `.` | Root prepended to relative paths |
| `--log`, `-l` | `stdout` | Log output destination |
| `--socket` | `""` | Unix socket; cannot be combined with address/port/cert/key |
| `--socketPerm` | `0666` | Unix socket permissions |
| `--address`, `-a` | `127.0.0.1` | Listen address; change explicitly or use a reverse proxy for public access |
| `--port`, `-p` | `8080` | Listen port |
| `--cert`, `-t` | `""` | TLS certificate path |
| `--key`, `-k` | `""` | TLS key path |
| `--baseURL`, `-b` | `""` | Base URL, required for sub-path deployments; `FB_BASEURL` is a deprecated env alias for `FB_BASE_URL` |

> [!IMPORTANT]
> `v2.63.25` and later (including `2.64.x`) use a native bbolt database format.
> Databases created by the archived upstream (`<= v2.63.23`) or by fork `v2.63.24`
> cannot be reused. See [Upgrading](upgrading.md).

### Command execution and file access

| Flag | Default | Effect |
| --- | --- | --- |
| `--disableExec` | `true` | Disables the command runner, hooks and hook authentication globally; stored as `server.EnableExec = false` |
| `--followExternalSymlinks` | `false` | Follow symlinks whose target is outside the user scope (unsafe) |
| `--disableThumbnails` | `false` | Thumbnails are enabled when false |
| `--disablePreviewResize` | `false` | Preview resizing is enabled when false |
| `--disableTypeDetectionByHeader` | `false` | File-type detection from headers is enabled when false |
| `--disableImageResolutionCalc` | `false` | Image resolution calculation is enabled when false |

Even though the per-user `Execute` permission defaults to `true`, the global
`--disableExec=true` switch takes precedence: command execution stays off
until the switch is explicitly set to false. Treat that as equivalent to
granting shell access on the host.

### Sessions, cache and quick setup

| Flag | Default | Meaning |
| --- | --- | --- |
| `--tokenExpirationTime` | `"2h"` | JWT lifetime; an empty value silently falls back to 2h, an unparsable value falls back to 2h with a warning. See [Token revocation](token-revocation.md) |
| `--cacheDir` | `""` | File cache directory; caching is disabled when empty |
| `--redisCacheUrl` | `""` | Redis cache URL for multi-instance deployments |
| `--imageProcessors` | `4` | Number of image processors |
| `--roleFile` | `""` | Path to a node-local role marker (`active` or `standby`) used by `GET /ready`; empty means `/ready` always returns 200. Runtime-only and never stored in the database |
| `--healthAddress` | `127.0.0.1` | Listen address for the optional plain-HTTP health listener (`/health` and `/ready`) |
| `--healthPort` | `""` | Port for the optional plain-HTTP health listener; disabled when empty. Useful for load-balancer health checks when the main listener uses TLS |
| `--snapshotDir` | `""` | Directory for periodic online database snapshots (`.db` + `.sha256`); disabled when empty |
| `--snapshotInterval` | `"2m"` | Interval between online database snapshots |
| `--snapshotKeep` | `30` | Number of newest online database snapshots to keep |
| `--noauth` | `false` | Use the noauth auther during quick setup |
| `--username` | `admin` | Username of the first user during quick setup |
| `--password` | `""` | Hashed password of the first user during quick setup |

## Database-backed settings

These are changed with `filebrowser config set` (or the web UI), not with
runtime flags.

| Setting | Default | Notes |
| --- | --- | --- |
| `auth.method` | `json` | `noauth` when quick setup ran with `--noauth`; `proxy` requires `auth.header`; `hook` requires `auth.command` and command execution enabled |
| `auth.header` / `auth.command` / `auth.logoutPage` | `""` | See [Authentication](authentication.md) |
| `signup` | `false` | Self-registration disabled |
| `hideLoginButton` | `false` (flag) / `true` (quick setup) | The flag default is false; a fresh quick-setup database writes true |
| `createUserDir` | `false` | User home directory is not created automatically |
| `minimumPasswordLength` | `12` | Applies to new passwords |
| `fileMode` / `dirMode` | `0640` / `0750` | Modes for newly created files and directories |
| `scope` / `locale` / `viewMode` | `.` / `en` / `list` | Defaults applied to new users |
| `perm.admin` | `false` | All other permissions (`execute`, `create`, `rename`, `modify`, `delete`, `share`, `download`) default to `true` |
| `redirectAfterCopyMove` | `false` (flag) / `true` (quick setup) | Redirect to the destination after copy/move |
| `singleClick` / `lockPassword` / `hideDotfiles` / `dateFormat` | `false` | UI behaviour for new users |
| `sorting.by` / `sorting.asc` | `name` / `false` | Default file listing order |
| `shell` / `commands` | `""` / none | Command runner configuration |
| `recaptcha.host` | `https://www.google.com` | `recaptcha.net` can be used where Google is unreachable |
| `recaptcha.key` / `recaptcha.secret` | `""` | ReCAPTCHA credentials |
| `branding.*` | `""` | Name, theme, color, files; `disableExternal` and `disableUsedPercentage` default to `false` |
| `tus.chunkSize` / `tus.retryCount` | `10485760` (10 MiB) / `5` | Upload settings |

## Deprecated aliases

The following old names still resolve to their camelCase counterparts until
v3.0.0: `file-mode`, `dir-mode`, `hide-login-button`, `create-user-dir`,
`minimum-password-length`, `socket-perm`, `disable-thumbnails`,
`disable-preview-resize`, `disable-exec`, `disable-type-detection-by-header`,
`img-processors`, `cache-dir`, `redis-cache-url`, `token-expiration-time`,
`baseurl`.
