# ADR 0048：architecture 契约收敛为 layout 与 dependencies

- 状态：已采纳（取代 ADR 0027 的 placement 分责与 ADR 0022 第 8 节的组件清单归属；统一 ADR 0025/0026 中关于架构契约的部分）
- 日期：2026-12-16
- 关联：`contracts/platform/architecture/{layout,dependencies}.yaml`、`contracts/platform/{components,versions}.yaml`、`contracts/_meta/platform.architecture.{layout,dependencies}.yaml`、`scripts/cmd/internal/check/architecture_{layout,dependencies}.go`、`scripts/cmd/internal/check/platform_versions.go`

> 2026-12-16 后续变更：[ADR 0052](0052-platform-architecture-tree-contract.md) 将 `platform.architecture.layout` 与 `platform.architecture.dependencies` 合并为单例 `platform.architecture`（全量 tree + relations + dependencies），旧 layout/dependencies 字段与规则全部删除；本文以下的 layout/dependencies 细节仅作历史记录。

> 2026-12-16 后续变更：[ADR 0051](0051-derive-uikit-components-from-exports.md) 删除 `platform.components` 契约及其 `_meta`/checker/规则，改由 ui-kit `index.ts` 公开导出自动推导组件。本文关于组件清单归属的描述仅作历史记录。

> 2026-12-17 后续变更：[ADR 0059](0059-platform-versions-external-runtime-matrix.md) 将 `platform.versions` 扩展为六类外部版本矩阵（新增 `tools`/`services`/`specs`）；本文关于版本矩阵只有 `toolchains`/`images`/`libraries` 的描述仅作历史记录。

## 背景

`contracts/platform/architecture/` 原有 4 个文件（`go_arch.yaml`、`web_deps.json`、`placement.yaml`、`components.yaml`），存在五个问题：

1. **按语言/文件格式切分，而不是按变更轴**：Go 依赖、Web 依赖与代码落点各自维护一份目录清单，新增目录要改多处；`web_deps.json` 还声明了从未生成的 `generates: [".dependency-cruiser.js"]`。
2. **只约束“目录要登记”，不约束“谁能创建、能创建什么”**：`placement.yaml` 的 `scan: true` 只是要求子目录逐个登记，`scan: false` 直接停止递归；没有固定文件、开放区文件类型、派生来源或生成命令的概念。
3. **架构规则没有真正执行**：checker 只校验 `go_arch.yaml` 的字段引用是否为已声明层；实际 `modules/account` 导入了 `net/http`、`web_deps` 的 `mayDependOn`/`forbid` 从未检查真实 import，文档宣称的 `go-arch-lint` / `dependency-cruiser` 也不存在。
4. **组件清单与版本矩阵放错了层**：`components.yaml` 是 ui-kit 导出清单（设计资产注册表），不是结构/依赖约束；开发环境与依赖库版本矩阵没有契约归属。
5. **仓库根目录没有边界**：根目录残留 `node_modules`、`compose.yaml`、`.dockerignore`；Web Dockerfile 与构建上下文不匹配；README 让用户在根目录执行 `pnpm install`，这是根 `node_modules` 残留的诱因。

## 决策

### 1. architecture 只保留两份契约

按两条稳定变更轴拆分，不再按语言或文件格式拆分：

- `contracts/platform/architecture/layout.yaml`（`platform.architecture.layout`）：结构布局与关系。
- `contracts/platform/architecture/dependencies.yaml`（`platform.architecture.dependencies`）：依赖方向与导入库约束。

`components.yaml` 曾迁到 `contracts/platform/components.yaml`（ID `platform.components`，后由 ADR 0051 删除）；版本矩阵新增 `contracts/platform/versions.yaml`（ID `platform.versions`）。旧 `go_arch.yaml`、`web_deps.json`、`placement.yaml`、`platform.architecture.components` 及其 `_meta`、checker、规则 ID、测试全部删除，不留兼容分支或别名。

