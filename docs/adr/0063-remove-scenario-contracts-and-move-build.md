# ADR 0063：移除 scenario 测试契约并迁移 build 到 apps/build

- 状态：已采纳（2026-12-18 已实施）
- 日期：2026-12-18
- 关联：`contracts/_meta/scenario.*.yaml`、`contracts/scenarios/**`、`contracts/platform/quality.yaml`、`contracts/platform/architecture.yaml`、`scripts/cmd/gen_scenarios`、`scripts/cmd/acceptance_http`、`scripts/cmd/internal/acceptance`、`scripts/cmd/internal/check/scenario.go`、`apps/web/admin/e2e/scenario.spec.ts`

## 背景

当前阶段暂不实现测试契约。scenario 三层契约、场景投影、验收执行器和只为其服务的 API/E2E 注入钩子已经形成独立链路，继续保留会产生无效维护面、悬空生成步骤和运行入口。与此同时，仓库根的 `build/` 与源码树并列，既容易被误当源码，也需要额外的忽略和校验例外；契约投影物应归入 `apps/build/`。

## 决策

1. **整体删除 scenario 契约链路**：
   - 删除 `_meta/scenario.{tables,protocols.http,pages}.yaml`、`contracts/scenarios/**` 及索引登记；
   - 删除 `gen_scenarios`、`acceptance_http`、`internal/acceptance`、`check/scenario.go` 及其测试；
   - 删除仅服务场景验收的 Playwright `scenario.spec.ts` / `manifest.ts` / `db.ts` / `db.spec.ts`，删除 API 的 `acceptancefaults`、`X-Acceptance-*` 注入与对应架构节点；
   - 删除 quality 的 `required_scenarios`、场景覆盖门禁和 CI `acceptance-seed` job；不再保留旧格式的兼容入口；
   - 删除只被场景验收使用的 `pg` / `@types/pg` / `yaml` 前端依赖及其版本登记。
2. **迁移 `build/` 到 `apps/build/`**：
   - `.gitignore` 只忽略 `/apps/build/`；
   - `platform.architecture.tree` 显式登记 `apps/build` 目录并标记 `ignore: all`；
   - `gen_openapi`、`gen_env`、`gen_openapi_types`、生成检查与相关文档全部改用 `apps/build/contracts/`，不再读取旧的仓库根 `build/`。
3. **不再补 scenario 契约**：后续如恢复测试契约，按新的测试体系设计重新引入，不恢复本 ADR 之前的文件形状或脚本路径。

## 否决方案

- **保留 scenario 文件但禁用命令**：仍会留下悬空的 meta、索引、类型和检查入口，无法做到无残留。
- **保留仓库根 build 并增加忽略规则**：契约投影物与源码树继续分离，结构与职责不清晰。
- **保留场景 e2e 辅助或 API 注入钩子**：它们只为已删除的场景契约服务，属于遗留链路。

## 影响

- 契约类型减少三类：`scenario.tables`、`scenario.protocols.http`、`scenario.pages`；`platform.quality` 只保留与 scenario 无关的测试策略字段。
- 旧 ADR 中关于 scenario 契约、场景投影与验收执行器的描述仅作历史记录，现行规则以本 ADR 为准。
- 契约投影物统一位于 `apps/build/contracts/`；该目录 gitignored，不参与源码/契约校验。
