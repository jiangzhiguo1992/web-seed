# scripts 职责划分

脚本入口只做编排，具体校验/生成逻辑集中在 `scripts/cmd/`。

| 入口 | 职责 |
|---|---|
| `scripts/pre-commit.sh` | pre-commit 快速闸门：按暂存路径运行 `make contract-check`、`make contract-compat-staged`、`make quality-check`、`make lint-api`、`make lint-web-styles`、`make lint-tools`、`check-docs.sh`；不跑全量测试与生成物校验 |
| `scripts/contract/validate.sh` | `make contract-check`：rule-id 生成物、锚点 used_by、全量契约校验与 `do_not` 近似重复提示 |
| `scripts/contract/scaffold.sh` | `make contract-new`：从 `_meta` 生成契约骨架 |
| `scripts/contract/compat.sh` | `make contract-compat*`：枚举 append-only 兼容检查 |
| `scripts/check-docs.sh` | 文档关键路径与链接检查（pre-commit 按需、CI docs job） |
| `scripts/check-deploys.sh` | 部署资产与 compose 配置检查（`make deploy-check` / `deploy-build`） |
| `scripts/gen-env.sh` | `make gen-env`：生成 `apps/build/contracts/env.example`（构建产物，gitignored） |
| `scripts/doctor.sh` | 组合现有 Makefile 闸门的仓库健康检查，不复制校验实现 |
| `scripts/go-exec-unquarantine.sh` | macOS Go 临时二进制 exec 包装：在启动前清理 SourceTree 引入的 `com.apple.quarantine`，避免 Gatekeeper 拦截 `go run`（由 Makefile 在 Darwin 自动设为 `GOFLAGS=-exec=...`） |
| `scripts/cmd/gen_*` | 单一生成器的写入模式与 `-check` 漂移校验 |
| `scripts/cmd/audit_*`、`lint_*`、`contract_*`、`versions_report`、`deploy_check`、`coverage_check`、`quality_check` | 对应独立校验/审计工具；`quality_check` 读取 `scripts/quality/quality.yaml`，`coverage_check` 也从该文件读取 API 覆盖率门槛与包清单 |
| `scripts/quality/quality.yaml` | 质量工具配置：API 覆盖率范围/阈值与必测项；只由质量工具读取，不属于契约层 |

完整生成物校验由仓库跟踪的 `scripts/hooks/pre-push` 触发（`scripts/install-hooks.sh` 安装 `core.hooksPath`）；契约工具全量测试由 CI tools job 与 `make test-tools` 执行。提交阶段只保留快速闸门：`scripts/hooks/pre-commit` 不依赖 lefthook/npx，每次 commit 都执行 `./scripts/pre-commit.sh`，目录/契约/索引不一致会直接失败。

## macOS Gatekeeper 与 Go 临时二进制

SourceTree 签出或触发的进程可能给 Go 新生成的未签名临时可执行文件打上 `com.apple.quarantine`。
这种标记会让 Gatekeeper 拦截 `go run`（典型报错为 Apple 无法验证 `gen_i18n_usage`），并不是 CI 脚本的语法或逻辑错误。
Makefile 在 Darwin 上自动导出 `GOFLAGS=-exec=.../scripts/go-exec-unquarantine.sh`，该包装器在临时二进制启动前清除 quarantine；新环境如已有被标记的 Go 缓存，请先清理 `~/Library/Caches/go-build` 的 `com.apple.quarantine`，然后再执行 `git push`。