### 2. layout 的结构模型

- `root.entries`：根目录精确白名单；`root.local`：允许但不要求的本地条目 glob。checker 遍历根目录，任何不在两者中的条目直接报 `layout-root`。`node_modules`、`compose.yaml`、`Dockerfile`、`.dockerignore` 均不在白名单。
- `fixed`：必须存在且类型正确的固定路径；移动、改名、删除都会失败。
- `zones`：目录增长策略。`open` 区按相对路径 `files`/`dirs` glob 自由创建（支持 `*` 与 `**`），未命中直接报 `layout-zone`；`closed` 区只允许 `allow` 直接子项；`recursive` 控制是否约束子树。
- `modules.root`：一级目录必须是 `platform.registry.modules` 中登记的模块。
- `relations`：`derives` 声明来源 `from`、生成物 `to` 与 `command: "make <target>"`（目标必须存在于 Makefile）；`associates` 声明关联关系；每个 glob 至少命中一个现有路径。`ignore` 豁免 `.gitkeep`、缓存、构建输出等本地/占位路径。

### 3. dependencies 的依赖模型

- `layers[]`：`name`、`language: go|web`、仓库相对 `in` glob、`may_use` 层名、`packages` 外部库白名单。受管源文件（`.go` 与 `.ts/.tsx/.js/.mjs/.cjs/.jsx/.vue`）必须且只能命中一个 layer（`dependencies-coverage`）。
- `packages`：`std` 仅代表 Go 标准库；其他按包名精确或 `/` 前缀匹配子路径（例如 `github.com/go-chi/chi/v5` 覆盖 `.../middleware`）；未列出即禁止（`dependencies-package`）。
- `forbidden_imports[]`：`from` 路径 glob、`import` 模式、`reason` 与可选的逐文件例外 `except`。当前仅对 `apps/api/internal/modules/**` 禁止 `net/http`，并逐文件登记 `apps/api/internal/modules/account/notifier.go` 与其测试为 webhook 投递适配器例外——这是对既有实现的显式收编，而不是放回静默忽略。
- checker 用 `go/parser` 解析 Go import、用扫描器提取 TS/JS/Vue SFC `<script>` import；内部 Go 包按最近 `go.mod` 的 module 路径解析到目录与层，Web 相对路径按扩展名/index 解析到文件与层，跨层依赖必须命中 `may_use`（同层允许），否则报 `dependencies-boundary`。

### 4. 版本矩阵归 platform

> 2026-12-16 修订：`libraries` 已改为按 manifest 所属目录分组（`apps.api` / `apps.web` / `scripts.cmd`），条目新增 `id`、`description`，`name` 改名 `source` 并移除 `ecosystem`，追加 `forbidden`；见 [ADR 0049](0049-platform-versions-groups-and-identifiers.md)。下文关于平铺 `libraries` 与 `ecosystem` 的表述仅作历史记录。

`platform.versions` 统一登记 `toolchains`（go/node/pnpm）、`images` 与 `libraries`（go/npm 直接依赖），每项写 `manifests`。checker 校验：

- `versions-toolchain`：`go.mod` 的 go 指令、`.nvmrc`、`package.json` 的 engines/packageManager 与矩阵一致、被登记且无遗漏；
- `versions-image`：Dockerfile `FROM`、deploys/compose 与 GitHub Actions 的 `image:` 全部登记且与 manifests 一致；
- `versions-library`：`go.mod` require 与 `package.json` 非 workspace 依赖被矩阵逐行覆盖，版本逐字一致；
- `versions-coverage`：`architecture.dependencies.layers[].packages` 允许的非 `std`/`node:`/`@webseed/` 包必须在 libraries 有版本行。

`go.sum` / `pnpm-lock.yaml` 继续负责精确传递依赖；矩阵只承载可审阅的版本事实，不重复生成 lockfile。

### 5. 根目录与部署资产

