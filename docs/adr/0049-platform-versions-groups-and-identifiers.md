# 0049 platform.versions：条目 id、用途说明、依赖分组与 forbiddens

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/versions.yaml`、`contracts/_meta/platform.versions.yaml`、`scripts/cmd/internal/check/platform_versions.go`、`scripts/cmd/internal/check/checker.go`、`scripts/cmd/internal/check/versions_test.go`
- 修订：[ADR 0048](0048-architecture-contract-consolidation.md) 第 4 节关于平铺 `libraries` 与 `ecosystem` 的结论。

## 背景

- 版本矩阵需要让别人按稳定标识引用工具链、镜像和依赖库，原先只有 `name`，且 `libraries` 平铺后无法表达不同应用/命令的依赖归属。
- 条目缺少用途说明；直接依赖需要登记“相似但不引入”的候选与原因，避免后续重复讨论；`ecosystem` 与 manifest 文件名（`go.mod` / `package.json`）重复。
- 条目内的普通值若统一加引号，阅读与维护成本高；但 YAML 语法对 `@scope` 包名、数字形态版本号等值仍要求引号。

## 决策

1. **标识与用途**：`images`、`toolchains` 条目把 `name` 改为 `id`（`unique_key: id`），`libraries` 条目新增 `id` 且组内唯一；三类条目都在 `id` 后新增 `description`，由 `_meta` 的 `max_len: 20` 按 Unicode 字符数限制用途说明。字段顺序为：`images`/`toolchains` 的 `id, description, version, manifests`；`libraries` 的 `id, description, source, version, manifests, forbiddens`。
2. **libraries 分组**：`libraries` 由 `list<object>` 改为 `map<list<object>>`，键直接使用点号形式的分组名，值为该组依赖列表。组键必须与仓库内 `go.mod` / `package.json` 的前两段目录一一对应（`apps/api` → `apps.api`、`apps/web` → `apps.web`、`scripts/cmd` → `scripts.cmd`）；每个条目的 `manifests` 必须属于所在组。跨组共享依赖（当前为 `pgpassfile`、`pgservicefile`）在各组分别登记、写本组 `manifest`，`id` 在同一组内唯一、允许跨组复用。
3. **移除 ecosystem，name 改 source**：依赖生态由 manifest 文件名推导，契约不再声明 `ecosystem`；库名/模块名统一写 `source`。旧字段 `ecosystem`、`name` 不再兼容，出现即为 `schema.unknown-field` 或缺失必填字段。
4. **forbiddens**：每个 `libraries` 条目必填 `forbiddens: list<{name, reason}>`，可为空列表；`name` 是未登记的相似库/包名（自由文本，不做本矩阵 id 外键校验），`reason` 必填，同一条目的 `forbiddens[].name` 不得重复。
5. **引号风格**：`platform.versions` 条目内所有字符串字段值使用无引号标量，`manifests` 保持双引号字符串不变；仅 YAML/类型语法必需的两个场景保留双引号：7 个 `@scope` 开头的 npm `source` 与 `toolchains[node].version` 的 `"26"`。`schema.quote` 仅对 `platform.versions` 条目的 `description`/`reason` 豁免双引号要求，顶部 `summary`/`do_not` 与其他契约仍遵守原规则。
6. **不留兼容分支**：checker、版本报告、测试与文档全部按新结构读写；`versions-library` 规则覆盖分组键对账、manifest 分组校验、组内 `id` 唯一、跨组重复登记、`forbiddens` 校验与 20 字上限，不读取旧 `ecosystem`/`name` 字段。

## 影响

- `make contract-check` 与 `make versions-report` 通过；报告按组输出依赖数（当前 apps.api 9 / apps.web 19 / scripts.cmd 11，共 39 行，共享项按组重复计数）。
- 新增/升级依赖必须先确定其 manifest 所属组；新增组来自仓库内新 manifest 目录的自动对账，跨组共享依赖需在两组各写一行并保持 `source`/`version` 一致。
- 新增测试锁定元规范字段顺序与 `max_len: 20`、分组/重复 id/manifest 归属校验、`forbiddens` 必填与重名、无引号风格与语法必需引号例外、`schema.quote` 的精确豁免范围。
