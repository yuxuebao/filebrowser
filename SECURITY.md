# Security Policy

## Supported Versions

This is a community-maintained fork of the archived upstream File Browser project. Security fixes are provided for the current `2.64.x` line of this fork. Development happens on `develop`; use the latest tagged release for production. The `2.63.x` line is end of life and receives no fixes.

| Version | Supported |
| ------- | --------- |
| 2.64.1 (this fork, current release) | ✅ |
| `develop` (next 2.64.x, unreleased) | 🚧 not for production |
| 2.63.x (2.63.24, 2.63.25) | ❌ end of life, releases withdrawn |
| ≤ v2.63.23 (archived upstream) | ❌ |
| < 2.0 | ❌ |

## Known inherited issues (out of scope for new reports)

The following two classes were inherited from upstream and are documented in [README.md](README.md#security). Reports covering them will be closed as duplicates:

1. **Command execution / runner / hooks** — the runner has a long history of advisories and would need a full rewrite. It is disabled by default; enabling it is equivalent to granting shell access.
2. **Session / JWT handling** — sessions are self-contained JWTs. Since `2.63.24` a per-user token epoch allows revoking all sessions on password change or via the revoke endpoint, but individual token revocation and server-side session state are still absent. See [token revocation](docs/token-revocation.md).

If you have a concrete, novel exploit against either class that materially changes the documented risk, report it privately with a clear explanation of why it is distinct.

## Hardening on `develop`

The mitigations this fork adds to those inherited classes, in the areas the runner and the asset handler touch:

- **Command parsing.** One launcher splits every hook and runner command with a parser chosen per platform (POSIX quoting on Unix, `CommandLineToArgvW`-compatible quoting on Windows) rather than the abandoned `go-shlex`, whose backslash handling corrupted Windows paths. Both parsers are fuzz-covered, reject a command that is empty or only whitespace, and are documented in [command execution](docs/command-execution.md) so quoting mistakes are not "fixed" by loosening the parser.
- **Child environment.** Child processes inherit an allowlist (`PATH`, locale, timezone, temp directory) plus the documented hook variables; database passwords, API tokens and cloud credentials are never exported to them.
- **Upload cleanup.** When an upload is abandoned, the partial file is removed through the uploading user's scoped filesystem, so a directory swapped for a symlink during the cache TTL cannot redirect the delete outside the scope. A file that already holds every declared byte is kept, because it may have been completed by another replica.
- **Asset serving.** `/static/` is served from the build embedded in the binary, not from a filesystem path, so a crafted URL cannot traverse into the host. Responses are marked `X-Content-Type-Options: nosniff` and directory-style paths are refused.

## Before Reporting

To avoid duplicates, first check the [existing advisories](https://github.com/filebrowser/filebrowser/security/advisories) (inherited from upstream) and the open issues in this repository. Confirm:

- The issue concerns **this fork**, not an unrelated fork or the archived upstream.
- It isn't one of the two inherited classes above.

## Reporting a Vulnerability

Report privately via the [Security](https://github.com/yuxuebao/filebrowser/security) page of this repository. Please include, where possible:

- The commit the issue was found at
- A plaintext proof of concept (no binaries)
- Steps to reproduce
- Recommended remediation, if any

You should receive an acknowledgement within a few days. Confirmed defects will be fixed in a subsequent `2.64.x` release and disclosed through a GitHub security advisory on this repository.
