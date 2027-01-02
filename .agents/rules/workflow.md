# 工作流

## 分支模型

- 单一主线 `main`，受保护；所有改动走 PR。
- 一个主题一个分支；分支前缀：`feat/`、`fix/`、`chore/`、`docs/`、`ci/`、`refactor/`。
- 改动记录以 commit 为准，重大取舍写 `docs/decisions/`。
- 不擅自发版；发版只能由用户明确发起（见 [release.md](release.md)）。
- 不再保留长期并行线；上游已停维，不再有同步线。

## 开发流程

1. `git worktree list` 现场找空闲 worktree（detached HEAD）；被占用的不碰。
2. 绑定已有或新建分支，完成开发与提交。
3. 跑本地快速预检与 [testing.md](testing.md) 的相关部分。
4. 释放 worktree（detach），更新必要的文档台账（`docs/decisions/` 等）。
5. 合并回 `main` 或等待其他会话合并；红灯不带入 main。

## 提交

- Conventional Commits：type 用英文（`feat:`、`fix:`、`chore:`、`docs:`、`test:`、`ci:`、`refactor:`），描述用中文。
- 一个提交一件事；review 反馈用 amend，避免堆 fixup 提交。
- 不提交 `tmp/`、构建产物、用户数据、密钥。
- PR 正文默认中文，英文也可（模板不写语言要求）。

## 计划

- `plan/`：本地计划，不提交 Git（默认）。
- `docs/plan/`：需要跨会话协作、共享跟踪的计划；按需创建。
- `plan/todo.md`、`docs/plan/todo.md` 按需；计划完成后及时清理，有长期价值的结论提炼到 `docs/` 对应位置。

## PR 流程

- **先 Draft，CI 先过**：创建 PR 用 `gh pr create --draft`。draft 期间不触发审查，只运行 CI 与 `pr-metadata`。
- 在 draft 中继续提交，直到 CI `gate` 通过；之后再 `gh pr ready`。
- `gh pr ready` 后：CodeRabbit 评审一次；PR-Agent 自动审查，无问题且全量覆盖时可能自动批准（`APPROVED`，仅作评审信号）。
- 之后每次 push 只触发 PR-Agent 重审（CodeRabbit 不重审）。
- **合并条件（全部满足）**：
  - `gate` 绿（唯一 required check）。
  - 所有 review thread 已 resolve（`required_review_thread_resolution`）。
  - 没有 `CHANGES_REQUESTED`。
  - ruleset 不要求 approval（`required_approving_review_count` 为 0）；只允许 squash；无 bypass。
- **审查引擎**
  - CodeRabbit：只出意见（`COMMENTED`），不开 Automatic Approvals，不参与批准；check 保留但不再是 required。
    - 可被标题/描述跳过或限流，不影响合并条件。
  - PR-Agent：自动审查引擎（`.github/workflows/pr-agent.yml`），保留自动批准作为评审信号。
    - 启用 `config.enable_auto_approval`，配套 `pr_reviewer.require_merge_recommendation`、`pr_reviewer.require_risk_assessment`。
    - 自动批准只用于同仓库 PR；fork PR 经 owner `/review` 只审查、不自动批准（外部 diff 可能含提示注入）。
    - 每次 `/review` 运行开始先撤回自己此前给的批准；无问题且全量覆盖时给当前 commit `APPROVED`，有问题不批或撤回自己的批准，从不 `REQUEST_CHANGES`。
    - `draft` 不审；同仓库 PR 每次 push 自动重审；fork PR 不自动审。
    - `APPROVED` 不是合并门槛；PR-Agent 失败、限流或未批准都不阻塞合并。
  - 人工批准不影响合并；PR 作者不能批准自己的 PR。
  - PR-Agent 不是 required check。
