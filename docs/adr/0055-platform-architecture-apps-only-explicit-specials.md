# ADR 0055：platform.architecture 收敛为 apps-only 源码树，规则隐式文件与显式特殊文件并存

- 状态：部分被 ADR 0056 取代（保留 tree/dependencies 的 apps-only 范围与地基性特殊节点显式原则；隐式子目录、`.gitkeep` 忽略与 relations 通用文件/目录/模板映射以 ADR 0056 为准）
- 2026-12-17 后续变更：[ADR 0056](0056-platform-architecture-rule-zones-and-general-relations.md) 将目录规则扩展为隐式子目录规则域、`.gitkeep` 退出契约、relations 恢复为仓库级目录镜像/路径模板/字面文件通用映射；本文中「全部子目录显式」「relations 仅 apps」等仅作历史记录
- 日期：2026-12-17
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/internal/check/architecture_dependencies.go`、`scripts/cmd/audit_architecture/main.go`

## 背景

ADR 0054 用「开放目录 + 宽泛的 file_naming/file_formats」压缩 tree，但落地后出现四类问题：

1. tree 覆盖整个仓库（contracts、docs、scripts、deploys、根配置），与 platform.architecture 只表达源码架构的职责不符；relations 中 5 条完全是 contracts 内部映射，1 条 primary 也在 contracts；dependencies 还包含 `scripts/cmd`。
2. 为了把少数特殊文件（`.dockerignore`、`go.mod`、`go.sum`、`schema.sql`、`package.json`、`.nvmrc`、`package.json`/`tsconfig.json` 等）塞进隐式规则，file_formats 被放宽成包含多种格式的「兼容所有」白名单；显式声明的特殊文件同样会被父目录 file_naming/file_formats 强制匹配。
3. checker 在隐式展开时把未声明的所有文件都补成节点，并把 `.gitkeep` 当作占位文件跳过 growth 校验；这掩盖了未声明的特殊文件，也让 `.gitkeep` 成为绕过规则的暗门。
4. 契约写法与其余契约不一致：顶层 `id`、`stability` 与各节点/关系 id 被双引号包裹（其余契约的 id/enum 均不加引号，只有文案字段双引号）。另外 relations 为 flow mapping 后，原 mapped 单行检测按字节列下标在含中文的行上失效。

## 决策

1. **tree、dependencies、relations 只约束 `apps/` 源码**。`tree` 唯一根节点为 `id: apps` 的 `kind: dir`，不得出现 `apps/` 外路径；dependencies 的节点 id 必须是 tree 中 `apps/` 内目录 path ID；relations 的 primary/mapped 模板骨架与渲染结果必须位于 `apps/` 内。非 apps 的仓库布局、`platform.versions` 对全仓 manifest 的覆盖等不再依赖 architecture tree：versions 改用独立的 `repoManifestFiles` 全仓清单遍历。
2. **规则只覆盖可推导的常规文件，显式节点是特殊文件例外**。`can_create_files=true` 时，仅未被 `children` 显式声明、且同时命中 `file_naming` 与 `file_formats` 的真实文件会被展开为隐式节点（默认 `kind=file`、`fixed=false`、`ignore=none`、`public=true`）。显式声明的 children 文件不受父目录命名/格式规则约束，但必须在 tree 中逐项列出并写清 description；`.gitkeep` 等占位文件不再自动豁免，必须显式声明或命中规则。未命中规则的未声明文件由 `architecture-tree` 报未声明，而不是由 growth 规则以「放宽正则」方式兜底。`can_create_dirs`/`dir_naming` 仍约束显式直接子目录；`dir_file_formats` 只约束该目录子树中规则隐式声明的文件，显式特殊文件豁免。全部子目录仍须显式枚举。
3. **重写 `apps/` tree 内容**：宽泛正则全部收窄为具体约定（Go 包 `*.go`、生成物 `*_gen.go`、迁移 `NNNN_name.sql`、sql 查询 `snake_case.sql`、页面 renderer `*Page.generated.ts`、E2E `*.spec.ts`、Vue/TS 共享模块命名、locale 语言标签 JSON 等）；规则外的特殊文件（`.dockerignore`、`.nvmrc`、`go.mod`/`go.sum`/`schema.sql`、各 `package.json`、`tsconfig.json`、`vite.config.ts`、`playwright.config.ts`、`components.json`、生成物固定文件、单测 `.mjs` 辅助文件、全部 `.gitkeep` 等）逐项显式列出并补充职责描述。所有仅含固定配置/生成物/占位的目录改为 `can_create_files: false` + 完整枚举，不再用宽正则伪装开放目录。
4. **relations 改为 apps 内同源生成物组**：固定生成物用无占位符字面路径表达由同一 make 目标产出的文件（gen-model 的 Go/TS 模型、gen-db 的 schema/迁移/约束错误、gen-errors、gen-styles、gen-pages 聚合产物、gen-widgets 产物），仍由 checker 双向校验 primary 缺失时 mapped 必须清理/重生成、mapped 缺失时按 primary 重建；不属于 apps 源码的 contract↔contract 映射从 architecture 移除。AUDIT `ArchitectureRelationFindings` 同步只扫描并只处理 apps 内的关系。
5. **写法与其余契约统一并由 checker 固化**：顶层 `id`、`stability`、tree/dependencies/relations 节点 id 不加引号；props 仍为单行 flow mapping，kind/ignore 不加引号；relations 列表项用单行 flow mapping，mapped 为单行 flow 列表；含中文的行按字符列转为字节偏移后再做单行括号闭合检测。`checkArchNodeStyle` 新增 id/stability 引号校验。
6. **脚本与测试同步彻底改造，不兼容旧模型**：checker 删除 `archFallbackWalkFiles`/`archManagedFilePaths`/`.gitkeep` 占位特判；`audit_architecture` 只以 `apps` 根扫描；`gen_pages` 增加陈旧 `*Page.generated.ts` 检测与生成时清理，承接被移除的 `page-renderer` relations 的契约→renderer 级联；测试夹具全部迁移为 apps-only，并覆盖特殊文件例外、`.gitkeep` 不自动豁免、非 apps tree/dependency/relation 路径拒绝、陈旧 renderer 清理和 repo 真实契约范围断言。

## 后果

- architecture.yaml 只描述 apps 源码；新增/删除 apps 外文件无需改 architecture，`platform.versions` 仍通过独立全仓清单识别 manifest/部署资产漂移。
- 新增规则内常规源码文件（Go 测试、页面 renderer、迁移、locale 等）只需满足所在目录规则，无需改 tree；新增规则外特殊文件必须显式列出并写清用途，禁止通过放宽规则兼容特例。
- 规则外文件不再被 growth 规则「顺带」校验；tree 先负责存在性/声明完整性，growth 负责规则字段合法性与规则语义，relations 负责同源生成组双向完整性，三者职责分离。
- relations 不再检查 contracts→apps 的页面 renderer 级联；该由生成器负责：`gen_pages` 现在在 `-check` 下报告没有页面契约对应的陈旧 `*Page.generated.ts`，生成模式下自动删除，页面契约新增/删除的 renderer 级联仍由 `make gen-pages` / `make gen-check` 保障；architecture relations 只处理 apps 内同源生成物。
