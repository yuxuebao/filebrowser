<p align="center">
  <img src="./branding/banner.png" width="550"/>
</p>

# File Browser (maintenance fork)

[![Continuous Integration](https://github.com/yuxuebao/filebrowser/actions/workflows/ci.yaml/badge.svg)](https://github.com/yuxuebao/filebrowser/actions/workflows/ci.yaml)

This is a community-maintained fork of [File Browser](https://github.com/filebrowser/filebrowser), which was archived by its original maintainers on 2026-09-01. This fork continues development from the last upstream snapshot (`v2.63.23`, commit `e8a388f8`); version numbers continue from the `v2.63.x` series.

File Browser provides a file managing interface within a specified directory and it can be used to upload, delete, preview and edit your files. It is a **create-your-own-cloud**-kind of software: install it on a server, point it at a path, and access your files through a web interface.

## Supported versions

| Version | Status | Notes |
| ------- | ------ | ----- |
| 2.63.x (this fork) | ✅ Maintained | Bug fixes and security fixes are accepted |
| ≤ 2.63.23 (upstream) | ❌ Unsupported | Archived upstream; use this fork instead |
| < 2.0 | ❌ Unsupported | — |

Releases are tagged `v2.63.x` and built via GoReleaser from the `master` branch. See [CHANGELOG.md](CHANGELOG.md) for the release history.

## Security

Two known issue classes were inherited from upstream and remain present in this fork. They are tracked here so users can make informed deployment decisions:

- **Command execution, runner, and hooks.** The runner has a history of vulnerabilities across multiple published advisories and would need a full rewrite to be made safe. It is **disabled by default** (`--disable-exec=true`). If you re-enable it with `--disable-exec=false`, treat the ability to run commands as equivalent to shell access on the host. Upstream background: [#5199](https://github.com/filebrowser/filebrowser/issues/5199).
- **Session and JWT handling.** Sessions are self-contained JWTs rather than server-side identifiers, so they cannot be revoked: logout, password changes, and renewal leave previously issued tokens valid until they expire, and the same refresh token can be redeemed repeatedly. Assume a leaked token is valid until expiry. Upstream background: [#5216](https://github.com/filebrowser/filebrowser/issues/5216).

**Deployment guidance:**

- Keep the command runner disabled unless you fully trust every user with the Execute permission.
- Terminate TLS and (where practical) add an authentication layer at a reverse proxy; do not expose the app directly to the internet.
- Run it unprivileged, inside a container, with only the directory you intend to serve mounted into it.
- Use short JWT expiry (`--token-expiration-time`) where the workflow allows.

Security fixes for defects **other than the two classes above** are welcome. Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## Documentation

Documentation on how to install, configure, and build the project lives in [`docs`](docs) in this repository. [CONTRIBUTING.md](CONTRIBUTING.md) documents the build and development workflow.

## License

[Apache License 2.0](LICENSE) © File Browser Contributors
