# ADR 0059：platform.versions 扩展为全仓外部版本矩阵

> 2026-12-21 迁移说明（现行契约）：本文历史正文中的 `supported_engines` / `supported_cache_engines` 已分别更名为 `supported_tables` / `supported_caches`，`supported_object_engines` 已更名为 `supported_objects`，`id_generation_methods` 已更名为 `id_generations`，`not_supported_topologies` 已删除。历史正文保留原貌；现行字段与语义以 [`contracts/_meta/data.storage.yaml`](../../contracts/_meta/data.storage.yaml) 为准。

> 2026-12-17 复核：托管第三方服务与对象存储改由 ADR 0060 的 `third_parties` 登记（huawei_sms、sentry、huawei_obs），不再按 `services` 规则处理；本文中“对象存储待按 services 规则登记”的描述已被取代。

- 状态：已采纳（2026-12-17 已实施；同日复核修订）
- 日期：2026-12-17
- 关联：`contracts/platform/versions.yaml`、`contracts/_meta/platform.versions.yaml`、`scripts/cmd/internal/check/platform_versions.go`、`scripts/cmd/internal/check/versions_test.go`、`scripts/cmd/versions_report/main.go`、`scripts/check-deploys.sh`、`scripts/cmd/internal/spec/versions.go`、`deploys/compose.yaml`
- 修订：[ADR 0048](0048-architecture-contract-consolidation.md) 第 4 节与 [ADR 0049](0049-platform-versions-groups-and-identifiers.md) 对版本矩阵范围的结论。

## 背景

旧版 `platform.versions` 只登记“能否在 manifest 里直接找到”的版本：工具链（go/node/pnpm）、镜像 tag 与按目录分组的直接依赖库。存在以下缺口：

1. **外部运行时引擎没有版本**：`data.storage.supported_engines: [postgres]`、`supported_cache_engines: [redis]` 与 `platform.env.configs.*.redis_url` 已经声明依赖 PostgreSQL 与 Redis，但矩阵既没有数据库/缓存引擎版本，也没有 Redis 条目。PostgreSQL 版本只能从 `postgres:17-alpine` 这个部署镜像 tag 猜测；Redis 完全没有版本，代码无法据此判断可用 SQL 函数、命令或驱动能力。
2. **Docker 相关事实被混为一谈**：镜像 tag 已管理，但 `docker`/`docker compose` 宿主 CLI 没有最低版本；`scripts/check-deploys.sh` 直接调用它们，无法阻止低版本环境执行。
3. **契约规范版本硬编码**：OpenAPI 输出版本写在 `scripts/cmd/internal/spec/platform_components.go` 的 `PlatformOpenAPIVersion` 常量中，而 `platform.versions` 不掌握它；升级规范需要改代码与文档两处。
4. **旧结构靠零散文案约定**：数据库版本没有可校验字段，`data.storage` 与新引擎之间没有对账，旧结构也没有对“什么属于版本矩阵”的明确判据。

## 判定原则

纳入 `platform.versions` 的版本必须同时满足：**影响构建/部署/运行/契约生成的可复现性或可用能力**，且**仓库内存在可机验的声明或消费点**。据此排除：

- 项目自有版本：`project.version`、HTTP API 版本 `vN`（`cap.http_route`）、契约 `schema_version`——它们描述项目自身演进，不是外部依赖。
- 传递依赖：由 `go.sum` 与 `pnpm-lock.yaml` 锁定，不在矩阵逐条重复。
- 尚未选定引擎的外部端点：`platform.env` 里只有对象存储 / OTLP 的 endpoint 占位，没有具体产品或版本，不虚构版本；选定引擎后再登记并纳入对账。
- 未在仓库声明的宿主工具：make、git、IDE 等不属于仓库可复现契约；Docker 例外，因为部署脚本直接依赖其行为且已有可校验的调用点。
- CI 工作流里的 GitHub Actions：见“复核修订（2026-12-17）”，最终不纳入。

## 决策

`platform.versions` 固定为六类顶层字段，字段顺序：`toolchains`、`tools`、`images`、`services`、`specs`、`libraries`。

