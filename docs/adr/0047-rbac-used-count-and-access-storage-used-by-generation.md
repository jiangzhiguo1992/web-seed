# 0047 RBAC used_count、min_count 与 access storage.tables.used_by 自动生成

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/rbac.yaml`、`contracts/_meta/platform.rbac.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/rbac.go`、`scripts/cmd/internal/check/validate.go`、`scripts/cmd/internal/graph/rbac.go`、`scripts/cmd/internal/graph/access.go`、`scripts/cmd/gen_rbac/main.go`
- 后续：本文取代 [0046](0046-rbac-permission-used-by.md) 中 `permissions[].used_by` 与 requirements 条目 ID 反向索引的结论；`permissions` 取消 `min_items` 的结论保留。

## 背景

- `permissions[].used_by` 保存完整 requirements 条目 ID，列表长且目标是“被用了多少次”的汇总信息；需求改为统计整数 `used_count`。
- 通用 schema 没有 `min_count` 关键词；要把“至少使用 1 次”表达为字段约束，需要在 `_meta` 字段模型与实例校验中补上整数计数下限。
- `platform.access` 的 `storage.tables.used_by` 是 `audits[].table` 的反向集合，当前手写且由 checker 双向校验，但没有生成器写回，容易漂移。

## 决策

1. **RBAC `permissions[].used_by` 改为 `used_count`**：
   - 类型 `integer.32`，`required: true`、`generated: true`、`write: forbidden`、`min_count: 1`。
   - 值等于 `requirements.actions` / `requirements.protocols` / `requirements.services` 三组所有条目的 `permissions` 中引用该权限全限定 ID 的次数；重复引用按出现次数计数（重复本身仍由既有 schema/checker 报错）。
   - 删除 `used_by` 字段、`permission-used-by` 规则与 `RBACRequirementID` helper；不兼容旧 `used_by`。
2. **新增通用 `min_count` 约束**：只允许 integer 叶子；值必须是非负整数；实例校验按整数值检查最小计数（`schema.range`）；`_meta` 中 `types` 字段携带 `min_count` 视为冲突；`contract-new` 放宽 generated 字段时同时清空 `MinCount`。
3. **checker 规则 `permission-used-count`**：对每个 permission 计算三组 requirements 中的引用次数，与 `used_count` 严格相等；缺失/错误值给出期望值与实际值。`min_count: 1` 另由通用 schema 校验兜底。
4. **`gen-graph` 负责 `used_count` 写回与对账**：`loadPermissionUsedCount` 扫描 requirements 计数；`Snapshot.Write` 写回；`Snapshot.Check` 报告漂移；支持空 `permissions`（`[ ]` 或 `[]`）且不写文件。
5. **`platform.access` 的 `storage.tables[].used_by` 自动生成**：字段在 `_meta` 标记 `generated: true`、`write: forbidden`；`gen-graph` 从 `audits.backend/frontend[].table` 计算 table → 排序 audit id 集合，写回 block list 并做漂移校验；`access-audit-storage` 继续对账 `audits[].table` 与 `used_by`。
6. **边界复核（已证实）**：重点覆盖 requirements 删除（计数降到 0）、目标改名（计数不变）、同一 requirement 内重复 permission（按出现次数累计）、重复 requirement 目标（按两条计数）、权限目录为空（不产生写回）；对应 `graph` 测试。

## 影响

- 修改 requirements 三组 permissions 后必须运行 `make gen-graph`（已包含在 `make gen`）；否则 `permission-used-count` / `gen-check` 会报错。
- `permissions: []` 仍合法；每条 permission 的 `used_count >= 1`，不被任何 requirement 引用的权限直接使 contract-check 失败。
- `storage.tables[].used_by` 只能由 `gen-graph` 更新；手工改动会被 `gen-graph -check` 与 `access-audit-storage` 发现。
