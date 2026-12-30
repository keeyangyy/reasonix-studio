# 工作流

- 主分支 `main` 受保护：worktree 开发 → PR → required checks `gate`、`CodeRabbit` → squash 合并。
- 一个主题一个分支；改动记录以 commit 为准，重大取舍写 `docs/decisions/`。
- 不擅自发版；发版只能由用户明确发起。
- CI 现状：`ci.yml` 已产出 `gate`（上游测试仍在重建中）；`gate` 与 `CodeRabbit` 为 ruleset 必需检查。
- 文档类改动（`*.md`、`.agents/**` 等）走轻量通道：只跑 `changes`、`docs-rules`（repolint）、`pr-metadata`、`gate` 等；分类由 `scripts/ci-changes-scope.sh` 判定，未知路径按代码处理（fail closed）。

## PR 流程（只审一次 CodeRabbit）

- **先 Draft，CI 先过**：创建 PR 必须用 Draft（`gh pr create --draft`）。draft 期间 CodeRabbit 不审查（外部设置见下），只运行 CI 与 `pr-metadata`。
- 在 draft 中继续提交，直到 CI `gate` 通过；在此之前不要 `gh pr ready`，也不要 `@coderabbitai review`。
- `gate` 绿后执行 `gh pr ready`，CodeRabbit 自动评审一次（多个 PR 可连续 ready，不要求串行；并发 ready 遇到限流时仍按限流规则逐个等够补审，不要同时向多个 PR 评论 `@coderabbitai review`）；后续 push 不再自动重审。
- 逐条处理这一轮意见：成立就修，不成立就回复理由并手动 `Resolve conversation`（不重审时 CodeRabbit 不会自动处理旧线程）；不要反复请求重审。
- 后续 push 只重跑 CI；最终 `gate` 绿且所有 review thread 已 resolve 后 squash 合并。
- **完整合并条件**：`gate` 绿 + CodeRabbit 已实际评审（或下列例外）+ 所有 review thread 已 resolve + 没有 `CHANGES_REQUESTED` 状态的 review。
  - 「已实际评审」= `CodeRabbit` check 为 `success`，或曾成功评审、后续 push 使当前 head 的 check 变为 `skipped`。
  - 例外（无需评审即可合并）：PR 描述含 `@coderabbitai ignore`；或标题命中 `ignore_title_keywords`；或用户明确授权跳过当前 PR 的 CodeRabbit 评审（含限流场景）。这些情况下 `CodeRabbit` check 为 `skipped` 也无须先前成功评审。未经授权的 `neutral` 仍不能合并。
  - 用户授权跳过的留痕：在 PR 评论里留一句 comment 说明用户已授权跳过本 PR 的 CodeRabbit 评审。
  - `CodeRabbit` check 结论：`success` = 评审完成；`skipped` = 主动跳过/命中 ignore 标题，或已评审过后的 push 跳过（`Review skipped: incremental reviews are disabled`）；`neutral`（标题 `Review rate limited`，summary 为 `Review limit reached`）= 限流未实际评审。
  - **`neutral` 不算评审通过，不能合并**；GitHub 的 required check 把 `neutral`/`skipped` 当通过，不能只看门禁颜色。
  - **合并前核对（`gh` 只读）**：
    - 门禁结论：`gh pr view <n> --json reviewDecision,statusCheckRollup --jq '{rd:.reviewDecision, cr:[.statusCheckRollup[]|select(.name=="CodeRabbit")|.conclusion]}'`
      - `rd` 不是 `CHANGES_REQUESTED`；`cr` 为 `SUCCESS` 即已实际评审；`NEUTRAL` 是限流未评审，不能合并；`SKIPPED` 按下条区分；`cr` 为空（刚转 ready 时 CodeRabbit check 约 1 分钟才出现）= 未评审，等 check 出现后再判断。
    - `SKIPPED` 含义：看是否有成功评审的痕迹：
      - 评审摘要评论：`gh pr view <n> --json comments --jq '[.comments[]|select(.author.login|startswith("coderabbitai"))|select(.body|test("Review (limit reached|skipped)")|not)]|length'` > 0
      - 或 review 记录：`gh api --paginate repos/<owner>/<repo>/pulls/<n>/reviews --jq '.[].user.login'` 含 `coderabbitai`（没有 actionable 评论时可能没有 review 记录，只发摘要评论）
      - 任一命中 → 曾成功评审后 push 跳过，可合并。
    - 都没有时看是否命中例外（标题 `ignore_title_keywords`、PR 描述 `@coderabbitai ignore`、PR 评论的授权跳过留痕），并对照限流痕迹：
      - `gh pr view <n> --json comments --jq '[.comments[]|select(.body|contains("Review limit reached"))]|length'`
      - `gh api repos/<owner>/<repo>/commits/<head>/check-runs --jq '[.check_runs[]|select(.name=="CodeRabbit")|{conclusion,title:.output.title}]'`（`Review rate limited`）
      - 有限流痕迹按限流未评审处理。
    - 未解决 thread：分页查全部 `reviewThreads`（`first:100` + `after:$endCursor`）：
      - `gh api graphql --paginate -f query='query($endCursor:String){repository(owner:"<owner>",name:"<repo>"){pullRequest(number:<n>){reviewThreads(first:100,after:$endCursor){pageInfo{hasNextPage endCursor} nodes{isResolved}}}}}'`
      - 加 `--jq '.data.repository.pullRequest.reviewThreads.nodes[]|select(.isResolved==false)|.isResolved'`：输出为空（无行）→ 0。
