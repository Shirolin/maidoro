## Summary / 改动说明

<!-- Describe what this PR changes and why. / 简要说明本次改动的内容与原因。 -->

Closes #

## Verification / 验证情况

- [ ] `go test -count=1 ./...`
- [ ] `cd frontend && bun run build`
- [ ] UI / animation changes checked with screenshots or `node scripts/audit-transitions.mjs` / `node scripts/audit-i18n-ui.mjs` (if applicable)

## Checklist / 提交前检查

- [ ] Keeps zero-CGO and minimal dependencies (no unapproved production dependencies)
- [ ] Follows Conventional Commits (`type(scope): summary`)
- [ ] No temporary files committed outside `.tmp/`
- [ ] I agree that my contribution is licensed under **GPL-3.0-or-later** (see [LICENSE](https://github.com/Shirolin/maidoro/blob/main/LICENSE))
