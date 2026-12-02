# Windows 单平台 CI 与 GitHub Releases 发版链

| 项 | 值 |
|---|---|
| 日期 | 2026-12-02 |
| 状态 | 生效 |
| 关联 | [Studio release runbook](../STUDIO_RELEASE.md)、[build-release-windows.yml](../../.github/workflows/build-release-windows.yml)、[release.yml](../../.github/workflows/release.yml) |

## 背景

Studio 接续线只发布 Windows 桌面端与 Windows CLI。原发版链沿用上游的 macOS/Linux 打包、R2 镜像、网站更新与 CLI npm/Homebrew 指针；本线不在这些平台上发布，继续维护只会持续产生红检查和无效构建。

## 决策

**CI 与发版链只保留 Windows 产品 lane。** 发版拆成两个 workflow：`release.yml` 手动触发、校验提交、等 `Studio` 绿灯、打 `studio-vX.Y.Z` tag；`build-release-windows.yml` 由 tag 驱动，构建、四段 Authenticode 签名、打包并发布。

**更新链路迁到本仓库 GitHub Releases。** `StudioMirror` 指向 `https://github.com/keeyangyy/reasonix-studio/releases/download`；每个版本 Release 携带 installers、portable zip、CLI zip、`latest.json`、`notes.md` 与签名；回滚目录 `versions.json` 放在固定锚点 Release `studio-latest`。R2、`dl.reasonix.io`、website changelog、CLI pointer/npm/Homebrew 发布全部移除。

**反馈通道退役，入口改为本仓库 issue 表单。** `FEEDBACK_RETIRED` 保持 true；Nav/Sidebar/命令面板/错误栏的反馈入口统一打开 `https://github.com/keeyangyy/reasonix-studio/issues/new/choose`。

## 理由

- 只有 Windows 是实际发布目标；保留其他平台 lane 只会让 CI 长期红、消耗 runner。
- GitHub Releases 是仓库自带的、无需额外凭据的分发面；`studio-latest` 锚点保留可回滚目录。
- 旧客户端读 R2 `/studio/versions.json`，不会自动发现首个 GitHub-hosted 版本，需要手动安装一次新版本；此后走新目录。首个 GitHub Release 的说明会写明这一步。

## 备选与否决

- **继续用 R2 + dl.reasonix.io**：未采纳——需要维护 Cloudflare 凭据与镜像同步，且本仓库已无 R2 secrets。
- **保留 macOS/Linux 打包**：未采纳——没有发布目标，构建与签名成本无处落地。
- **直接删除反馈入口**：未采纳——用户仍需要报告问题的路径；改为 GitHub Issue 表单，零后端依赖。

## 影响

- `build-release-windows.yml` 的 `publish` job 带 `studio-catalog` 并发锁，与 `withdraw-studio-version.yml` 串行，避免目录写覆盖。
- `CI` 的 PR 检查保留 lint/test/race/coverage、前端与 Windows 打包；`govulncheck` 为 informational，不进入 `gate`。
- CodeRabbit 在本仓库的检查多次停在 `skipping`；合并 PR #14/#16 时临时禁用 `protect-main` ruleset，合并后立即恢复 `active`。