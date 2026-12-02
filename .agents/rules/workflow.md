# 工作流

- 主分支 `main` 受保护：worktree 开发 → PR → gate（CI + CodeRabbit）→ squash 合并。
- 一个主题一个分支；改动记录以 commit 为准，重大取舍写 `docs/decisions/`。
- 不擅自发版；发版只能由用户明确发起。
- CI 现状：`ci.yml` 的上游测试仍在重建中，当前只跑 PR/手动；重建后把 `gate` 加入 required checks。