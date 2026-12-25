# 0067 将 quality 移出契约层，有效校验迁入质量工具

- 状态：Accepted（2026-12-25 已实施）
- 日期：2026-12-25
- 关联：`contracts/plug/quality.yaml`、`contracts/_meta/plug.quality.yaml`、`contracts/plug/configs.yaml`、`scripts/quality/quality.yaml`、`scripts/cmd/quality_check`、`scripts/cmd/coverage_check`、`scripts/cmd/internal/qualityconfig`、`docs/guides/testing.md`

## 背景

`plug.quality` 混装了三种不同事实：规范意图（`must_test`、`forbidden`、`e2e` 策略）、可执行配置（`gates`、`ci.jobs`、覆盖率范围）与仓库现状的镜像。它不满足 `contracts/README.md` §1.2 的契约判定标准：

1. 应用、运维与实际执行器都不读取它；读取它的只有契约校验器和 `access` 校验。
2. 它只能验证声明在形式上一致；`must_test` 不验证测试内容，`blocking` 不执行，`coverage.packages` 不驱动覆盖率命令。
3. `gates.command`、`ci.jobs`、`e2e.tool` 描述的是如何验证，不是必须成立的业务/平台事实。

`ci.jobs` 与 `.github/workflows/ci.yml`、`gates` 与 `Makefile`/CI、`coverage.api/web` 与真实覆盖率执行器之间存在重复或没有消费者的门槛，继续维护会制造“有门槛”的错觉。同时若直接删除契约，现有若干有价值的自动校验（覆盖率范围存在性、必测文件是否存在、覆盖率阈值存在性）会丢失。

## 决策

1. **从契约层移除 `plug.quality`**：删除实例、`_meta`、`index.yaml` 登记（含 orphan/enforcement gate）、`contract-check` 的 `quality-refs`/`quality-ci`、`access-audit-policy` 对 quality 路径的依赖及相关测试/文档。`plug.configs` 的 `backend.operations.quality.*` 覆盖率参数一并移除：它们是 CI 工具配置，不是应用运行时配置，应用不读取它们。
2. **新建质量工具配置** `scripts/quality/quality.yaml`，只保存被真实工具消费的内容：`coverage.api`（`packages`、`line`）与 `must_test`（`id`、`why`、`where`、`status`）。`scripts/cmd/internal/qualityconfig` 严格解析（拒绝未知字段）并校验字段值域；这份配置不是契约，不进入 `contracts/`。
3. **迁移有效校验到 `scripts/cmd/quality_check`**：`coverage.api.packages` 对应目录必须存在；`must_test.id` 唯一且符合命名规则；`required` 项的 `where` 必须至少匹配一个文件，`planned` 项不要求；`coverage.api.line` 必须存在且在 0–100。`must_test` 清单（含 `audit_failure_isolated`、`permission_middleware` 等 planned 项）从旧 quality 契约完整迁移。
4. **让覆盖率声明真正被消费**：`coverage_check` 从 `scripts/quality/quality.yaml` 读取阈值；新增 `-print-packages` 输出 `go test` 包模式，`Makefile` 的 `coverage-api` 使用它，从而不再在 Makefile 另写一份包清单。Web 覆盖率门槛/排除清单没有执行器，暂不迁移为机器门槛，在 `docs/guides/testing.md` 记录为未接入。
5. **删除重复镜像**：不再迁移 `ci.jobs`、`gates`、`e2e` 元数据；CI 作业与阻断以 `.github/workflows/ci.yml` 为准，命令以 `Makefile` 为准，质量策略说明迁入 `docs/guides/testing.md`（评审约定 `forbidden` 也在其中）。`must_test` 不再被任何业务契约校验器引用。
6. **接入执行链路**：新增 `make quality-check`；`gen-check-core` 调用它（继承旧 `contract-check` 在 CI `contracts` job 与 pre-push 中的覆盖）；pre-commit 在质量配置/相关工具/ apps 变化时调用它。`coverage_check` 与 `quality_check` 共享 `internal/qualityconfig` 的解析与值域校验。

## 否决方案

- **留在 `contracts/plug` 或改放 `contracts/` 根**：位置变化解决不了它不满足契约判定标准、且实际执行器不读取它的问题。
- **整份迁移到 `scripts/` 但保留 gates/ci 副本**：仍是重复事实，且没有执行器消费 `blocking`，只是把假门槛换了位置。
- **直接删除不做迁移**：会丢失覆盖率范围/阈值存在性、必测文件存在性等有实际价值的自动校验。
- **继续放在 `plug.configs` 存覆盖率阈值**：工具/CI 参数混入应用运行时配置；改为质量工具配置读取。

## 后果

- `plug.quality` 不再是契约；`contract-check` 不再有 `quality-refs` / `quality-ci` 规则。`make quality-check` 承担保留的校验，`make gen-check` 包含它。
- 旧 ADR 中关于 `plug.quality` 目录、字段和 `access-audit-policy` 要求 `audit_failure_isolated` 的历史记录仅作历史参考；ADR 0031 把覆盖率阈值放进 `plug.configs` 的现行安排也由本文取代。现行规则以本文与 `docs/guides/testing.md` 为准。
- 以后要新增真正的质量硬门槛，必须同时在 `scripts/quality/quality.yaml`（如需配置）与可执行工具/CI 中落地；不要再往 contracts 添加只做自我对账的镜像。
