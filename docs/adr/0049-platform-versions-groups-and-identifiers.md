# 0049 platform.versions：条目 id、用途说明、依赖分组与 forbidden

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/versions.yaml`、`contracts/_meta/platform.versions.yaml`、`scripts/cmd/internal/check/platform_versions.go`、`scripts/cmd/internal/check/checker.go`、`scripts/cmd/internal/check/versions_test.go`
- 修订：[ADR 0048](0048-architecture-contract-consolidation.md) 第 4 节关于平铺 `libraries` 与 `ecosystem` 的结论。同日根据复核意见修订：`forbiddens` 改名 `forbidden`，`description`/`source`/`forbidden[].reason` 使用双引号、`manifests` 列表项去引号，恢复条目单行 flow mapping 展示，并补充真实相似库条目。
- 2026-12-17 后续变更：[ADR 0059](0059-platform-versions-external-runtime-matrix.md) 将矩阵扩展为 `toolchains`/`tools`/`images`/`services`/`actions`/`specs`/`libraries` 七类；本文仅保留 `id`/`description`/`source`/`forbidden` 与分组语义的历史依据。

## 背景

- 版本矩阵需要让别人按稳定标识引用工具链、镜像和依赖库，原先只有 `name`，且 `libraries` 平铺后无法表达不同应用/命令的依赖归属。
- 条目缺少用途说明；直接依赖需要登记“相似但不引入”的候选与原因，避免后续重复讨论；`ecosystem` 与 manifest 文件名（`go.mod` / `package.json`）重复。
- 条目内字段的引号风格需要区分叙事文本、标识与清单路径：`description`/`source` 用双引号便于统一文本处理，`manifests` 路径本身不需要引号。
- `forbiddens` 命名不符合该字段“相似但不引入的库清单”的语义，单数 `forbidden` 与 `platform.access.storage.records.forbidden` 等既有字段命名一致。

## 决策

1. **标识与用途**：`images`、`toolchains` 条目把 `name` 改为 `id`（`unique_key: id`），`libraries` 条目新增 `id` 且组内唯一；三类条目都在 `id` 后新增 `description`，由 `_meta` 的 `max_len: 20` 按 Unicode 字符数限制用途说明。字段顺序为：`images`/`toolchains` 的 `id, description, version, manifests`；`libraries` 的 `id, description, source, version, manifests, forbidden`。
2. **libraries 分组**：`libraries` 由 `list<object>` 改为 `map<list<object>>`，键直接使用点号形式的分组名，值为该组依赖列表。组键必须与仓库内 `go.mod` / `package.json` 的前两段目录对应（`apps/api` → `apps.api`、`apps/web` → `apps.web`、`scripts/cmd` → `scripts.cmd`）；每个条目的 `manifests` 必须属于所在组。跨组共享依赖（当前为 `pgpassfile`、`pgservicefile`）在各组分别登记、写本组 `manifest`，`id` 在同一组内唯一、允许跨组复用。只有存在非 workspace 外部依赖的组才必须在 `libraries` 出现；只有空 package.json 的目录不会强制要求空分组。
3. **移除 ecosystem，name 改 source**：依赖生态由 manifest 文件名推导，契约不再声明 `ecosystem`；库名/模块名统一写 `source`。旧字段 `ecosystem`、`name` 不再兼容，出现即为 `schema.unknown-field` 或缺失必填字段。
4. **forbidden**：每个 `libraries` 条目必填 `forbidden: list<{name, reason}>`，可为空列表；`name` 是未登记的相似库/包名（自由文本，不做本矩阵 id 外键校验），`reason` 必须写明不引入原因，同一条目的 `forbidden[].name` 不得重复。当前已为 20 个条目补充 56 条相似库记录，涵盖 `chi` 的 `gin`/`echo`/`fiber` 等替代、`pgx` 的 `lib/pq`/`gorm` 等替代以及前端主流替代；没有明确相似库的传递依赖或官方类型包保持空列表。`pgx` 下的 `github.com/jmoiron/sqlx` 条目已修正表述：`sqlx` 是 `database/sql` 扫描扩展而非驱动，可与 `pgx/stdlib` 叠加；若未来只用 MySQL，应先更换 MySQL 驱动再评估是否引入 `sqlx`。
5. **选型复核**：当前保留 `chi` 而不换 `gin`。`gin` 社区热度更高，但采用自定义 `Context` 与反射绑定、依赖更重，需要重写现有基于 `net/http.Handler` 的 handler、中间件与测试；`apps/api/internal/platform/httpserver/server.go` 的既有设计以零反射、标准库兼容与可退化 net/http 为中心，当前路由需求仅健康检查与少量 REST 路由，迁移收益不足。其他主流选型（Vue、Vite、Tailwind CSS、Playwright、Reka UI、Chart.js、pgx、kin-openapi 等）保留，并把相关替代库写入各自 `forbidden` 说明未选原因，避免后续重复讨论。若将来确有流量/功能需求或团队改用 Gin，再按一次独立架构变更迁移。
6. **引号与排版风格**：`platform.versions` 条目保持单行 flow mapping 展示；条目的 `description`、`source` 与 `forbidden[].reason` 使用双引号，`manifests` 列表项使用无引号字符串；`id`、`version` 与 `forbidden[].name` 保持无引号标量，仅 YAML/类型语法必需时保留双引号（当前为 `forbidden.name` 中的 `@scope` 包名与 `toolchains[node].version` 的 `"26"`）。`schema.quote` 强制 `description`/`source`/`reason` 双引号与 `manifests` 无引号；顶部 `summary`/`do_not` 与其他契约仍遵守原规则。
7. **不留兼容分支**：checker、版本报告、测试与文档全部按新结构读写；`versions-library` 规则覆盖分组键对账、manifest 分组校验、组内 `id` 唯一、跨组重复登记、`forbidden` 校验与 20 字上限，不读取旧 `ecosystem`/`name`/`forbiddens` 字段。

## 影响

- `make contract-check` 与 `make versions-report` 通过；报告按组输出依赖数（当前 apps.api 9 / apps.web 19 / scripts.cmd 9，共 37 行，共享项按组重复计数）。
- 新增/升级依赖必须先确定其 manifest 所属组；新增组来自仓库内新 manifest 目录的自动对账，跨组共享依赖需在两组各写一行并保持 `source`/`version` 一致。
- 新增测试锁定元规范字段顺序与 `max_len: 20`、分组/重复 id/manifest 归属校验、`forbidden` 必填与重名、`description`/`source`/`reason` 双引号、`manifests` 无引号、条目单行 flow mapping 风格及 `schema.quote` 的校验范围。
- CI 与 lefthook 覆盖复核：CI `contracts` job 对全部 push/PR 运行 `contract-check`、`versions-report` 与 `gen-check-core`，`tools` job 运行契约工具全量测试；lefthook `contracts-tools` 在 `contracts/**/*.yaml`、`scripts/cmd/**/*.go|go.mod|go.sum`、`apps/**`、`deploys/**`、`.github/workflows/**` 变化时运行 `contract-check` 与 `gen-check`，新增分组与 manifest 相关文件都在触发范围内，无需放宽或兼容旧结构。
