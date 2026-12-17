# ADR 0056：architecture 规则域覆盖隐式子目录，.gitkeep 退出契约，relations 支持目录与模板通用映射
- 2026-12-17 后续变更：[ADR 0058](0058-platform-architecture-apps-scope-final.md) 重申 architecture 只负责 apps 目录，移除所有 apps 外 relations（含目录/模板示例仅作历史记录）；`{name}` 通配文件模板与规则域机制保留

- 状态：部分被 ADR 0057 取代（保留规则域覆盖隐式子目录、`.gitkeep` 退出契约、relations 仓库级等结论；目录对端点改为 `{name}` 通配文件模板）
- 2026-12-17 后续变更：[ADR 0057](0057-platform-architecture-wildcard-file-relations.md) 将 relations 的目录端点改为 `{name}` 通配文件模板（目录不再是合法端点），并修正规则域在显式特殊目录处的边界；本文目录镜像相关描述仅作历史记录
- 日期：2026-12-17
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/audit_architecture/main.go`、`scripts/cmd/internal/check/architecture_contract_test.go`

## 背景

ADR 0055 仍有三个不符合实际使用方式的问题：

1. tree 把 `apps/api/internal/modules` 下的 `account` 等按 module 派生的目录显式列出；模块随 registry 增长，若每个模块都要登记，tree 会成为重复的模块清单。用户要的是 tree 只定义一次地基性特殊节点，范式化文件/目录在所在目录的 `file_naming`/`file_formats`/`dir_naming`/`dir_file_formats` 规则中写明，新增普通文件或按规则派生的目录不再修改 tree。
2. `.gitkeep` 是版本控制占位文件，不是架构节点；它不应进入 tree，也不应参与任何规则统计/校验（显式声明应报错，实际存在应被忽略）。
3. relations 被错误收敛成只允许 apps 内文件；真实架构关系包含仓库级的一对一映射（如 `contracts/data/tables` ↔ `contracts/data/entities`），不可能逐个文件列举，也不只是文件↔文件关系，还可以是目录↔目录镜像和带 `{name}` 的路径模板映射。

## 决策

1. **规则域（rule zone）扩展为文件 + 子目录**：
   - `can_create_files=true`：未显式声明且同时命中 `file_naming` 与 `file_formats` 的真实文件成为隐式文件节点（默认 `kind=file`、`fixed=false`、`ignore=none`、`public=true`）。
   - `can_create_dirs=true`：未显式声明且命中 `dir_naming` 的真实子目录成为隐式目录节点（默认 `kind=dir`、`fixed=false`、`ignore=none`、`public=true`），并在其整棵隐式规则域内递归按同一 `dir_naming` 校验子目录、按 `dir_file_formats` 校验隐式文件格式。隐式目录/文件不声明自身 props，growth 跳过它们的字段必填校验。
   - 显式声明的文件/目录仍是规则外的特殊节点（地基配置、入口、固定生成物、固定名称聚合文件、单测辅助等），不受父目录规则约束。
   - 全部子目录不再强制显式枚举；规则外的未声明子目录/文件由 `architecture-tree` 报错。`.gitkeep` 在隐式展开、tree 存在性校验、growth、relations 文件扫描与 audit 中全部跳过；tree 中显式出现 `.gitkeep` 节点报错。
   - 当前实装：`apps/api/internal/modules` 仅保留目录节点，配置 `dir_naming: ^[a-z][a-z0-9_]*$` 与 `dir_file_formats: [.go]`，`account` 及后续模块目录/其中 `.go` 文件均隐式覆盖；`apps/web/admin/src/app`、`features`、`pages` 与 `shared/{api,lib,ui}` 也改为规则优先（删除占位子目录/显式列出规则文件），tool/页面组件按 PascalCase Vue 或 snake/kebab TS 命名隐式覆盖。
2. **relations 改为仓库级通用映射**：
   - `primary` / `mapped` 可为仓库相对的字面文件路径、目录路径或含 `{name}` 占位符的文件路径模板；`mapped` 仍为非空去重单行 flow 列表。
   - **目录对**：primary 目录与每个 mapped 目录按相同相对路径一一镜像文件（忽略 `.gitkeep`）；primary 目录存在而 mapped 目录缺失报缺失；primary 缺失而 mapped 目录存在报孤儿；逐文件双向比较，缺失/孤儿按文件报出（如 tables↔entities、errors↔i18n、services↔queries、http protocols↔http scenarios、services↔table scenarios）。
   - **文件路径模板**：按 primary 模板匹配仓库真实文件并渲染 mapped 模板，支持 `{name:pascal|camel|snake|kebab}` 可逆大小写变换，用于页面契约 ↔ 页面 renderer 这类不同目录/命名变换的批量映射；保留逆推候选与冲突检测。
   - **字面文件对**：保留 apps 内同源生成物级联（gen-model/gen-db/gen-errors/gen-styles/gen-pages 聚合/gen-widgets）与孤立关系。
   - 关系解析不再依赖 apps tree：按模板静态目录/仓库真实文件扫描（跳过 `.gitkeep` 与本地产物目录），因此 contracts 目录关系与跨 apps/contracts 的模板映射都可校验。
   - 恢复 `table-entity`、`error-i18n`、`service-query`、`http-protocol-scenario`、`service-scenario`（目录镜像）与 `page-renderer`（路径模板）六条 relations；原 `gen_pages` 的陈旧 renderer 检测/清理仍保留作为额外保障。
3. **tree/dependencies 仍只约束 apps**：根节点必须为 `apps`；dependencies id 必须是 apps 内目录 path ID，但允许引用由 `dir_naming` 隐式覆盖的目录（如 `apps/api/internal/modules/account`）。`platform.versions` 仍使用独立 `repoManifestFiles` 全仓清单。
4. **测试与审计同步**：检查器/审计均按规则域展开隐式目录并忽略 `.gitkeep`；新增隐式模块目录、隐式目录规则、目录镜像 relations、repo 级模板 relations、`.gitkeep` 忽略与禁止显式声明的测试；audit_architecture 对规则外条目给出显式声明建议。

## 后果

- 新增规则内模块目录、源码文件、页面组件、测试/工具模块通常无需修改 `platform.architecture`；只有新增地基性特殊文件/目录或新的规则域才改 tree。
- `.gitkeep` 完全退出契约视野：可自由增删而不触发 tree/audit 漂移。
- relations 覆盖仓库级目录一对一镜像与模板映射，不再因文件数量增长而膨胀；目录镜像按同名相对路径约定，改名映射使用模板。
- tree 的规则检查更严格：未命中规则的未声明文件/子目录由 tree 报错；显式特殊节点须写清 description，规则不因个别特例被放宽。
