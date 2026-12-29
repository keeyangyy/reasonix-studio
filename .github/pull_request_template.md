## 摘要

-

## Cause

-

## Blast radius

Blast-radius: TODO

<!--
按修改出错后的潜在影响范围判断，不按改动文件数判断：
- local：影响局部模块，不改变公共接口或共享状态
- cross-component：影响多个模块、调用方或共享接口
- broad：可能影响核心链路、持久化数据、安全边界或发布系统
必须说明受影响组件或可能后果。CI 只检查声明格式；CodeRabbit 审查等级是否合理。
-->

## Neighbouring behaviours tested

-

## Why this layer

-

## 关联 issue

<!--
修复用 `Fixes #123`（必须单独成行，GitHub 才会自动关闭）；仅关联用 `Refs #123`。
-->

## 验证

-

## 文档影响

Documentation-impact: TODO

<!--
用户可见改动二选一：
- Documentation-impact: updated - 改了什么
- Documentation-impact: none - 为什么文档仍然正确
-->

## 缓存影响

Cache-impact: TODO
Cache-guard: TODO
System-prompt-review: N/A

<!--
缓存敏感改动（以 scripts/check-cache-impact.sh 的列表为准）必须填：
- Cache-impact: none / low / medium / high - 原因
- Cache-guard: 守卫测试或命令
以下任一目录有改动时必须填写 System-prompt-review（不能填 N/A）：internal/assembly/boot、internal/contract/config、internal/contract/tool、internal/ext/plugin、internal/ext/skill、internal/runtime/agent、internal/runtime/promptrefine、internal/runtime/outputstyle、internal/session/control、internal/tools，以及 REASONIX.md、AGENTS.md、CLAUDE.md（含嵌套）。
-->

## UI 改动（仅 Studio）

<!--
触达 desktop/frontend-next/src 或网站页面时填写；否则删除本节。
-->

- 截图：修改前后，浅色/深色，宽窗与约 390px 窄窗
- 移动/隐藏/移除的条目：无 / 逐项列出

## Disclosure

- [ ] AI assistance was used for this change (optional; for transparency only)
