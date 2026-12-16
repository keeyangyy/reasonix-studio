---
owner: @SivanCola
backup: @esengine
status: active
reviewed: 2026-12-16
---

# Studio 发版产物收敛为 Windows x64 与 Linux CLI

| 项 | 值 |
|---|---|
| 日期 | 2026-12-16 |
| 状态 | 生效 |
| 关联 | [2026-12-02 Windows 发版链](2026-12-02-windows-pipeline.md)、[build-release-windows.yml](../../.github/workflows/build-release-windows.yml)、[check-studio.yml](../../.github/workflows/check-studio.yml) |

## 背景

发版线此前按 amd64 + arm64 双架构发布：每个架构一套 installer、portable zip 与 CLI zip，配套两条签名腿和一个 arm64 安装器拒绝测试。实际没有 ARM 设备接入，arm64 腿从未被消费；而 CLI 归档只编了 Windows 两个架构，真正需要的 Linux 场景反而没有产物。

## 决策

**桌面只发 Windows x64。** installer 与 portable zip 保留；arm64 的构建、签名、校验、下载与哈希链路全部删除。

**CLI 归档改为 `windows/amd64` + `linux/amd64`。** 同一个 CLI 的两份平台构建：Linux 版让内核能在 Linux 主机上直接运行，Windows 版保留给远端 Windows 安装路由。

**门禁同步收敛。** `check-studio.yml` 删除 scope 的 arm64 开关与 `arm64-installer-refuses-x64` job；`verify-studio-artifacts.sh` 只校验 Windows amd64 两包；`check-cli-archives.py` 的必需集合改为 Linux + Windows 两个 CLI 归档。

## 理由

- 无 ARM 设备，arm64 腿只产生双倍 runner、签名与校验成本，没有消费方。
- CLI 的真实需求是在 Linux 上跑，而不是 Windows arm64。
- 每次发版的产物从 13 个降到 9 个；发版 job 实例从 16 个降到 10 个，PR 门禁少一个 job。

## 备选与否决

- **保留 arm64**：未采纳——没有设备验证，也没有用户，保留只维护两条腿。
- **砍掉 portable zip**：未采纳——它是绿色版入口。注意原注释里“无管理员权限”的理由不成立：installer 是 per-user 安装，本就不需要管理员权限，保留它的理由只剩绿色版。
- **CLI 只发 Linux**：未采纳——Windows 远端安装路由仍要一个可下载的内核，多编一个目标成本很低。

## 影响

- 每次发版上传：`ReasonixStudio-windows-amd64-installer.exe` 与 `.minisig`、`ReasonixStudio-windows-amd64.zip` 与 `.minisig`、`reasonix-windows-amd64.zip`、`reasonix-linux-amd64.tar.gz`、`SHA256SUMS`、`latest.json`、`notes.md`，共 9 个。
- CLI 归档名变化：`reasonix-windows-arm64.zip` 不再存在，新增 `reasonix-linux-amd64.tar.gz`；按名字取归档的安装路由需要确认是否覆盖 Linux 目标。
- `windows-install-smoke` 与 `verify-windows-package.ps1` 保留：它们是“安装包能装、内容未被替换”的最后一道验证。
