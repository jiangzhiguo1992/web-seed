# ADR 0052：platform.architecture 改为全量文件目录树 + 关系 + 依赖约束

- 状态：已采纳（取代 ADR 0048 的 layout/dependencies 双契约模型，并取代 ADR 0027 中关于目录增长与代码落点的部分）
- 2026-12-16 后续变更：[ADR 0053](0053-platform-architecture-props-cascade-dependency-tree.md) 将节点收敛为 id/props/children、relations 改为模式化级联映射、dependencies 改为单向依赖树；本文节点平铺字段、显式 relations 与四集合 dependencies 仅为历史记录
- 日期：2026-12-16
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/internal/check/architecture_dependencies.go`、`scripts/cmd/internal/check/architecture_contract_test.go`

## 背景

旧模型把仓库布局拆成 `platform.architecture.layout`（root 白名单、fixed 列表、ignore glob、modules.root、open/closed zones、relations）与 `platform.architecture.dependencies`（go/web layers、may_use、packages、forbidden_imports）两份契约。它存在三个问题：

1. 布局规则分散在 root / fixed / ignore / zones / modules / dependencies 六处，同一路径要在多个列表中出现；AI 新增或移动文件时容易漏改其中一处。
2. `zones` 的 glob 只描述“允许创建什么”，不描述“当前真实存在什么”；`modules.root` 的目录登记与 `platform.registry.modules` 分属两处。
3. 依赖按 glob 分层，文件级例外需要用 `exclude` 拆单文件层，规则绕且无法表达级联/派生关系的方向与源头。

## 决策

1. 删除 `contracts/platform/architecture/` 目录与两份旧 `_meta`，只保留单例 `platform.architecture`：实例 `contracts/platform/architecture.yaml`，字段规范 `_meta/platform.architecture.yaml`。
2. `tree` 用递归节点（`nodes.entry`）列出仓库全部文件与目录；节点字段：`id`（真实 basename）、`description`、`kind`、`fixed`、`ignore: none|git|ai|all`、`public`、`role`；目录另有 `can_create_files` / `file_naming` / `file_formats`、`can_create_dirs` / `dir_naming` / `dir_file_formats`、可选 `max_files` / `max_dirs` 与 `children`。旧 root / fixed / ignore / modules / zones 的语义折叠进节点或 tree 全量校验收中。checker 遍历真实文件系统，未声明或缺失条目、kind 不符、忽略/fixed/role 冲突、目录增长命名/格式/数量约束不满足全部报错。
3. `relations[]` 改为 `id` + `description` + `kinds` + `sources` + `targets` + 可选 `source` / `command` / `cardinality`；`kinds` 支持 `derives`、`associates`、`cascade_delete`、`cascade_update`；路径一律通过树 path ID 指向，不再写 glob。
4. `dependencies[]` 改为 `id` + `description` + `target` + `depends_on` / `depended_by` / `forbidden_depends_on` / `forbidden_depended_by` + `imports`（+ 可选 `forbidden_imports`）。受管源文件按最长 `target` 归属，checker 解析真实 Go AST 与 TS/JS/Vue import，校验依赖白名单/黑名单、外部库 `imports` 白名单与跨目录 `public` 访问链。`platform.versions` 的覆盖检查改扫 `dependencies[].imports`。
5. 同步 `contracts/index.yaml`、checker rule ID、规则测试映射、README / playbook / docs / `scripts/check-docs.sh`，不保留旧契约 ID 或字段的兼容分支。

## 后果

- 新增/移动/删除任何文件或目录都必须修改 `tree`，并在父目录 `can_create_*` 约束内；`contract-check` 会校验 tree 与实际文件系统完全一致。
- 单文件依赖例外通过更精确的 `target` 覆盖（最长路径优先），无需 exclude 或拆层。
- `ignore=git/all` 的本地生成物仍可在 tree 中作为 `role: local` 节点出现，并在 relations 中作为派生目标引用。