1. **`toolchains`**（保留并继续精确对账）：`id` 自由命名不限定枚举，可登记 go/node/pnpm 之外的工具链；go/node/pnpm 仍必须存在，与 `go.mod` 的 go 指令、`.nvmrc`、`package.json` 的 engines/packageManager 双向一致；其他 id 的 `manifests` 必须存在且为普通文件。重复 id 直接报错，不静默取第一条。
2. **`tools`**（新增宿主工具最低版本）：`id` 自由命名不限定枚举，可登记任意宿主工具；`docker`（version 24.0）与 `docker_compose`（version 2.20.0）仍必须存在。字段 `id`/`description`/`version`/`manifests`；`version` 表示本仓库脚本依赖的**最低支持版本**，不伪装成项目内精确锁定。`scripts/check-deploys.sh` 在调用 compose 前执行 `versions_report -check-tools`，读取本契约比较本机 CLI 版本，低于下限失败（无 docker CLI 时沿用跳过逻辑）；其他工具按 `<id> --version` 校验。
3. **`images`**（保留并扩展）：所有容器镜像精确 tag（新增 `redis:8-alpine`），与 Dockerfile `FROM`、`deploys/` 与 `.github/workflows` 的 `image:` 双向对账；缺 tag、未登记或不一致失败。
4. **`services`**（新增外部引擎语义版本）：`{ id, description, version, manifests }`，无 `kind` 字段；`version` 为数字点分版本（禁止范围与 latest）。
   - **`version` 是引擎能力基线，不是镜像 tag**：`postgres 17` 对应 PostgreSQL 17 的 SQL/函数与扩展能力，`redis 8` 对应 Redis 8 的命令与协议能力；镜像 tag（`17-alpine` / `8-alpine`）只是部署形态。
   - 与 `data.storage` 对账：`supported_engines` 与 `supported_cache_engines` 的每个引擎都必须在 `services` 中有同 id 条目；`manifests` 必须存在且提到服务 id。服务是否被 data.storage 使用由 id 是否出现在两个引擎列表推断，不再依赖 `kind`。
   - 与镜像对账：`images` 中仓库名（最后路径段）与服务 id 相同的 tag 必须落在服务版本线上：tag 等于 `version`，或 `version` 后紧跟 `-`/`.`/`_`/`+` 分隔符（`17-alpine`、`17.2-alpine` 匹配 `17`；`170-alpine`、`17beta` 不匹配）；被 `data.storage` 引用的服务至少有一个同 id 镜像。允许登记 `data.storage` 之外的其他外部服务（仅校验命名、版本、manifest 与镜像一致性）。
   - 当前登记 `postgres 17` 与 `redis 8`；`deploys/compose.yaml` 补上 `redis:8-alpine` 服务，使本地依赖与 `data.storage`/`platform.env` 声明一致。
5. **`specs`**（新增契约规范版本）：`{ id, description, version }`，当前只允许 `openapi` 且版本精确为 `3.1.0`（kin-openapi 实际支持版本，3.1.1 会令其验证失败）。`internal/spec.PlatformOpenAPIVersion(root)` 从 `platform.versions.specs` 读取版本，`openapibuild.Build` 使用它输出 OpenAPI；删除硬编码常量，避免双真相。
6. **`libraries`**（结构不变）：继续按 manifest 前两段目录分组、逐条对账 `go.mod`/`package.json`、保留 `forbidden` 选型记录与 20 字 `description` 上限。

### 校验与报告

- 新增规则 ID：`versions-tool`、`versions-service`、`versions-spec`；保留并继续使用 `versions-toolchain`、`versions-image`、`versions-library`。
- `make versions-report` 输出六类摘要：工具链、工具、镜像、服务引擎、契约规范、依赖库分组计数；`versions-*` 漂移提示保持可操作。
- `make deploy-check` 接入 `versions_report -check-tools`；存在 docker CLI 但版本不足或缺少 compose 插件时失败。
- 规则映射、测试、文档与 `contracts/index.yaml` 摘要同步；`make gen-rule-ids` 与 `make gen-rule-tests` 重新生成。

### 不保留兼容

旧结构（只有 toolchains/images/libraries、没有 tools/services/specs）会被必填字段/字段顺序/枚举校验直接拒绝；不提供旧字段别名、迁移分支或默认值。旧 `PlatformOpenAPIVersion` 常量删除；旧结构测试夹具与文档描述全部替换。初始实现里短暂存在的 `actions` 类别与 `tools.min_version` 字段同样不保留兼容。

## 影响

