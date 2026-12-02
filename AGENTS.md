# Reasonix Studio

本仓库是 Reasonix 2.x 的接续线：以上游最终版 v2.61.0 为基线继续独立开发（Electron 桌面，版本号沿用上游序列）。上游已归档，本仓库不是官方发行版。

## 定位

- 只发 Windows 桌面端，以 Windows 为主要开发平台。
- 继承上游 2.x 的 Electron 桌面与既有功能，在此基础上新增与修复。
- 与 [Reasonix Wails](https://github.com/keeyangyy/reasonix-wails) 是两条独立接续线：本仓库功能全面，Wails 线是轻量单 exe。

## 开工顺序

1. 读本文件。
2. 按 Rules Index 读对应规则。

## 高频红线

- 不擅自发版；发版只能由用户明确发起。
- 本地只做改动相关的快速预检，完整测试交云端。
- 上游遗留的 CI 失败暂不追；后续按 wails 模式重建。
- 不要在 SMB / 网络挂载盘上执行 git、构建、测试或全库搜索。
- 提交信息用中文，Conventional Commits 格式。

## Rules Index

| 何时 | 读什么 |
|---|---|
| 分支、提交、PR、开发流程 | [workflow.md](.agents/rules/workflow.md) |
| 写/改 Go、注释、分层、缓存相关 | [code.md](.agents/rules/code.md)（代码规范以 [`REASONIX.md`](REASONIX.md) 为准） |
| 文档结构、写作与归档 | [docs.md](.agents/rules/docs.md) |
| 用户要求发版 | [release.md](.agents/rules/release.md) |
| 测试与预检 | [testing.md](.agents/rules/testing.md) |

## 文档

- 入口：[docs/index.md](docs/index.md)。
- 本线台账：`docs/decisions/`、`docs/analysis/`、`docs/archive/`。
- 上游产品文档保留原样，不做批量翻译。

## 本地环境

- 机器路径、worktree、SMB 约束由项目库 `AGENTS.md` 代管。

## 上游规则

@REASONIX.md