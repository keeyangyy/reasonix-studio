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
- **完整合并条件**：`gate` 绿 + 所有 review thread 已 resolve + 没有 `CHANGES_REQUESTED` 状态的 review + 满足按风险分级的审查门槛：
  - 术语：**主审查引擎**指当前认定的高质量把关引擎（当前为 CodeRabbit）；**其他 review 引擎**不区分来源（当前 PR-Agent 等，可替换）。
  - **审查门槛（按 `Blast-radius` 分级）**：
    - **低风险**（`Blast-radius: local`）：至少有一个 review 引擎实际评审过即可——主审查引擎实际评审通过，或任意其他 review 引擎实际评审通过（其 check 为 `success`）。主审查引擎限流（`neutral`）不阻塞。
    - **高风险**（`Blast-radius: cross-component` / `broad`，或未声明、声明无效）：必须主审查引擎（当前 CodeRabbit）实际评审通过；它限流时按下方限流规则等够时间补审，不能用其他 review 引擎顶替。
    - 没有任何 review 引擎实际评审过（全部限流、失败或未运行）：不能合并。
  - 「主审查引擎已实际评审」= `CodeRabbit` check 为 `success`，或曾成功评审、后续 push 使当前 head 的 check 变为 `skipped`。
  - 「其他 review 引擎已实际评审」= 该引擎的 check 为 `success`，且同一次运行有评审产出（汇总评论/行内评论，或运行日志里有实际审查调用，如 PR-Agent 汇总评论的运行详情 `AI 调用次数 ≥ 1`）证明它评审了当前 head。
  - 被引擎自身忽略或跳过的 `success` 不算——例如 PR-Agent 对 `[Auto]` 等忽略标题会跳过评审仍退出 0，此时 `PR-Agent Review` 虽为 `success` 也不计入。
  - 例外（无需评审即可合并）：PR 描述含 `@coderabbitai ignore`；或标题命中 `ignore_title_keywords`；或用户明确授权跳过当前 PR 的评审（含限流场景）。这些情况下 `CodeRabbit` check 为 `skipped` 也无须先前成功评审。
  - 用户授权跳过的留痕：在 PR 评论里留一句 comment 说明用户已授权跳过本 PR 的评审。
  - `CodeRabbit` check 结论：`success` = 评审完成；`skipped` = 主动跳过/命中 ignore 标题，或已评审过后的 push 跳过（`Review skipped: incremental reviews are disabled`）；`neutral`（标题 `Review rate limited`，summary 为 `Review limit reached`）= 限流未实际评审；`pending` / `cancelled` = 未出结论。
  - **`neutral` 不算评审通过**；GitHub 的 required check 把 `neutral`/`skipped` 当通过，不能只看门禁颜色。低风险 PR 可按审查门槛由任意其他 review 引擎通过顶上；高风险 PR 的 `neutral` 仍不能合并。
  - **`pending` / `cancelled` 会阻塞合并**：required check 未满足，GitHub 直接阻止合并（不论风险分级、其他引擎是否通过），须等主审查引擎给出结论再判断；check 尚未出现（刚转 ready 约 1 分钟）同样等它出现。
  - **合并前核对（`gh` 只读）**：
    - 门禁结论：`gh pr view <n> --json reviewDecision,statusCheckRollup --jq '{rd:.reviewDecision, cr:[.statusCheckRollup[]|select(.name=="CodeRabbit")|{status,conclusion}], pa:[.statusCheckRollup[]|select(.name=="PR-Agent Review")|{status,conclusion}]}'` → 判定顺序：
      - 先看 PR 描述的 `Blast-radius` 判风险：`local` 低风险；`cross-component` / `broad` / 缺失或无效为高风险。
      - `rd` 不是 `CHANGES_REQUESTED`。
      - 先看 `status`：`QUEUED` / `IN_PROGRESS` 表示还在运行（此时 `conclusion` 为空），等它完成再判断。
      - `cr.conclusion` 为 `SUCCESS` 即主审查引擎（当前 CodeRabbit）已实际评审；`SKIPPED` 按下条区分；`NEUTRAL` 表示限流未评审——高风险不能合并，低风险时需满足下面一条由其他 review 引擎顶上。
      - 其他 review 引擎顶上（低风险）：`pa.conclusion` 为 `SUCCESS` 还不够，还要按其评审产出确认它确实评审了当前 head（见上条定义；PR-Agent 的汇总评论运行详情 `AI 调用次数 ≥ 1`，被忽略跳过时没有任何产出）；没有产出按未评审处理，不能合并。
      - `conclusion` 为 `CANCELLED` 时 required check 未满足，等它重跑出结论；`cr` 为空或尚未出现（刚转 ready 约 1 分钟才出现）= 未评审，等 check 出现后再判断。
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
- **所有 review 意见（主审查引擎、其他 review 引擎、人工）都是参考，不是必须全盘接受**：
  - 可能误报、超出本 PR 范围，或把实现细节穷举进规则；先判断是否成立、是否属于本 PR 范围。
  - **接纳就直接改（不需要额外回复）**；不接纳（不成立、范围外或过度细化）**必须回复理由并 `Resolve conversation`**，留下痕迹便于回查。
  - 不要为了让它变绿而改坏设计或扩大 PR。
