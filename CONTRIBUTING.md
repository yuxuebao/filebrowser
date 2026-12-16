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

A `pre-push` hook under `.githooks/` (enabled via `git config core.hooksPath .githooks`) runs the check locally and prints a warning without blocking the push. CI job `Doc Sync Check` runs the strict check on every pull request and is a required status check. When you add a new code module, extend `DOC_MAP` in `scripts/check-doc-sync.py` with the docs that module affects.

## AI agent collaboration

All coding agents (WorkBuddy, Claude Code, Codex, Copilot, Cursor, ...) must read [`AGENTS.md`](AGENTS.md) and [`docs/lessons.md`](docs/lessons.md) before changing code. Shared team lessons go to `docs/lessons.md`, architecture decisions to `docs/adr/`; personal session data and local skills stay in `.workbuddy-ai/` or `.workbuddy/` and those directories are ignored as a whole — never committed.

- PRs are gated by `.github/workflows/agent-pr-gate.yml` (deterministic only, no external LLM):
  - **English metadata (all non-draft PRs)**: PR title, every Markdown heading in the PR body, and every changed file path must be ASCII English (`[\x20-\x7E]`); non-ASCII anywhere in those fields fails the gate. Body prose, document prose and code comments may use any language. PR template and repository document headings/field names are English.
  - **Branch prefix** (`feat/`, `fix/`, `docs/`, `chore/`, `refactor/`, `test/`, `ci/`, `perf/`, `build/`) is a yellow warning only, never blocking; bot PRs (`pull_request.user.type == "Bot"`, e.g. Dependabot) skip the branch naming and handoff checks.
  - **ADR warning**: modifying, deleting or renaming an existing file under `docs/adr/` emits a warning, except a modification whose added lines annotate it as superseded (`被 ADR-NNNN 取代`); adding a new ADR or updating `docs/adr/README.md` does not warn.
  - **Handoff form**: `.github/PULL_REQUEST_TEMPLATE.md` sections (`Summary`, `Verification & Testing`, `Lessons Learned`, `Risks & Handoff`) must be present as real English Markdown headings (English aliases only) and non-empty; at least one verification checkbox must be ticked outside code fences; ticking only `[N/A]` / `N/A` / `not applicable` requires a written justification of at least `MIN_JUSTIFICATION_LENGTH` characters (default 8). Missing sections, empty sections, unticked boxes, `N/A` without justification, or a `pathRules` mismatch fail the gate.
  - **Draft PRs** skip the whole gate; marking the PR ready for review re-triggers it (`ready_for_review` is in the event types).
- `handoff-report` posts one deterministic handoff comment (hidden marker, updated in place, including switching between passed / failed), records the PR body SHA-256 prefix (12 hex) and adds the `needs:review` label when the gate passes for a human PR; the label is removed when the gate fails. After a reviewer removes the label, an `edited` event that does not change the body digest (for example a title edit) does not re-add it; a body-digest change or new push re-adds it for re-review. For fork and Bot PRs the token is read-only and the report falls back to the Actions job summary.
- **Known boundaries**: the gate is a process convention plus text validation, not an anti-abuse guarantee. Template placeholders `[...]` count as content, only the verification checkboxes are enforced, ticking `N/A` bypasses `pathRules`, and there is no base-branch check. Required CI checks cover lint/test/build/doc-sync as a safety net; reviewers still check PR content for real.
- **Required checks and admin bypass**: the `develop` and `master` branches are protected by a ruleset that requires `1. Rule Gatekeeper`, `Lint Frontend`, `Test Frontend`, `Lint Backend`, `Test (ubuntu-latest)`, `Test (windows-latest)`, `Build`, and `Doc Sync Check`. Because this fork allows the maintainer to push directly to `develop` / `master` (releases are cut from `master`), the repository admin role (`RepositoryRole:5`) has `bypass_mode: always`; the trade-off is that PRs merged by an admin are not blocked by a red check, so maintainers must still wait for green checks before merging. `Require branches to be up to date` is intentionally off to avoid invalidating every open PR on each direct push.
- **Release tag protection**: `v*` tags are protected by the `Protect release tags` ruleset (`creation`, `update`, `deletion` on `refs/tags/v*`, admin `RepositoryRole:5` bypass) — see `docs/adr/0002-release-tag-protection.md`. Non-admin writers cannot create, move or delete release tags, and published version tags cannot be repointed. The release job checks that the tagged commit is an ancestor of `origin/master` and runs in the protected `release` GitHub Environment (required reviewer, tag policy `v*`); configure `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN`, and `GH_PAT` as Environment secrets on `release` and do not duplicate them as repository-level secrets. Because bypass is role-based, a leaked admin token can still push tags. Never push a `v*` test tag — it triggers the release workflow.
- All workflows in this repository use `actions/checkout@v6` and pin every Action to a full commit SHA (with the version in a comment); upgrade every workflow together rather than mixing major versions, and rely on Dependabot `github-actions` updates for SHA bumps.
- Semantic review is done locally by WorkBuddy following [`docs/skills/pr-review/SKILL.md`](docs/skills/pr-review/SKILL.md) (copy the skill file into your local `.workbuddy/skills/pr-review/` directory to install it), posted back with `gh pr comment`; write the report to a temporary file outside the repository, then remove the label with `gh pr edit <PR_NUMBER> --remove-label needs:review`.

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

Pushing a `v*` tag publishes the release via GoReleaser. Release tags are protected by the `Protect release tags` ruleset (see AI agent collaboration above): only the admin role can create, move or delete them, and published version tags are immutable. The release job validates that the tag commit is on `master` and requires approval from the protected `release` GitHub Environment (required reviewer, tag policy `v*`); see `docs/adr/0003-english-gate-and-required-checks.md` for the remaining secret-migration note. Do not push throwaway `v*` tags for testing — they trigger the release workflow. There is no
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

The script is idempotent and skips labels that already exist. CODEOWNERS points to the repository owner `@yuxuebao`; update it if maintainership changes.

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

