#!/usr/bin/env python3
"""Check that code changes are accompanied by documentation updates.

Runs on the set of commits about to be pushed. It reports docs that map to
changed code but were not themselves changed, so a push never ships a code
change with stale docs. It also scans active docs for known drift patterns
(deprecated kebab-case flags, references to the removed storm/v3 backend).

Usage:
    python3 scripts/check-doc-sync.py [BASE] [--strict]

    BASE      git ref to diff against (default: auto-detected upstream branch,
              e.g. origin/develop, falling back to HEAD~1)
    --strict  exit 1 when unsynced docs are found (useful in CI)

Exit codes:
    0  no gaps found (or non-strict mode)
    1  gaps found under --strict
    2  git/error problem
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

# Code path pattern -> docs that describe its user-visible behavior.
# Internal refactors (type tightening, script-setup migration, test-only edits)
# map only to CHANGELOG.md to keep the signal-to-noise ratio high.
DOC_MAP: list[tuple[str, list[str]]] = [
    (r"^cmd/root\.go$", ["docs/cli/", "docs/command-execution.md", "CHANGELOG.md"]),
    (r"^cmd/config\.go$", ["docs/cli/", "docs/authentication.md", "CHANGELOG.md"]),
    (r"^cmd/.*\.go$", ["docs/cli/", "CHANGELOG.md"]),
    (r"^runner/", ["docs/command-execution.md", "README.md", "SECURITY.md"]),
    (r"^auth/hook\.go$", ["docs/authentication.md", "docs/command-execution.md", "README.md"]),
    (r"^auth/", ["docs/authentication.md"]),
    (r"^storage/bolt/", ["docs/upgrading.md", "README.md", "CHANGELOG.md"]),
    (r"^http/auth.*\.go$|^users/", ["docs/token-revocation.md", "docs/authentication.md"]),
    (r"^http/users\.go$", ["docs/token-revocation.md"]),
    (r"^http/(http|static|preview)\.go$", ["README.md", "SECURITY.md", "docs/deployment.md"]),
    (r"^http/share\w*\.go$|^share/", ["CHANGELOG.md"]),
    (r"^settings/", ["docs/deployment.md"]),
    (r"^frontend/src/i18n/", ["CHANGELOG.md"]),
    (r"^frontend/src/", ["CHANGELOG.md"]),
    (r"^frontend/package\.json$", ["CONTRIBUTING.md", "CHANGELOG.md"]),
    (r"^(compose.*\.ya?ml|Dockerfile.*|\.env\.example)$", ["docs/deployment.md", "docs/installation.md"]),
    (r"^\.github/workflows/", ["CONTRIBUTING.md"]),
    (r"^go\.mod$|^go\.sum$", ["CHANGELOG.md", "README.md"]),
    (r"^version/", ["README.md", "docs/installation.md"]),
]

# Generated docs: produced by a tool, so never count them as a stale-doc gap.
# A code change under cmd/ merely means "regenerate", reported as a hint only.
GENERATED_DOCS = {"docs/cli/"}

# Docs whose content must stay in sync with flag names / storage backend.
ACTIVE_DOCS = [
    "README.md", "SECURITY.md", "CONTRIBUTING.md",
    "docs/README.md", "docs/authentication.md", "docs/command-execution.md",
    "docs/deployment.md", "docs/installation.md", "docs/token-revocation.md",
    "docs/troubleshooting.md", "docs/upgrading.md", "docs/customization.md",
]


def git(*args: str) -> str:
    return subprocess.check_output(["git", *args], text=True, errors="replace")


def detect_base(explicit: str | None) -> str:
    if explicit:
        return explicit
    try:
        upstream = git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}").strip()
        if upstream:
            return upstream
    except subprocess.CalledProcessError:
        pass
    return "HEAD~1"


def changed_files(base: str) -> list[str]:
    try:
        out = git("diff", "--name-only", f"{base}..HEAD")
    except subprocess.CalledProcessError:
        try:
            out = git("diff", "--name-only", "HEAD~1..HEAD")
        except subprocess.CalledProcessError:
            return []
    return sorted({line.strip() for line in out.splitlines() if line.strip()})


def deprecated_flags() -> list[str]:
    """Extract kebab-case flag aliases from cmd/root.go (the migration map)."""
    root = Path("cmd/root.go")
    if not root.exists():
        return []
    text = root.read_text(errors="replace")
    block = re.search(r"flagNamesMigrations\s*=\s*map\[string\]string\s*\{(.*?)\}", text, re.S)
    if not block:
        return []
    return re.findall(r'"([a-z][a-z0-9-]+)"\s*:', block.group(1))


def scan_drift() -> list[str]:
    """Known static drift patterns in active docs."""
    issues: list[str] = []
    flags = deprecated_flags()

    for name in ACTIVE_DOCS:
        path = Path(name)
        if not path.exists():
            continue
        text = path.read_text(errors="replace")
        for flag in flags:
            if f"--{flag}" in text:
                issues.append(f"{name}: 仍在使用已弃用的 --{flag}")
        if re.search(r"(?i)storm/v?3.{0,40}(持久化|承载|当前|使用|used for|back(s|ed)? .*storage)", text):
            issues.append(f"{name}: 可能仍把 storm/v3 描述为当前存储（已迁移到 bbolt）")
    return issues


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("base", nargs="?", help="git ref to diff against")
    parser.add_argument("--strict", action="store_true", help="exit 1 when gaps are found")
    args = parser.parse_args()

    try:
        git("rev-parse", "--is-inside-work-tree")
    except subprocess.CalledProcessError:
        print("错误：需在 git 仓库中运行", file=sys.stderr)
        return 2

    base = detect_base(args.base)
    files = changed_files(base)

    print(f"检查基准: {base}..HEAD")
    print(f"变更文件: {len(files)}")

    changed = set(files)
    unsynced: dict[str, list[str]] = {}
    generated_hints: dict[str, list[str]] = {}
    for pattern, docs in DOC_MAP:
        matched = [f for f in files if re.search(pattern, f)]
        if not matched:
            continue
        for doc in docs:
            if doc.endswith("/"):
                touched = any(f.startswith(doc) for f in changed)
            else:
                touched = doc in changed
            if touched:
                continue
            target = generated_hints if doc in GENERATED_DOCS else unsynced
            target.setdefault(doc, []).extend(matched)

    drift = scan_drift()

    if not unsynced and not drift:
        print("✅ 文档同步检查通过（手工文档无缺口）")
    else:
        if unsynced:
            print("\n⚠️  以下手工文档可能需要同步（本次未随之修改）:")
            for doc, triggers in sorted(unsynced.items()):
                print(f"  - {doc}")
                for t in sorted(set(triggers)):
                    print(f"      ← {t}")
        if drift:
            print("\n⚠️  检测到已知文档漂移:")
            for issue in drift:
                print(f"  - {issue}")

    if generated_hints:
        print("\nℹ️  代码变更涉及 CLI，若接口有任何改动请运行 `task docs:cli:generate` 重新生成:")
        for doc, triggers in sorted(generated_hints.items()):
            print(f"  - {doc} ← {', '.join(sorted(set(triggers))[:5])}"
                  + (f" 等 {len(set(triggers))} 个文件" if len(set(triggers)) > 5 else ""))

    if unsynced or drift:
        print("\n处理：更新上述手工文档后重新检查。非严格模式仅提示不阻断推送。")
        return 1 if args.strict else 0
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
