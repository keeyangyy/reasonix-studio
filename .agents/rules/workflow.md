# 工作流

- 主分支 `main` 受保护：worktree 开发 → PR → required checks `gate`、`CodeRabbit` → squash 合并。
- 一个主题一个分支；改动记录以 commit 为准，重大取舍写 `docs/decisions/`。
- 不擅自发版；发版只能由用户明确发起。
- CI 现状：`ci.yml` 已产出 `gate`（上游测试仍在重建中）；`gate` 与 `CodeRabbit` 为 ruleset 必需检查。

## PR 流程（只审一次 CodeRabbit）

- **先 Draft，CI 先过**：创建 PR 必须用 Draft（`gh pr create --draft`）。draft 期间 CodeRabbit 不审查（全局 `Drafts` 不勾），只运行 CI 与 `pr-metadata`。
- 在 draft 中继续提交，直到 CI `gate` 通过；在此之前不要 `gh pr ready`，也不要 `@coderabbitai review`。
- `gate` 绿后执行 `gh pr ready`，CodeRabbit 自动评审一次（全局 `Incremental review` 已关闭，后续 push 不再自动重审）。
- 逐条处理这一轮意见：成立就修，不成立就回复理由，并 Resolve conversation；不要反复请求重审。
- 后续 push 只重跑 CI；最终 `gate` 绿且所有 review thread 已 resolve 后 squash 合并。

## CodeRabbit 规则

- **限流**：公开仓库约 1 次 review/小时（按仓库热度 1–10）。限流就等额度恢复，不要连续重试、反复 `@coderabbitai review` 或重开 PR；可用 `@coderabbitai reviews remaining?` 查询剩余额度。
- **用户要求跳过 CodeRabbit**：允许跳过。在 PR 描述中加 `@coderabbitai ignore`，自动评审会跳过并让 `CodeRabbit` check 以 skipped 通过；最终 CI 绿即可合并。
- **文档/发布 PR 跳过 CodeRabbit**：全局 `ignore_title_keywords` 含 `docs`、`release`，标题命中时自动跳过评审并给 skipped check；draft→ready 流程照常。

## PR 声明

PR 正文必须按模板填写声明（`pr-metadata` 独立检查，非必需但应保持通过）：

- 每个 PR 必填 `Blast-radius: local|cross-component|broad - reason`。
- 用户可见产品文件变化时填 `Documentation-impact: updated - <what>` 或 `none - <why>`。
- 缓存敏感目录变化时填 `Cache-impact: none|low|medium|high - <reason>`、`Cache-guard: <test/command>`，系统提示词敏感改动还填 `System-prompt-review: <note>`。
- 分隔符必须是 ASCII `-` 或 `:`，不要用 em dash。
