# scripts 职责划分

脚本入口只做编排，具体校验/生成逻辑集中在 `scripts/cmd/`。

| 入口 | 职责 |
|---|---|
| `scripts/pre-commit.sh` | pre-commit 快速闸门：按暂存路径运行 `make contract-check`、`make lint-tools`、`check-docs.sh`；不跑全量测试与生成物校验 |
| `scripts/contract/validate.sh` | `make contract-check`：rule-id 生成物、锚点 used_by 与全量契约校验 |
| `scripts/contract/scaffold.sh` | `make contract-new`：从 `_meta` 生成契约骨架 |
| `scripts/contract/compat.sh` | `make contract-compat*`：枚举 append-only 与可选 OpenAPI 基线兼容检查 |
| `scripts/check-docs.sh` | 文档关键路径与链接检查（pre-commit 按需、CI docs job） |
| `scripts/check-deploys.sh` | 部署资产与 compose 配置检查（`make deploy-check` / `deploy-build`） |
| `scripts/derive.sh` | `make derive`：读取 `contracts/project.yaml` 并派生新项目 |
| `scripts/gen-env.sh` | `make gen-env` / `gen-env-check`：生成或校验 `apps/build/contracts/env.example` |
| `scripts/derive-smoke.sh` | 临时目录派生后跑 `make gen-check`、工具链测试、前端类型检查与文档检查 |
| `scripts/doctor.sh` | 组合现有 Makefile 闸门的仓库健康检查，不复制校验实现 |
| `scripts/cmd/gen_*` | 单一生成器的写入模式与 `-check` 漂移校验 |
| `scripts/cmd/migrate_generated` | `make migrate-generated`：旧派生项目补齐新增生成字段 |
| `scripts/cmd/audit_*`、`lint_*`、`contract_*`、`versions_report`、`deploy_check`、`coverage_check` | 对应独立校验/审计工具 |

完整生成物校验由 `lefthook.yml` 的 `pre-push` 触发；契约工具全量测试由 CI tools job 与 `make test-tools` 执行（避免 push 被 6 分钟测试阻塞）。提交阶段只保留快速闸门。