- 若出现 `CHANGES_REQUESTED`：thread 全部 resolve 后还需 dismiss 该 review 才能恢复 `CLEAN`；日常组织默认关闭 Automatic approvals，预期不会出现。

## CodeRabbit 规则

- **限流**：CodeRabbit 可能限流（是否限流、剩余额度和恢复时间以平台当前提示为准，不要写死数字）。
  - 被限流时按提示的等待时间等够，不要连续重试或重开 PR；可评论 `@coderabbitai reviews remaining?` 查询。
  - 等够后评论 `@coderabbitai review` 补审一次；若回复 `Already reviewed the last commit. Use @coderabbitai full review to rerun a review of the entire changeset.`，说明当前 head 已评审过，无需补审；需要整轮重审时才用 `@coderabbitai full review`。
  - **限流导致 CodeRabbit 未实际评审（check 为 `neutral`，或从未 `success`）时不允许直接合并**；继续按提示等待并补审。只有用户明确授权着急跳过时，才可不等评审合并。
- **用户要求跳过 CodeRabbit**：允许跳过。在 PR 描述中加 `@coderabbitai ignore`，自动评审会跳过，不等评审结果；最终 CI 绿且 thread 已 resolve 后合并。
- **文档/发布 PR 跳过 CodeRabbit**：标题命中 `ignore_title_keywords` 时自动跳过评审；draft→ready 流程照常。

**CodeRabbit 外部设置前提（2026-12-30 核对，改动后更新日期）**：
- 组织默认（Organization settings → Reviews）：Automatic review 开、Incremental review 关、Drafts 不勾、Automatic approvals 关、Review status 关。
- 实测（2026-12-30）：Review status 关不影响正常评审/评分/行内评论，`recent_review_status` 行和限流提示仍会出现；push 后不覆盖 summary 由 Incremental review 关（check 变 `skipped`）保证。
- `ignore_title_keywords` = `docs:`、`docs(`、`release:`（匹配 `docs: ...`、`docs(scope): ...`、`release: ...`）。
- 核对方式：CodeRabbit 组织设置页 Auto review / General；这些是仓库外状态，仓库无法校验。

## PR 声明

PR 正文建议按模板填写声明（`pr-metadata` 独立检查、非必需，失败仅提示不阻塞）：

- 每个 PR 建议填写 `Blast-radius: <local|cross-component|broad> - <reason>`。
- 用户可见产品文件变化时填 `Documentation-impact: updated - <what>` 或 `none - <why>`。
- 缓存敏感目录变化时填 `Cache-impact: none|low|medium|high - <reason>`、`Cache-guard: <test/command>`，系统提示词敏感改动还填 `System-prompt-review: <note>`。
- 分隔符必须是 ASCII `-` 或 `:`，不要用 em dash。
- 影响范围是否低估由人工审查判断（未配置自定义 path instruction），不能按文件数量自动推断。
