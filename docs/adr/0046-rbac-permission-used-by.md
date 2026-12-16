# 0046 RBAC：permissions 允许为空、`used_by` 反向索引与 requirements ID 路径

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/rbac.yaml`、`contracts/_meta/platform.rbac.yaml`、`scripts/cmd/internal/check/rbac.go`、`scripts/cmd/internal/contractid/contractid.go`、`scripts/cmd/internal/graph/rbac.go`、`scripts/cmd/gen_rbac/main.go`
- 后续：本文调整 [0045](0045-rbac-requirements-perm-step-and-route-permissions.md) 中 `permissions` 的最小条数、`permission-catalog` 的权限类型覆盖约束与 `permissions[]` 字段结构。
> **后续变更（2026-12-16）**：[ADR 0047](0047-rbac-used-count-and-access-storage-used-by-generation.md) 将 `permissions[].used_by` 改为自动生成的 `used_count`（`min_count: 1`），并删除 requirement ID 反向索引；本文其他结论（取消 min_items 等）保留。

## 背景

- 顶层 `permissions` 被 `min_items: 1` 强制为非空，无法声明“已有 RBAC 契约骨架、但尚未登记任何权限点”的项目。
- `permissions` 只能单向被 `requirements` 引用，无法直接从权限点看到“这个权限被哪些 requirements 使用”。
- `requirements.actions[].action`、`requirements.services[].service` 的值本身是纯标量，不需要引号包裹。

## 决策

1. **取消顶层 `permissions` 的 `min_items`**，允许 `permissions: []`；同时移除“每种权限 action 类型必须至少被一个 permission 使用”的约束，否则空权限目录仍会被 checker 拒绝。`permissions` 非空时，每条 permission 的 `used_by` 仍必须非空（`min_items: 1`）。
2. **`requirements` 条目 ID 路径**统一定义为：
   - `platform.rbac.requirements.actions.<action>`
   - `platform.rbac.requirements.protocols.<protocol>`
   - `platform.rbac.requirements.services.<service>`

   由 `contractid.RBACRequirementID(group, target)` 生成，其中 `target` 是该条目 `action` / `protocol` / `service` 字段的完整值。
3. **`permissions[].used_by` 新增反向索引**：字段类型 `set<平台要求条目 ID>`，`required: true`、`unique: true`、`min_items: 1`、`generated: true`、`write: forbidden`。每个 permission 的 `used_by` 必须精确等于所有在其 `permissions` 中包含该权限的 `requirements` 条目 ID 集合；由 `gen-graph` 写回，`permission-used-by` 规则与 `gen-graph -check` 双向守护，禁止手改。
4. **去掉引号**：`requirements.actions[].action` 与 `requirements.services[].service` 的值改为无引号标量；`requirements.protocols[].protocol` 因含 `{id}` 路径仍保留引号。
5. **脚本同步**：`gen-graph` 扫描 `platform.rbac` 的 requirements，计算 permission → requirement 入边并写回 `used_by`；checker 新增 `permission-used-by` 规则；`gen_rbac` 的权限点表输出 `used_by` 列。旧的 `permissions` item 只含 id/resource/action/description 的格式不再兼容。

## 影响

- 修改 `requirements` 中任意条目的 `permissions` 后，必须运行 `make gen-graph`（`make gen` 已包含）重新生成 `permissions[].used_by`；否则 `permission-used-by` / `gen-check` 会报错。
- `permissions` 为空时只允许 requirements 也为空；只要 requirements 引用了 permission，仍按 `permission-catalog` 报未声明。
- `permission-catalog` 不再要求 create/read/update/delete 四种类型全部出现。