- 任何新增数据库/缓存/队列等外部引擎、数据库镜像或宿主工具，必须先改本契约并满足对账。
- 数据库/缓存的可用能力以 `services.<id>.version` 为审查基线；后续生成 SQL 或选择驱动库时可据此判断版本特性，镜像升级不会悄悄改变语义版本。
- `deploys/compose.yaml` 新增 Redis 8 服务；本地 `make compose-up` 同时启动 PostgreSQL 与 Redis。
- 对象存储与 OTLP 目前仍是未选定引擎的环境端点，待实现时再按 `services` 规则登记，不提前编造版本。

## 复核修订（2026-12-17）

1. **删除 `actions` 类别**：初始实现曾登记 4 个 GitHub Actions 并与 `.github/workflows` 的 `uses` 双向对账。复核认为不应纳入：
   - GitHub Actions 是 CI 流水线配置，不是项目构建/运行/生成能力依赖；它不决定使用哪些库、函数或 SQL 能力。
   - `@v4` 等是 GitHub 解析的浮动主版本 tag，抄进版本矩阵并不能带来可复现性；真正的可复现锁定是在工作流中固定 commit SHA，而不是维护第二份清单。
   - 工作流文件本身已是 `uses` 的唯一声明源；强制同步矩阵只增加每次改 CI 的维护成本，可由 Dependabot/Renovate 等专用工具处理。
   - 因此删除 `actions` 字段、`versions-action` 规则及检查/报告/测试/文档中的全部内容，工作流仍由 `versions-image` 校验 `image:` 镜像 tag。
2. **`tools.min_version` 改为 `tools.version`**：统一条目字段命名，语义仍在描述与规则中明确为“最低支持版本”；同步修改 checker、`LoadVersionTools`、`versions_report`、脚本、测试与文档，不保留 `min_version`。
3. **深度审查修复**：
   - 服务镜像 tag 匹配原先只接受 `<version>-`，会把 `17.2-alpine` 对 `17` 误报；改为按分隔符 `.`/`-`/`_`/`+` 匹配版本线，并补表驱动测试。
   - `engines.node` 原先用子串匹配，`>=126` 会被误判为声明了 node 26；改为独立版本号边界匹配并补负例测试。
   - 重复 `toolchains` id 原先静默跳过；改为报 `versions-toolchain` 并补测试。
   - `tools` manifest 原先 `os.Stat` 通过即算可读，目录会漏报；改为要求普通文件并补测试。
   - `tools.version` 增加 checker 自身的数字点分格式校验，避免仅在 schema 校验时才发现；工具版本比较补多点版本与预发布后缀解析测试。
4. **去掉 `toolchains.id` / `tools.id` 枚举与 `services.kind`**：`id` 不再受 schema `enum` 限制，checker 也不再拒绝额外 id；go/node/pnpm 与 docker/docker_compose 保留为内置精确校验项，其他 toolchain 校验 manifest 存在，其他 tool 按 `<id> --version` 校验最低版本。`services` 删除 `kind` 字段，是否属于 data.storage 引擎改由 id 是否出现在 `supported_engines`/`supported_cache_engines` 推断，`data.storage` 之外的服务仍可登记并通过 manifest/镜像一致性校验；不保留旧 `kind` 字段兼容。

## 否决方案

- **只把 PostgreSQL/Redis 版本写进 `data.storage`**：会让“版本事实”分散在数据契约与平台契约两处，且其他外部服务（队列、对象存储）没有归属；保留 `data.storage` 的引擎集合，由 `platform.versions.services` 管版本并双向对账。
- **用镜像 tag 代替服务版本**：镜像 tag 混有发行版/variant（`alpine`、`nonroot`），生产可能使用托管服务而非该镜像；语义版本必须独立登记，再与镜像 tag 交叉校验。
- **把所有东西平铺进一个列表**：不同类别的字段与对账方式不同（精确版本 vs 最低版本 vs 语义基线），分类结构更利于校验与升级提示。
- **把 Docker 引擎作为精确工具链锁定**：宿主环境不由仓库管理，强制精确版本不可复现；只登记最低支持版本并在脚本运行期校验。
- **OpenAPI 版本留在代码常量**：代码常量与文档/契约两份真相会漂移；改为契约读取后单一真相源。
- **保留 `actions` 类别**：见“复核修订”，CI 动作不决定项目能力基线且浮动 tag 无法通过登记实现锁定，删除。
