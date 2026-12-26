<p align="center">
  <img src="./branding/banner.png" width="550"/>
</p>

# File Browser (maintenance fork)

[![Continuous Integration](https://github.com/yuxuebao/filebrowser/actions/workflows/ci.yaml/badge.svg)](https://github.com/yuxuebao/filebrowser/actions/workflows/ci.yaml)

This is a community-maintained fork of [File Browser](https://github.com/filebrowser/filebrowser), which was archived by its original maintainers on 2026-09-01. This fork continues development from the last upstream snapshot (`v2.63.23`, commit `e8a388f8`); the maintained release line is `2.64.x`.

**`https://github.com/yuxuebao/filebrowser` is the authoritative source for this fork.** The Go module path remains `github.com/filebrowser/filebrowser/v2` for import compatibility with existing code; it does not point to a maintained upstream repository. Please report issues here; external pull requests may target `develop`, while routine fork work is committed directly to `develop` rather than the archived upstream project.

File Browser provides a file managing interface within a specified directory and it can be used to upload, delete, preview and edit your files. It is a **create-your-own-cloud**-kind of software: install it on a server, point it at a path, and access your files through a web interface.

> [!WARNING]
>
> **Database format since `v2.63.25`:** the storage layer uses native bbolt buckets instead of the unmaintained `storm/v3` ORM. Databases written by the archived upstream (`<= v2.63.23`) or by the first fork release `v2.63.24` (both `storm/v3`) cannot be read by `v2.63.25` and later (including `2.64.x`). Upgrading requires a fresh database and re-creating users and share links; the files you serve are untouched. Read [Upgrading](docs/upgrading.md) before you update.

## Module path

The Go module path stays `github.com/filebrowser/filebrowser/v2` so existing imports and downstream builds keep working. The authoritative source, issue tracker and releases for this maintained fork are at [yuxuebao/filebrowser](https://github.com/yuxuebao/filebrowser).

## Supported versions

| Version | Status | Notes |
| ------- | ------ | ----- |
| `develop` (next 2.64.x) | 🚧 Unreleased | Active development |
| 2.64.x (this fork) | ✅ Maintained | Current release line (see [Releases](https://github.com/yuxuebao/filebrowser/releases) for the latest tag); native bbolt database format, `net/http.ServeMux` routing, hardened CSP, locale chunks loaded on demand |
| ≤ 2.63.23 (upstream) | ❌ Unsupported | Archived upstream; use this fork instead |
| 2.63.24 (first fork release) | ❌ Unsupported | Still `storm/v3`; upgrade through [Upgrading](docs/upgrading.md) |
| < 2.0 | ❌ Unsupported | — |

Releases are tagged `v2.64.x` and built via GoReleaser from the `master` branch. `master` mirrors `develop` at release time, so a tagged build is exactly what passed CI on `develop`; see [CHANGELOG.md](CHANGELOG.md) for the release history. Because this fork changed the database format, read the [upgrade notes](docs/upgrading.md) when moving from an upstream build.

## Security

Two issue classes were inherited from upstream. They cannot be fully removed without a rewrite of the authentication and execution subsystems, so they are documented here with the mitigations this fork applies:

- **Command execution, runner, hook authentication, and hooks.** The runner has a history of vulnerabilities across multiple published advisories. All command execution is **disabled by default** (`--disableExec=true`), including hook authentication; enabling it with `--disableExec=false` grants capabilities equivalent to shell access on the host. In this fork all three paths share one command launcher, use a purpose-built command parser (POSIX quoting on Unix, `CommandLineToArgvW`-compatible quoting on Windows) with fuzz coverage instead of the abandoned `go-shlex`, and pass only a small environment allowlist to child processes, so server-side secrets are not handed to hook commands. Upstream background: [#5199](https://github.com/filebrowser/filebrowser/issues/5199). See [command execution](docs/command-execution.md).
- **Session and JWT handling.** Sessions remain self-contained JWTs, but this fork adds a per-user token epoch: password changes and `POST /api/users/{id}/revoke` immediately invalidate all previously issued tokens for that user (see [token revocation](docs/token-revocation.md)). Per-token revocation is still unavailable, so a leaked token stays valid until the epoch is bumped or it expires; use a short `--tokenExpirationTime`. Upstream background: [#5216](https://github.com/filebrowser/filebrowser/issues/5216).

Additional hardening (since `v2.63.25`, included in `2.64.x`): routing moved from the archived `gorilla/mux` to the standard-library `net/http.ServeMux`, and a per-request CSP nonce now covers every `<script>` tag (blanket `script-src 'unsafe-inline'` was removed). `style-src` deliberately keeps `'unsafe-inline'` and no nonce, because a nonce there would disable it and break the inline styles applied at runtime by Vue, ace and video.js.

**Deployment guidance:**

- Keep the command runner disabled (the default) unless you fully trust every user with the Execute permission.
- Terminate TLS and (where practical) add an authentication layer at a reverse proxy; do not expose the app directly to the internet.
- Run it unprivileged, inside a container, with only the directory you intend to serve mounted into it.
- Use short JWT expiry (`--tokenExpirationTime`) where the workflow allows.

Security fixes for defects **other than the two classes above** are welcome. Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## Documentation

Documentation on how to install, configure, and build the project lives in [`docs`](docs) in this repository. [CONTRIBUTING.md](CONTRIBUTING.md) documents the build and development workflow.

## License

[Apache License 2.0](LICENSE) © File Browser Contributors