- 未解决的 review 线程会阻止合并：无论是主审查引擎（当前 CodeRabbit）、其他 review 引擎（当前 PR-Agent）还是人工的意见，要么修，要么回复理由并 `Resolve conversation`。

## 审查引擎规则

- **主审查引擎限流（当前 CodeRabbit 的限流处理方式，换引擎时按新引擎的补审方式）**：可能限流（是否限流、剩余额度和恢复时间以平台当前提示为准，不要写死数字）。
  - 被限流时按提示的等待时间等够，不要连续重试或重开 PR；可评论 `@coderabbitai reviews remaining?` 查询。
  - 等够后评论 `@coderabbitai review` 补审一次；若回复 `Already reviewed the last commit. Use @coderabbitai full review to rerun a review of the entire changeset.`，说明当前 head 已评审过，无需补审；需要整轮重审时才用 `@coderabbitai full review`。
  - **限流导致主审查引擎未实际评审（check 为 `neutral`，或从未 `success`）**：高风险 PR 不允许直接合并，继续按提示等待并补审；低风险 PR（`Blast-radius: local`）只要任意一个其他 review 引擎已实际评审通过且全部线程已 resolve，可按审查门槛合并。只有用户明确授权着急跳过时，才可不等评审合并。
- **用户要求跳过 CodeRabbit**：允许跳过。在 PR 描述中加 `@coderabbitai ignore`，自动评审会跳过，不等评审结果；最终 CI 绿且 thread 已 resolve 后合并。
- **文档/发布 PR 跳过 CodeRabbit**：标题命中 `ignore_title_keywords` 时自动跳过评审；draft→ready 流程照常。
- **其他 review 引擎（非 required check）**：主审查引擎（当前 CodeRabbit）之外可额外挂任意其他 review 引擎（不区分来源、可替换；当前为 PR-Agent，见 `.github/workflows/pr-agent.yml`）。
  - 触发与跳过条件按该引擎配置（当前：PR 转 Ready 后自动审查，后续每次 push 重审，Draft 不审，fork PR 与 `docs:` / `release:` 标题跳过）。
  - **有意见就处理，没意见就不管**：行内 review 线程成立就修，不成立就回复理由并 `Resolve conversation`；没有意见、未运行或失败都不要求等待或重跑。
  - 不是 required check、失败不阻塞合并；低风险 PR 有任意一个实际评审通过即可，高风险 PR 必须主审查引擎实际评审。
- **required 与 pending**：`gate` 与主审查引擎的 check（当前 `CodeRabbit`）是 ruleset required；`neutral`/`skipped` 被 GitHub 当通过，`pending`/`cancelled` 会阻塞合并（低风险也不例外）；`CodeRabbit` check 为 `neutral`（限流未评审）时高风险不能合并，低风险按审查门槛可由任意其他 review 引擎顶上。

**CodeRabbit 外部设置前提（2026-12-30 核对，改动后更新日期）**：
- 组织默认（Organization settings → Reviews）：Automatic review 开、Incremental review 关、Drafts 不勾、Automatic approvals 关、Review status 关。
- 实测（2026-12-30）：Review status 关不影响正常评审/评分/行内评论，`recent_review_status` 行和限流提示仍会出现；push 后不覆盖 summary 由 Incremental review 关（check 变 `skipped`）保证。
- `ignore_title_keywords` = `docs:`、`docs(`、`release:`（匹配 `docs: ...`、`docs(scope): ...`、`release: ...`）。
- 核对方式：CodeRabbit 组织设置页 Auto review / General；这些是仓库外状态，仓库无法校验。

## PR 声明

PR 正文按模板填写声明（`pr-metadata` 独立检查、非必需，失败仅提示不阻塞）：

- 每个 PR 必须填写 `Blast-radius: <local|cross-component|broad> - <reason>`（决定审查门槛：`local` 低风险，`cross-component` / `broad` 高风险；缺失或无效按高风险处理）。
- 用户可见产品文件变化时填 `Documentation-impact: updated - <what>` 或 `none - <why>`。
- 缓存敏感目录变化时填 `Cache-impact: none|low|medium|high - <reason>`、`Cache-guard: <test/command>`，系统提示词敏感改动还填 `System-prompt-review: <note>`。
- 分隔符必须是 ASCII `-` 或 `:`，不要用 em dash。
- 影响范围是否低估由人工审查判断（未配置自定义 path instruction），不能按文件数量自动推断。
