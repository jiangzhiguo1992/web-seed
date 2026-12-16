# ADR 0053：platform.architecture 的 props 收敛、模式化级联映射与单向依赖树

- 状态：已采纳（取代 ADR 0052 中节点平铺字段、显式 sources/targets relations 与四集合 dependencies 的模型）
- 日期：2026-12-16
- 2026-12-16 后续变更：[ADR 0054](0054-platform-architecture-compact-tree-and-directory-deps.md) 将开放目录改为隐式文件枚举、mapped 改为单行 flow 列表、dependencies 去掉 props/imports 并限定目录级；本文全量文件枚举与 imports 细节仅作历史记录
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/internal/check/architecture_dependencies.go`、`scripts/cmd/internal/check/architecture_contract_test.go`

## 背景

全量 tree 落地后，节点字段有十余个平铺键，单个文件/目录就要占多行，契约文件高度迅速膨胀；relations 用 `sources`/`targets`/`source` 逐个列出文件与目录，并在 `kinds` 中混放 `derives`/`associates`/`cascade_delete`/`cascade_update` 与 `command`/`cardinality`。一旦仓库有几千个文件，级联关系需要手写几千个 path ID，维护成本与遗漏率都不可接受。dependencies 虽然按 target 分区，却用 `depends_on`/`depended_by`/`forbidden_depends_on`/`forbidden_depended_by` 四组数组重复表达本可单向确定的依赖关系。

## 决策

1. **tree 节点只保留 `id` / `props` / `children`**。`props` 承载 description/kind/fixed/ignore/public 与目录增长字段，且必须在 YAML 中写成单行 flow mapping `{ ... }`；`kind` 与 `ignore` 的值不加引号（description 继续双引号）。删除 `role`、`max_files`、`max_dirs`：`role` 的可推导职责（`.gitkeep`、ignore 子树、契约路径）已由路径/ignore/kind 表达，数量硬上限与目录增长规则重叠且难以维护。checker 新增样式校验并用 `architecture-tree` 规则报告违反。
2. **relations 只描述模式化级联映射**。每项只有 `id` / `description` / `primary` / `mapped`：`primary` 是权威侧文件路径模板，`mapped` 是跟随它的路径模板列表。模板用 `{name}` 占位符批量覆盖同类文件；`mapped` 支持 `{name:pascal|camel|snake|kebab}` 可逆大小写变换，占位符集合必须与 primary 一致。无占位符的字面路径只允许用于孤立/特殊关系。删除 `kind`/`kinds`、`sources`/`targets`/`source`、`command`、`cardinality`。checker 双向校验完整性：primary 存在而 mapped 缺失时报错要求按 primary 重建；primary 缺失而 mapped 仍在 tree 或磁盘时报错要求跟随 primary 删除。现有页面 renderer、表↔实体、错误↔i18n、服务↔查询、协议↔场景、服务↔表场景关系均用模式声明。
3. **dependencies 改为单向依赖树（森林）**。节点同样是 `id` / `props` / `children`；`id` 直接是 tree 的目录/文件 path ID（删除 `target`），`props` 只保留 `description`/`imports`/可选 `forbidden_imports`。`children` 是依赖父节点的下一层，节点只能依赖自身与祖先链节点（父节点是唯一直接依赖下层、祖先可传递），父节点不得反向依赖子节点，兄弟/后代/其它树根互不可依赖；未列出的边一律禁止。删除 `depends_on`/`depended_by`/`forbidden_depends_on`/`forbidden_depended_by`。受管源码仍按最长匹配 `id` 归属作用域并必须全覆盖；外部 import 仍按该作用域的 `imports`/`forbidden_imports` 白名单校验。
4. 契约 `schema_version` 固定为 1（全仓契约统一约定），不保留任何旧字段兼容分支；同步 checker、audit_architecture、规则文本、测试与平台文档。

## 后果

- `architecture.yaml` 高度显著降低（每个节点固定 2 行左右），新增同类文件无需再逐条写 relations 或修改依赖数组，只需按模板命名并同步 tree 节点。
- 级联关系由「作者枚举」变为「checker 双向推导」：删除 primary 后未删 mapped 会直接失败；mapped 被误删但 primary 仍在会提示重建。
- 依赖方向成为树上的祖先关系：想新增允许依赖必须把依赖方挂到合适父节点下，不能靠追加数组旁路；但一条链上的传递依赖会被祖先关系一并允许，单条边的收紧需通过调整树结构完成。