- 删除根目录 `node_modules` 残留；README 的安装命令改为 `pnpm -C apps/web install`。
- 部署资产统一归 `deploys/`：`compose.yaml`、`api/Dockerfile`、`web/Dockerfile`。Dockerfile 明确构建上下文为 `apps/api` / `apps/web`，上下文根各自的 `.dockerignore` 留在 `apps/api/.dockerignore`、`apps/web/.dockerignore`；Makefile 的 `compose-up/down` 指向 `deploys/compose.yaml`。
- CI 的 Postgres service 由 `postgres:16` 对齐为 `postgres:17-alpine`（与本地 compose 及矩阵一致）。
- `layout.yaml` 的 `root` 规则与 `scripts/check-docs.sh` 共同把根边界和部署文件纳入机器校验。

## 后果

- checker 新增 `architecture_layout.go`、`architecture_dependencies.go`、`platform_versions.go`，删除 `architecture.go`、`web_deps.go`、`code_placement.go`；`index.yaml` 的 entries/orphan/gates 全部改为新 ID 与新测试文件。
- 新增 12 个规则 ID 并写入 `_meta` 的 `rules.implemented_by`，由 `make gen-rule-ids` 生成映射、由新增测试直接断言；`docs/contracts/generated/rule-tests.md` 重新生成。
- 任何新增/移动目录或文件都要先过 layout 的 root/fixed/zones/relations；任何新增源码或依赖都要先过 dependencies 的 layer/coverage/boundary/package；升级工具链、镜像或依赖必须同步 `platform.versions`。
- 没有恢复 `go-arch-lint` / `dependency-cruiser` 外部工具：当前 checker 已直接解析源码 import 并做白名单校验，避免维护第二份生成配置。

## 否决方案

- **在 architecture 下新增 versions.yaml**：版本矩阵随工具链升级变化，不改变代码拓扑；放在 architecture 会让“结构/依赖约束”目录承担发布清单，归 `platform` 更稳定。
- **保留 4 份架构契约并只补 schema**：目录事实仍分散在 go_arch/web_deps/placement；无法表达固定路径、开放区规则、派生命令，也无法统一执行真实 import 校验。
- **把 Dockerfile 移入 apps、compose 留在根或 apps**：Dockerfile 有跨目录工作区构建（Web 的上下文是 apps/web，Dockerfile 在 deploys/web），compose 是跨应用环境编排；根目录应只有固定入口与顶层目录，部署资产集中 `deploys/`。
- **继续用文案式“规则”而不解析源码**：会重复“声明禁止、实现违反也通过”的假闸门；真实 import 校验是本次改造的核心。

## 补强（2026-12-16 第二轮）

- 架构校验边界：所有 glob 统一做语法校验；`zones[].path` 通配与 `relations[].from/to` 必须至少命中一个现有路径；`derives.command` 不光要在 Makefile 中存在，还必须被 `make gen` recipe 直接调用（`gen-rule-tests` 已接入 `gen`）；`forbidden_imports.from/except` 必须命中现有源文件。
- 单文件层授权：`layers[].exclude` 可从宽层中剔除精确文件，再为它建一个单文件 layer 单独设置 `packages`；无 `exclude` 的重叠会由 `dependencies-coverage` 报出。
- 版本升级提示：新增 `make versions-report`（`scripts/cmd/versions_report`），打印矩阵摘要并输出带建议 YAML 行的 `versions-*` 漂移；`lefthook` 触发范围加入部署/清单文件，CI `contracts` job 运行该报告。
- 额外负例测试：`architecture_glob_test.go`、`architecture_layout_test.go`、`architecture_dependencies_test.go`、`versions_test.go` 覆盖 glob 边界、无效语法、空通配、未接入 gen 的派生、单文件层冲突、前缀绕过、跨层传递绕过、stale except 与版本漂移提示。
- 部署校验：新增 `scripts/cmd/deploy_check`（Dockerfile 构建上下文注释 + COPY 源路径静态解析）、`scripts/check-deploys.sh` 与 Makefile 目标 `deploy-check` / `deploy-build`；CI `deploys` job 执行 `deploy-check`（含 `docker compose --profile core config`）。真实 `docker build` 由 `deploy-build` 按需执行，需要 Docker daemon 与镜像仓库网络。

