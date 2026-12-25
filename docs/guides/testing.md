# 测试与质量策略

> 本文说明“要测什么、怎么测、哪些是硬门槛”。**机器可执行的事实只在执行器自身声明**：CI 在 `.github/workflows/ci.yml`，命令在 `Makefile`，质量策略配置在 `scripts/quality/quality.yaml`。不再维护 `contracts/plug/quality.yaml`，也不复制 CI jobs / gates 清单。

## 1. 机器门槛

| 关注点 | 唯一来源 | 执行入口 | 校验方式 |
|---|---|---|---|
| 测试命令 | `Makefile` | `make test-api` / `make test-race` / `make test-web` / `make test-e2e` 等 | 命令本身 |
| CI 作业与阻断 | `.github/workflows/ci.yml` | GitHub Actions | job 失败即阻断（是否要求 required check 取决于分支保护） |
| API 覆盖率门槛与统计范围 | `scripts/quality/quality.yaml` 的 `coverage.api` | `make coverage-api` → `scripts/cmd/coverage_check` | 低于 `line` 即失败；`packages` 同时作为 `go test` 的包模式 |
| 必测项登记 | `scripts/quality/quality.yaml` 的 `must_test` | `make quality-check`（也在 `make gen-check` 中） | `required` 的 `where` 至少匹配一个文件；`planned` 不要求文件存在 |

`make quality-check` 由 `scripts/cmd/quality_check` 执行，只做上述“存在性/形状”校验：它不执行测试，也不验证测试内容是否真的覆盖了 `must_test` 描述的场景。`status: required` 只保证匹配到文件，不代表测试断言充分；真正的质量结论仍来自测试执行与评审。

## 2. 覆盖率

- API：统计 `apps/api/internal/modules` 与 `apps/api/internal/plug`，行覆盖率门槛默认 70%，两者都在 `scripts/quality/quality.yaml` 的 `coverage.api` 中声明；`Makefile` 的 `coverage-api` 通过 `coverage_check -print-packages` 读取同一份包清单，不再另写一份。
- Web：旧 `quality` 契约里的 Web 门槛（60%）与排除模式（`**/generated/**`、`**/*.gen.go`、`**/main.go`、`**/mocks/**`）没有真实的 Web coverage 执行器消费，因此不再作为机器门槛写入质量配置；接入 Vitest coverage 等真实执行器后，再同时补执行入口与质量配置。

## 3. 必测项

完整清单、原因与路径以 `scripts/quality/quality.yaml` 的 `must_test` 为准：

- `planned`：尚未实现的必测项，作为计划持续跟踪；不要求测试文件已存在。
- `required`：必须存在的必测项，`where` 必须至少匹配一个文件；`make quality-check` 失败即阻断。

旧的 `plug.quality.must_test` 清单已完整迁移到该配置（包括 `audit_failure_isolated`、`permission_middleware` 等待补项）。跨契约的 `access-audit-policy` 不再要求 `plug.quality.must_test` 存在；审计失败隔离仍作为 `audit_failure_isolated` 必测项保留在质量配置中，由质量计划跟踪。

## 4. E2E

- 工具：Playwright（`apps/web/admin` 的 `test:e2e` / `test:ui`）。
- 入口：`make test-e2e`；不设置 `E2E_BASE_URL` 时 Playwright 配置自动启动 Vite。
- base URL 来源：`plug.env`（按环境配置）。当前 CI 的 web job 只运行 build / typecheck，E2E 与 a11y 尚未接入 CI 阻断，不要把它们当作已生效的硬门槛。

## 5. 评审约定（非机器硬约束）

以下内容来自旧 `plug.quality` 的 `forbidden`，没有执行器读取，仅作为评审约定：

- 测试里 sleep 固定时长（除显式超时测试）；
- mock 数据库（集成测试必须用真实 PG）；
- 测试间共享可变状态。

## 6. 变更流程

- 改质量策略：编辑 `scripts/quality/quality.yaml`，运行 `make quality-check` 与相关测试命令；若改 API 覆盖率范围，`make coverage-api` 会使用同一份 package 清单。
- 改 CI 命令 / 阻断：直接改 `.github/workflows/ci.yml` 或 `Makefile`，不要另加一份重复的 gates/ci 清单。
- `make gen-check` 现在包含 `make quality-check`；CI 的 `contracts` job 与 `lefthook` 的 pre-push 都会经过它。pre-commit 在 `scripts/quality/**`、apps 或相关工具变化时调用 `make quality-check`。
