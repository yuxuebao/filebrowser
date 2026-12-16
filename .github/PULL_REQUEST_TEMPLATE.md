## Summary

- **Related issue**: Closes #[Issue number]
- **Role / Agent**: [e.g. WorkBuddy / developer name]
- **Type**:
  - [ ] Feature (feat)
  - [ ] Bug fix (fix)
  - [ ] Refactor (refactor)
  - [ ] Docs / config (docs/chore)
- **What changed**:
  - [Briefly describe which module was changed and what problem it solves]

## Verification & Testing

> Bot PRs (author type `Bot`, e.g. Dependabot) skip this section check; human PRs must fill it in. If the body is generated automatically, a maintainer or Coding Agent can fill it with `gh pr edit <PR_NUMBER> --body-file <filled template file>` and re-run the gate.

- [ ] Backend checks passed: `go vet ./...` and `go test -race ./...`
- [ ] Frontend checks passed: `pnpm run typecheck`, `pnpm run lint`, `pnpm run check:i18n`, `pnpm run test:coverage`
- [ ] Build passed: run `pnpm run build` in `frontend/`, then `go build ./...` or `task build`
- [ ] Doc sync check passed: `python3 scripts/check-doc-sync.py --strict`
- [ ] [N/A] This change does not need or cannot run the checks above locally (e.g. docs/config only, automated dependency update); justification is written below
- **Verification commands & output**:
  ```text
  [贴入关键测试通过的命令行输出摘要]
  ```

## Lessons Learned

- [ ] No notable pitfalls in this task
- [ ] Added or merged a reusable entry in `docs/lessons.md`
- [ ] Architecture decision changed; added or updated `docs/adr/`
- [ ] No architecture decision change

## Risks & Handoff

- **Impact**: [Describe affected modules, config, CLI or storage; write "None" if none]
- **Follow-ups / TODO**: [If partially completed, list the next steps and interface contracts]
- **Review focus**: [Risks, permissions or compatibility areas to check; may be left blank]