## 深度审查修复（2026-12-16 第三轮）

- Web import 扫描器新增 `jsCodeMask`：注释、普通字符串、模板字面量里形似 `import` 的文本不再误报（例如注释中的 `import axios from 'axios'`）；真实动态 import / re-export 仍被识别。
- `modules.root` 下除已登记模块目录与 ignore 占位外，任何直接文件（如 `modules/stray.go`）都报 `layout-zone`；不再只检查目录。
- `forbidden_imports[].except` 必须命中真实源文件，不能指向普通契约/数据文件；`forbidden_imports` 的空 `from/import` 也显式报错。
- Dockerfile 的 `FROM`/YAML 的 `image:` 缺少显式 tag 时报 `versions-image`（`scratch` 作为特殊基础镜像豁免），避免未固定镜像绕过版本矩阵。
- `archWalk` 的遍历错误不再被静默丢弃；`closed` zone 的合法文件名含 glob 元字符时不再被额外误判。
- 部署构建 CI 门评估：CI 阻断 `deploys` job 只执行 `make deploy-check`（静态上下文 + compose config，均不依赖 daemon 出网）。未把 `make deploy-build` 设为阻断门：本机沙箱能启动 Docker daemon，但 daemon 无法出网访问镜像仓库（`gcr.io`/Docker Hub metadata 超时）及 Go module proxy（`RUN go mod download` 超时），真实镜像构建尚未在此环境验证；待具备 registry 网络的 runner/预拉镜像环境跑通后，再新增独立 `deploys-build` job 并转 blocking。

## 根目录再收敛（2026-12-16 第四轮）

按“根目录只留仓库入口与顶层目录”重新审核并迁移剩余 4 个根文件，不兼容旧路径：

- 删除 `.editorconfig`：该文件没有任何机器校验消费方，属于可选的编辑器约定；格式改由 `gofmt`（Go）与前端类型/样式/边界 lint 负责，不再在根目录保留无法强制执行的配置。
- `.env.example` → `apps/build/contracts/env.example`：`make gen-env` 与 `gen-env-check` 改写到契约投影目录 `apps/build/contracts/`（gitignored）；根的 `.gitignore` 例外删除。`layout.yaml` 保留 `configs.yaml → apps/build/contracts/env.example` 的 derives 关系，并允许 `to` 命中 ignore 的投影路径在干净 checkout 中尚未生成。
- `.nvmrc` → `apps/web/.nvmrc`：Node 只服务前端 workspace；CI 两处 `node-version-file`、`platform.versions` 的 node manifests、`platform_versions` 的 `.nvmrc` 完整性扫描（改为扫描仓库内全部 `.nvmrc`，不写死根路径）与 `layout.yaml` 同步更新。
- `lefthook.yml` 一度迁到 `.config/lefthook.yml`（Lefthook 2.2.2 会自动发现）；随后因 `.config` 只有这一个文件、没有其他已确定的仓库级工具配置，按“不为单文件新建通用目录”撤销 `.config`，恢复根 `lefthook.yml`（官方自动发现约定，hooks 已安装并继续调用）。提交钩子的触发正则同步移除 `.config/.*`。
- 删除 `.opencode/` 与 `.cortexkit/`（AI 工具本地适配/记忆状态，不应随仓库分发）、根 `.cache/`（本机 Go/Docker 构建缓存，约 6.7G，无仓库用途）；`layout.yaml` 的 root.entries/local/ignore 与 derive 删除清单、文档同步清理；`check-deploys.sh` 的 `BUILDX_CONFIG` 改到 `${TMPDIR:-/tmp}/web-seed-buildx`，避免重建根 `.cache`。
