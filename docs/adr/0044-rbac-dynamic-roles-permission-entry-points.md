# 0044 RBAC 重构：动态角色、权限类型与权限入口点

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/rbac.yaml`、`contracts/_meta/platform.rbac.yaml`、`contracts/capabilities/http_route.yaml`、`contracts/_meta/cap.http_route.yaml`、`contracts/platform/protocol/http/middleware.yaml`、`contracts/platform/configs.yaml`、`scripts/cmd/internal/check/rbac.go`、`scripts/cmd/internal/check/rbac_test.go`、`scripts/cmd/gen_rbac/main.go`
- 后续：本文取代 [0032](0032-platform-contract-consolidation.md) 关于 `platform.rbac` 的角色列举与权限入口位置的结论，也取代 0001/0018/0028/0035 中把权限要求写在 `cap.http_route.permissions` 的说法。

> **后续变更（2026-12-16）**：[ADR 0045](0045-rbac-requirements-perm-step-and-route-permissions.md) 已将 `entry_points` 改名并重组为 `requirements.{actions,protocols,services}`，删除 `role_model` 与顶层 `protocols` / `actions`，并恢复 `cap.http_route.permissions` 与 `permission` 中间件。本文该部分仅作历史记录。

## 背景与问题

1. **静态角色自相矛盾**：旧 `platform.rbac` 把 `admin` / `operator` / `viewer` / `auditor`、`default_role` 与 `boundaries.wildcard.allowed_for` 写死在契约中。角色本应由项目决定，且后续是运行时可增删改的数据；每加一个角色或改一次继承都要修改契约并重新验收。`role-inheritance` / `role-permissions` 只能校验这份静态清单，无法约束真实运行时的角色数据。
2. **权限要求与权限词表分离**：权限点目录在 `platform.rbac.permissions`，但「哪个入口需要哪个权限」分散在 `cap.http_route.permissions`，没有一处列举全部权限入口；`cap.http_route` 同时承担认证与鉴权，无法回答「有哪些入口可以被权限覆盖」。
3. **权限动作类型粗糙**：`naming.actions` 只有 `read/write/delete/manage`，`write` 同时表达创建与修改，无法对「创建入口只能要求 create 权限」这类规则做机检；通配 `*` 只通过静态 `admin` 角色放行，角色去掉后该规则也没有宿主。
4. **缺少评估语义**：多权限是 AND 还是 OR、默认允许还是拒绝、多角色是并集还是交集、无默认角色时主体权限是什么，都没有声明。

## 决策

1. **角色退出契约，只保留角色模型**：删除 `roles`、`default_role`、`boundaries.wildcard.allowed_for` 以及 `role-inheritance` / `role-permissions` 两个静态角色规则。新增 `role_model`：
   - `storage: dynamic`、`source: project`：角色是项目运行时数据，可动态增删改；`fields` 固定为 `id` / `name` / `description` / `enabled` / `permissions` / `inherits`，`id_pattern` 必须是整体锚定的正则；
   - `constraints` 用单值枚举写死「不是可配置开关」的策略：`wildcard: forbidden`、`unknown_permission: reject`、`self_inheritance: forbidden`、`inheritance_cycle: forbidden`、`default_role: none`、`implicit_assignment: forbidden`、`grants: union`、`requirement: all`、`default_decision: deny`、`explicit_deny: forbidden`、`superuser_bypass: forbidden`、`delete_when_assigned: forbidden`、`change_effect: next_request`；
   - 最大继承深度不写值，`inheritance_depth_ref` 必须等于 `platform.configs.backend.security.roles.max_inheritance_depth`，并由 checker 要求该参数存在；
   - 新增 `rbac-static-roles`：扫描 `contracts/**/*.yaml`，出现任何 `platform.rbac.roles.*` 静态角色引用即报错。
2. **定义权限动作类型（增删改查）**：`actions` 固定声明 `create`（绑定 `post`）、`read`（`get`）、`update`（`post` / `put` / `patch`）、`delete`（`delete`）及各自 `http_methods`。`permissions[].action` 只能命中 `actions`，入口点的 HTTP method 必须命中对应 action 的 `http_methods`。
3. **权限点目录按 CRUD 重命名并去重**：旧 `*_write` 按语义拆成 `*_create` / `*_update`；删除无入口消费的 `audit_read`、`role_manage`，新增 `audit_create`。共 14 个权限点，全部必须被至少一个 `entry_points` 引用；每个 action 必须被至少一个 permission 使用；入口点引用的 permission 必须存在。
4. **权限入口点集中登记在 `platform.rbac.entry_points`**：
   - 每个受保护 HTTP operation 恰好一条 `{ protocol, operation, permissions }`；`protocol` 必须命中 `protocols`（当前仅 `http`），`operation` 必须是以 `cap.protocols.<protocol>.` 开头的已声明 operation 且 `cap.http_route` 的 `auth` 为 `Bearer`；
   - `cap.http_route` 只保留 `auth`（Bearer/None），删除 `permissions` 字段；
   - `permissions` 是必须全部满足的 AND 集合（`requirement: all`），至少一项，不得使用通配；
   - `permission-coverage`：每个 `auth=Bearer` 且 method 非 `get` 的 HTTP operation 必须有且仅有一个入口点；`auth/me` 是唯一只认证不鉴权的 GET operation；
   - 当前 31 个权限入口点全部列举在契约中，并由 `make gen-rbac` 生成 `docs/contracts/generated/rbac.md` 统计视图。
5. **评估与授权边界**：默认拒绝；多角色权限取并集；没有默认角色与隐式角色分配；不允许显式拒绝规则；角色被分配时禁止删除；角色/继承/权限变更在下一请求生效。资源级（行级/归属）权限仍只在 `feature.flows` 的 rules 中声明，权限点只表达功能授权。
6. **脚本与消费方同步**：`checkRbac` 重写为上述规则并新增 `checkRbacEntryPoints`（在 HTTP operation 装载后执行）；`gen_pages` / `gen_http_routes` 改为读取 `platform.rbac.entry_points`；场景的 `actor.role`（静态角色 ID）删除并改由 `actor.permissions` 的权限点表达，协议/页面场景的 `actor.permissions` 按入口点重新计算；`acceptance` 与 e2e 的 `X-Acceptance-Role` 注入删除；`contractid.RoleID` 删除；`contract_new` 的 `cap.http_route` 脚手架不再生成 `permissions`。

## 否决方案

- **在契约里保留一份示例角色并允许项目覆盖**：角色仍有两份真相源，静态定义和动态数据会漂移。
- **权限要求继续留在 `cap.http_route.permissions`，RBAC 只做索引**：需要双向对账维护两份列表；入口点也无法用一处遍历。权限是 RBAC 的职责，认证方式才是路由注册表的职责。
- **保留 `*_write` 兼容别名，或保留通配 `*` 规则**：违反「不用兼容旧版本」；通配与角色解耦后只会重新制造“谁都能改”的隐式授权，`wildcard: forbidden` 直接关掉。
- **为角色建 data 表并在契约中生成 DDL**：本轮只重构 RBAC 契约，不替项目决定角色数据模型；运行时角色存储由项目实现，契约通过 `role_model` 约束形状与语义。
- **把「默认拒绝 / 并集 / 下一请求生效」当作已由 CI 保证的运行时事实**：当前仓库没有 RBAC 运行时实现；这些是契约对实现的硬性要求，只有静态声明与字符检查由 `make contract-check` 保证，运行时行为仍需实现与测试。

## 后果

- 任何受保护 HTTP operation 的权限要求只能写在 `platform.rbac.entry_points`；新增 `Bearer` 非 GET operation 未登记入口点会被 `permission-coverage` 拒绝；修改 method 与 action 不匹配会被 `permission-entry-points` 拒绝。
- 所有旧权限 ID（`*_write`、`audit_read`、`role_manage`）不兼容保留：场景、鉴权中间件与消费方必须使用新的 `*_create` / `*_update` / `audit_create`；历史审计记录里的旧权限字符串需要项目自行迁移。
- 角色数据不再由契约声明。项目须在自己的存储中实现 `role_model.fields` 与 `role_model.constraints`；本仓库的 `make contract-check` 不能检查数据库中的角色记录，只能阻止契约重新写入静态角色。
- `docs/contracts/generated/rbac.md` 成为权限类型、权限点目录与权限入口点的唯一人读统计视图；`make gen-check` 会阻止它过期。
