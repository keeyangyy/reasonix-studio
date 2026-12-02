# 测试

- 本地只做改动相关的快速预检，完整测试交云端。
- 上游遗留的 CI 失败（`lint`、`coverage`、`test`、`release-notes-scripts`）暂不追；后续按 wails 模式重建。
- 不在 SMB / 网络挂载盘上跑构建或全量测试。