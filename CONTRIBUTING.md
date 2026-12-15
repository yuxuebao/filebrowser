# Building File Browser

This is a community-maintained fork of [File Browser](https://github.com/filebrowser/filebrowser), resumed after the upstream was archived on 2026-09-01. Bug fixes, security fixes and other improvements are welcome. Please target the `develop` branch with your pull requests. This document describes how to build the project from source.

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

Run the same checks as CI before opening a pull request:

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

A `pre-push` hook under `.githooks/` (enabled via `git config core.hooksPath .githooks`) runs the check automatically and prints a warning; it does not block the push. When you add a new code module, extend `DOC_MAP` in `scripts/check-doc-sync.py` with the docs that module affects.

## AI agent collaboration

All coding agents (WorkBuddy, Claude Code, Codex, Copilot, Cursor, ...) must read [`AGENTS.md`](AGENTS.md) and [`docs/lessons.md`](docs/lessons.md) before changing code. Shared team lessons go to `docs/lessons.md`, architecture decisions to `docs/adr/`; personal session memory stays in `.workbuddy/memory/` and is never committed.

- PRs are gated by `.github/workflows/agent-pr-gate.yml`:
  - branch prefix check (`feat/`, `fix/`, `docs/`, `chore/`, `refactor/`, `test/`, `ci/`, `perf/`; `dependabot/*` is exempt);
  - warning when an existing file under `docs/adr/` is modified, deleted, or renamed (adding a new ADR or updating `docs/adr/README.md` is normal and does not warn);
  - required headings in `.github/PULL_REQUEST_TEMPLATE.md` (`变更摘要`, `验证与测试结果`, `经验沉淀`, `风险提示与交接说明`) matched as actual Markdown headings, with at least one verification checkbox checked under `验证与测试结果`.
- The gate posts a deterministic handoff report as a PR comment (updated in place on later pushes). For fork PRs, where the token is read-only and commenting fails, the same report is written to the Actions job summary instead.
- Semantic review is done locally by WorkBuddy following `.workbuddy/skills/pr-review/SKILL.md`, then posted back with `gh pr comment`.

## Documentation

Documentation lives in [`docs`](docs) as plain Markdown and is no longer built into a site. The command line reference in [`docs/cli`](docs/cli) is generated from the commands themselves:

```bash
task docs:cli:generate
```

## Release

To make a release, just run:

```bash
task release
```

## Continuous deployment

Pushing a `v*` tag publishes the release via GoReleaser. There is no
deployment workflow, no cloud credential and no deployment tooling in this
repository: operators deploy their own instance with their own tooling. See
[docs/deployment.md](docs/deployment.md) for reverse-proxy, TLS, fail2ban and
self-registration guidance that applies to any host.

## Repository bootstrap

When setting up this fork in a new account, create the labels referenced by Dependabot and the issue forms. GitHub silently ignores labels that do not exist, so without this step dependency PRs and new issues lose their labels:

```bash
gh auth login                                  # needs the repo scope
bash .github/scripts/bootstrap-labels.sh        # defaults to yuxuebao/filebrowser
```

The script is idempotent and skips labels that already exist. CODEOWNERS uses the `@yuxuebao/maintainers` team — verify that team exists and has write access in **Settings → Teams** if review assignments are not happening.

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

