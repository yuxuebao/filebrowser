# Building File Browser

This is a community-maintained fork of [File Browser](https://github.com/filebrowser/filebrowser), resumed after the upstream was archived on 2026-09-01. Bug fixes, security fixes and other improvements are welcome. Daily development happens directly on `develop`; `master` is the release snapshot. External pull requests may also target `develop` (CI keeps the `pull_request` trigger), but local maintainers and Coding Agents do not open PRs for routine work. This document describes how to build the project from source.

## Project Structure

The backend side of the application is written in [Go](https://golang.org/), while the frontend (located on a subdirectory of the same name) is written in [Vue.js](https://vuejs.org/). Due to the tight coupling required by some features, basic knowledge of both Go and Vue.js is recommended.

* Learn Go: [https://github.com/golang/go/wiki/Learn](https://github.com/golang/go/wiki/Learn)
* Learn Vue.js: [https://vuejs.org/guide/introduction.html](https://vuejs.org/guide/introduction.html)

We encourage you to use git to manage your fork. To clone the main repository, just run:

```bash
git clone https://github.com/yuxuebao/filebrowser
```

We use [Taskfile](https://taskfile.dev/) to manage the different processes (building, releasing, etc) automatically.

### Toolchain versions

CI and release builds pin the following versions; use the same ones locally to avoid drift:

| Tool | Version |
| ---- | ------- |
| Go | 1.26.x (`go.mod` requires `go 1.26.0`) |
| Node.js | 24.x |
| pnpm | as declared by `packageManager` in `frontend/package.json` |
| Task | any recent version (`go-task/setup-task@v2` in CI) |
| golangci-lint | `v2.16.0` (pinned in `.github/workflows/ci.yaml`; run by `golangci/golangci-lint-action` v9) |
| GoReleaser | `v2.20.7` (pinned in `.github/workflows/ci.yaml`; run by `goreleaser/goreleaser-action` v7) |

## Build

You can fully build the project in order to produce a binary by running:

```bash
task build
```

## Development

For development, there are a few things to have in mind.

### Frontend

We use [Node.js](https://nodejs.org/en/) on the frontend to manage the build process. Prepare the frontend environment:

```bash
# From the root of the repo, go to frontend/
cd frontend

# Install the dependencies
pnpm install
```

pnpm 10 blocks dependency build scripts by default. `frontend/package.json` declares
`pnpm.onlyBuiltDependencies` for `core-js`, `es5-ext` and `esbuild`, which are the only
packages in this tree that need them. If you add a dependency with a postinstall
script, extend that list rather than disabling pnpm's check globally.

If you just want to develop the backend, you can create a static build of the frontend:

```bash
pnpm run build
```

If you want to develop the frontend, start a development server which watches for changes:

```bash
pnpm run dev
```

Please note that you need to access File Browser's interface through the development server of the frontend.

### Backend

First prepare the backend environment by downloading all required dependencies:

```bash
go mod download
```

You can now build or run File Browser as any other Go project:

```bash
# Build
go build

# Run
go run .
```

> **Build order matters.** `frontend/assets.go` embeds `frontend/dist/*` into the
> binary. If `dist/` is empty or missing, `go build` still succeeds but every
> non-API route returns `404` because `public/index.html` was never embedded.
> Always run `pnpm run build` in `frontend/` first (or use `task build`, which
> does both steps), including in any custom CI/deploy pipeline.

### Tests and checks

Run the same checks as CI before committing and pushing:

```bash
# Backend
go vet ./...
go test --race ./...

# Frontend (from frontend/)
pnpm run typecheck
pnpm run lint
pnpm run check:i18n
pnpm run test:coverage
```

The frontend build (`pnpm run build`) chains typecheck, lint, tests and the Vite build. When editing locale files, keep all supported languages in sync — CI fails on missing or extra i18n keys.

The backend suite runs on both `ubuntu-latest` and `windows-latest`. A single runner is not enough: package tests exercise `filepath.Join`, symlink resolution, drive roots and `exec.Command` differently per platform, and several Windows-only defects were only found once the Windows leg existed. The race detector needs cgo, which the Ubuntu image provides as gcc and the Windows image as MinGW-w64 (`CGO_ENABLED=1` is set for the step). If a test passes locally and fails in CI — or the reverse — check whether the behaviour is platform-specific before assuming a flake.

### Documentation sync (required before push)

Code changes must ship with their documentation. Before pushing, run the doc-sync check and resolve every reported gap:

```bash
python3 scripts/check-doc-sync.py --strict
```

It maps changed code paths to the docs that describe their user-visible behavior and reports any doc that should have changed but didn't, plus known drift patterns (deprecated flags, stale storage references). Generated docs such as `docs/cli/` are reported as a hint only — refresh them with `task docs:cli:generate` when a CLI interface actually changes.

A `pre-push` hook under `.githooks/` (enabled via `git config core.hooksPath .githooks`) runs the check locally and prints a warning without blocking the push. CI job `Doc Sync Check` runs the strict check on pull requests and on pushes to `develop` / `master`; follow it up by running the strict check locally before every push. When you add a new code module, extend `DOC_MAP` in `scripts/check-doc-sync.py` with the docs that module affects.

## AI agent collaboration

All coding agents (WorkBuddy, Claude Code, Codex, Copilot, Cursor, ...) must read [`AGENTS.md`](AGENTS.md) and [`docs/lessons.md`](docs/lessons.md) before changing code. Shared team lessons go to `docs/lessons.md`, architecture decisions to `docs/adr/`; personal session data and local skills stay in `.workbuddy-ai/` or `.workbuddy/` and those directories are ignored as a whole — never committed.

Daily work follows the single-maintainer chatroom workflow: work directly on `develop` (optional local branch/worktree), run the checks in [Tests and checks](#tests-and-checks) plus `python3 scripts/check-doc-sync.py --strict`, then commit and push `develop`. Do not open Issues or PRs and do not create remote topic branches for routine work; external contributions and Dependabot PRs are still accepted and are covered by the `pull_request` trigger of `ci.yaml`.

- **PR gate assets removed (2026-12-24)**: `.github/workflows/agent-pr-gate.yml`, `.github/workflows/lint-pr.yaml`, `.github/PULL_REQUEST_TEMPLATE.md`, `.github/CODEOWNERS` and `docs/skills/pr-review/SKILL.md` were deleted; the branch ruleset `Agent PR gate and branch protection` (id `29590982`, PR rule + `1. Rule Gatekeeper` and CI required checks) was removed. See [`docs/adr/0004-remove-agent-pr-gate-assets.md`](docs/adr/0004-remove-agent-pr-gate-assets.md), which supersedes ADR 0001 and ADR 0003. `develop` and `master` now have no branch protection or required status checks; no force-push and no branch deletion rely on the convention in `AGENTS.md`.
- **Local gates**: backend `go vet ./...` and `go test -race ./...`; frontend `pnpm run typecheck`, `pnpm run lint`, `pnpm run check:i18n`, `pnpm run test:coverage` (plus `pnpm run build` / `task build` for the embedded frontend); documentation sync `python3 scripts/check-doc-sync.py --strict`. CI `Continuous Integration` (`ci.yaml`) runs the same jobs on every push to `develop` / `master`, on pull requests, and on `v*` tags; `Doc Sync Check` runs on pull requests and branch pushes.
- **Semantic review (optional)**: for auth/permission, storage/migration, cross-platform protocol, CI/release or larger changes, the maintainer may ask a second coding agent in the chatroom to review the pushed commit (`git show <sha>`) against `AGENTS.md`, `CONTRIBUTING.md`, `docs/lessons.md` and `docs/adr/`. There is no separate PR review skill or PR comment workflow; review conclusions are reported in the chatroom and recorded in `PROJECT_INFO`.
- **Release tag protection (kept)**: `v*` tags remain protected by the `Protect release tags` ruleset (`creation`, `update`, `deletion` on `refs/tags/v*`, admin `RepositoryRole:5` bypass) — see [`docs/adr/0002-release-tag-protection.md`](docs/adr/0002-release-tag-protection.md). The release job checks that the tagged commit is an ancestor of `origin/master` and runs in the `release` GitHub Environment (tag policy `v*`, no required reviewers since 2026-12-26: a single maintainer does not need to approve their own release). Never push a `v*` test tag — it triggers the release workflow.
- **Release secrets follow-up**: `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` and `GH_PAT` are still configured as repository-level Secrets while `release` Environment Secrets are empty. Moving them into the `release` Environment and deleting the repository-level copies remains a manual maintainer follow-up (secret values cannot be copied via API).
- **Workflow hygiene**: all repository workflows use `actions/checkout@v6` and pin every Action to a full commit SHA (with the version in a comment); upgrade actions together rather than mixing major versions, and rely on Dependabot `github-actions` weekly updates for SHA bumps.

## Documentation

Documentation lives in [`docs`](docs) as plain Markdown and is no longer built into a site. The command line reference in [`docs/cli`](docs/cli) is generated from the commands themselves:

```bash
task docs:cli:generate
```

## Release

Releases are cut from `master` by the maintainer after `develop` is verified:

```bash
# 1) ensure CI on develop is green, then fast-forward the release snapshot
git switch master && git pull --ff-only origin master
git merge --ff-only develop && git push origin master

# 2) bump version / changelog / CLI docs and create the version commit + v* tag
task release

# 3) push the release commit and tag (tag must point to a commit on origin/master)
git push origin master --follow-tags
```

`task release` runs `task docs:cli:generate` and `commit-and-tag-version`; pushing the `v*` tag triggers the CI `release` job (GoReleaser). Release tags are protected by the `Protect release tags` ruleset (see AI agent collaboration above): only the admin role can create, move or delete them, and published version tags are immutable. The release job validates that the tag commit is on `master` and runs in the `release` GitHub Environment (tag policy `v*`, no required reviewers since 2026-12-26); see `docs/adr/0002-release-tag-protection.md` and `docs/adr/0004-remove-agent-pr-gate-assets.md` for the kept hardening and the remaining secret-migration note.

Do not push throwaway `v*` tags for testing — they trigger the release workflow. There is no deployment workflow, no cloud credential and no deployment tooling in this repository: operators deploy their own instance with their own tooling. See [docs/deployment.md](docs/deployment.md) for reverse-proxy, TLS, fail2ban and self-registration guidance that applies to any host.

## Repository bootstrap

When setting up this fork in a new account, create the labels referenced by Dependabot and the issue forms. GitHub silently ignores labels that do not exist, so without this step dependency PRs and new issues lose their labels:

```bash
gh auth login                                  # needs the repo scope
bash .github/scripts/bootstrap-labels.sh        # defaults to yuxuebao/filebrowser
```

The script is idempotent and skips labels that already exist.

## Translations

The Transifex integration stopped on 2026-09-01 and translations submitted there no longer reach this repository. Locale files live in [`frontend/src/i18n`](frontend/src/i18n) and can be edited directly.

## Authentication Provider

To build a new authentication provider, you need to implement the [Auther interface](https://github.com/yuxuebao/filebrowser/blob/master/auth/auth.go), whose method will be called on the login page after the user has submitted their login data.

```go
// Auther is the authentication interface.
type Auther interface {
    // Auth is called to authenticate a request.
    Auth(r *http.Request, s *users.Storage, root string) (*users.User, error)
}
```

After implementing the interface you should:

1. Add it to [`auth` directory](https://github.com/yuxuebao/filebrowser/blob/master/auth).
2. Add it to the [configuration parser](https://github.com/yuxuebao/filebrowser/blob/master/cmd/config.go) for the CLI.
3. Add it to the [`authBackend.Get`](https://github.com/yuxuebao/filebrowser/blob/master/storage/bolt/auth.go).

If you need to add more flags, please update the function `addConfigFlags`.