- **复杂度（agent 自评，流程层）**：
  - 简单：`Blast-radius: local` 且不触敏感路径 → 处理完已有 review 意见/线程后即可合并，不等 CodeRabbit。
  - 复杂：`cross-component` / `broad` / 缺失或无效，或触敏感路径 → 尽量等 CodeRabbit 审完并处理完意见后再合并。
  - CodeRabbit 被跳过或限流时：
    - 限流：按平台提示等够后评论 `@coderabbitai review` 补审一次；
    - 明确跳过（标题关键词或 `@coderabbitai ignore`）或补审仍不可用：不等待，按当前意见/线程处理并合并。
  - 有未解决线程：不能合并；是否有 `APPROVED` 不影响合并。
- **意见处理**：所有 review 意见（CodeRabbit、PR-Agent、人工）都是参考。
  - 接纳就直接改（无需额外回复）；不接纳必须回复理由并 `Resolve conversation` 留痕。
  - 不要为了变绿改坏设计或扩大 PR；未解决线程不得合并。
- **卡住自救**：不要 push 无意义提交。
  - 仓库 owner 在 PR 评论精确的 `/review` 可手动重跑 PR-Agent；也可 `gh run rerun <run-id>`。
  - fork PR 不自动审，由 owner 评论 `/review` 触发（在 base 仓库上下文运行，可拿 secrets 与写 token）；只审查、不自动批准。
  - CodeRabbit 跳过/限流按复杂度的兜底处理。
- **合并前核对（`gh` 只读）**：见下方命令。
  - `gate` 完成时为 `SUCCESS`；`rd` 不是 `CHANGES_REQUESTED`（无需 `APPROVED`）；未解决 thread 输出为空。
  - 复杂 PR 还要看 `cr`（CodeRabbit）：`success` 为已评审；`skipped` / `neutral` 按上方兜底判断。
- 文档类改动（`*.md`、`.agents/**` 等）走轻量通道；CI 分类由仓库 CI 入口判定，未知路径按代码处理。

```bash
# 合并前核对：门禁与审查状态
gh pr view <n> --json reviewDecision,statusCheckRollup \
  --jq '{rd:.reviewDecision, gate:[.statusCheckRollup[]|select(.name=="gate")|{status,conclusion}], cr:[.statusCheckRollup[]|select(.name=="CodeRabbit")|{status,conclusion}]}'
# 合并前核对：未解决 thread 数（输出为空即 0）
gh api graphql --paginate \
  -f query='query($endCursor:String){repository(owner:"<owner>",name:"<repo>"){pullRequest(number:<n>){reviewThreads(first:100,after:$endCursor){pageInfo{hasNextPage endCursor} nodes{isResolved}}}}}' \
  --jq '.data.repository.pullRequest.reviewThreads.nodes[]|select(.isResolved==false)|.isResolved'
```

**CodeRabbit 外部设置前提（2026-12-30 核对）**：

- 组织默认（Organization settings → Reviews）：Automatic review 开、Incremental review 关、Drafts 不勾、Automatic approvals 关、Review status 关。
- `ignore_title_keywords` = `docs:`、`docs(`、`release:`（只决定 CodeRabbit 是否跳过，不影响合并）。

## PR 声明

`pr-metadata` 独立检查、非必需，失败仅提示；按模板填写：

- 每个 PR：`Blast-radius: <local|cross-component|broad> - <reason>`（复杂度判据：`local` 且不触敏感路径 = 简单；其余/缺失 = 复杂）。
- 用户可见产品文件变化：`Documentation-impact: updated - <what>` 或 `none - <why>`。
- 缓存敏感目录变化：`Cache-impact: <none|low|medium|high> - <reason>`、`Cache-guard: <test/command>`。
- 系统提示词敏感改动：`System-prompt-review: <note>`。
- 分隔符必须是 ASCII `-` 或 `:`，不要用 em dash。
- 影响范围是否低估由人工审查判断，不能按文件数量自动推断。

## 分支清理

- 已合并分支删除；dependabot 分支合并后自动清理。
- 长期未合并的分支先核对 diff，确认无未吸收内容再删；worktree 同步释放。
