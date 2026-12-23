# 0045 RBAC 三次调整：requirements 三组索引、perm step 与 route permissions

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/rbac.yaml`、`contracts/_meta/platform.rbac.yaml`、`contracts/_meta/feature.pages.yaml`、`contracts/_meta/cap.services.yaml`、`contracts/_meta/cap.http_route.yaml`、`contracts/capabilities/http_route.yaml`、`contracts/platform/protocol/http/middleware.yaml`、`scripts/cmd/internal/check/rbac.go`、`scripts/cmd/internal/check/rbac_test.go`、`scripts/cmd/internal/check/pages.go`、`scripts/cmd/internal/check/services.go`、`scripts/cmd/gen_rbac/main.go`
- 后续：本文取代 [0044](0044-rbac-dynamic-roles-permission-entry-points.md) 中关于 `entry_points`、`role_model`、顶层 `protocols` / `actions` 的结论。
> **后续变更（2026-12-16）**：[ADR 0046](0046-rbac-permission-used-by.md) 取消顶层 `permissions` 的 `min_items`、新增 `permissions[].used_by` 反向索引并去掉 requirements action/service 的值引号；“四种权限类型均被使用”的约束被 0046 取消。`used_by` 随后被 [ADR 0047](0047-rbac-used-count-and-access-storage-used-by-generation.md) 改为 `used_count`（`min_count: 1`）。

## 背景

上一轮 `platform.rbac` 的 `entry_points` 只登记 HTTP operation，权限点没有对应的页面 action step 与 service step 载体；同时 `role_model`、顶层 `protocols` 与顶层 `actions` 都只是声明性词表，没有实际消费方：

- `role_model` 没有运行时代码或数据表承载，`max_inheritance_depth` 配置也因此成为无消费者参数；
- 顶层 `protocols` 只有 `http` 一项，顶层 `actions` 只有四个动作，和实际权限要求（`entry_points`、`cap.http_route.permissions`）之间没有双向约束；
- 页面 action step 与 service step 没有权限类型，权限只能在 HTTP 入口生效；
- `cap.http_route` 的 `permissions` 被移除后，中间件的权限读取来源也失去了声明载体。

## 决策

1. **`entry_points` 改名为 `requirements`，按语义分为三组**（均为 `list<{}>`）：
   - `requirements.actions[]`: `{ action, permissions }`；`action` 是 `feature.pages.<page>.actions.<action>.steps.<step>` 的 step 全限定 ID（必须落到 step）；
   - `requirements.protocols[]`: `{ protocol, permissions }`；`protocol` 是 HTTP operation 全限定 ID（具体到 path 与 method，如 `cap.protocols.http.account.paths.admin.v1.account.post`）；
   - `requirements.services[]`: `{ service, permissions }`；`service` 是 `cap.services.<file>.services.<service>.steps.<step>` 的 step 全限定 ID。
   - 三组的 `permissions` 都是 `set<platform.rbac.permissions.<id>>`，至少 1 项，全部满足（AND）；任一组的 ID 唯一（`unique_key`）。
2. **权限载体新增 perm step**：
   - `feature.pages` 的 `actions.steps.kind` 新增 `perm`：专属字段为 `permissions`（`set`，required，非空，`platform.rbac.permissions.<id>`）与 `when`（沿用 `when` 分支结构，可选）；`perm` step 不得声明 `action` / `operation` / `broadcast` / `views`，`output` 与 `errors` 必须为空；`when` 仅 `kind=when` / `kind=perm` 可用；其它 kind 不得声明 `permissions`。
   - `cap.services` 的 `services.steps.kind` 新增 `perm`：专属字段为 `permissions`（同上）与 `when`（可选）；不得声明 target 字段（`query` / `service` / `queue` / `cron` / `protocol`），`output` 必须为空；`when` 规则同上，其它 kind 不得声明 `permissions`。
   - `cap.http_route` 的 `route_policy` 加回 `permissions`（`required: false`，`set`，非空时 `auth: Bearer`）；省略表示该 route 没有权限要求，`permissions` 非空时该 operation 必须声明 Bearer security 与 Authorization header（既有规则保持）。
3. **authorization 与 permission 中间件共存（不合并、不二选一）**：`platform.protocol.http.middleware.chain` 保留 `authentication`（JWT 验签），并让 `authorization` 与 `permission` 各司其职：`authorization` 负责用户认证与授权主体（校验账号状态、装载用户角色与有效权限集合到请求上下文），`permission` 负责按当前 operation 读取 `cap.http_route` 的 `route_policy.permissions` 做权限验证：为空=无权限要求，非空=全部满足（AND），缺任一权限默认拒绝并返回 403 `platform.errors.base.errors.CommonForbidden`；`auth=None` 的公开路径跳过权限检查。链顺序为 `authentication → authorization → audits → permission`；新增 `permission-middleware` 规则要求三者存在且 `authentication` 在 `authorization` 之前、`authorization` 在 `permission` 之前；`platform.access` 的 audits 顺序约束仍为 `authentication` 之后、`permission` 之前。
4. **双向引用校验**（`permission-requirement-sync`）：
   - `requirements.actions` ↔ `feature.pages` 的 `kind=perm` step；
   - `requirements.services` ↔ `cap.services` 的 `kind=perm` step；
   - `requirements.protocols` ↔ `cap.http_route` 的 `route_policy.permissions`（operation 必须存在且 `auth: Bearer`）。
   - 双向要求：每条 requirement 必须命中真实载体；每个载体必须出现在 requirements；双方的 `permissions` 集合必须完全相等。缺登记、悬空引用或漂移都会被 `make contract-check` 拒绝。
   - 另保留：`permission-code-shape`（`<resource>_<action>`，action ∈ create/read/update/delete）、`permission-catalog`（所有引用命中已声明权限；每个 permission 至少被 requirements 引用）、`permission-coverage`（每个 Bearer 非 GET operation 必须有非空 route permissions）、`permission-step`（perm step 的专属字段/必填 permissions/when 分支规则）。
5. **删除无用声明**：删除 `role_model`、顶层 `protocols`、顶层 `actions` 以及仅服务于它们的 `permission-entry-points` / `role-model` / `rbac-static-roles` 规则；删除配置 `platform.configs.backend.security.roles.max_inheritance_depth`（`role_model` 已无）。权限点目录保留 `permissions[].resource` / `action` 字段，`action` 用 schema enum 固定为 `create/read/update/delete`。
6. **脚本与消费方同步**：`gen_pages` 与 `gen_http_routes` 读取 `requirements.protocols`；`gen_rbac` 按 permissions + requirements 三组输出统计总览；`platform.logs` 的 `step_kind` / `action_step_kind` 枚举加入 `perm`；测试覆盖 `requirements` 双向三组、perm step 与 `permission-coverage`。

7. **边界加固与真实实例**：`checkRbac` / `checkRbacRequirements` 对重复 requirement 目标、空 permissions、重复 permission、`when` 分支未声明 input/非法引用做硬校验并补测试；新增真实 `kind: perm` 实例——`feature.pages.account_list.actions._activate.steps.require_permission` 与 `cap.services.account.services.Update.steps.require_permission`，并同步登记 `requirements.actions` / `requirements.services`。
8. **运行时复核（已证实）**：`apps/api/internal/platform/httpserver/server.go` 与 `apps/api/internal/composition/adminapi/app.go` 当前没有 `authentication` / `authorization` / `permission` 中间件，也没有 `Authorization` / `Bearer` / `permission` 的 Go 实现；因此契约中的权限链尚未运行时落地，不把 `make contract-check` 的通过当作运行时证据。`apps/api/internal/generated/errors_gen.go` 已有 `COMMON_FORBIDDEN` → 10003 / 403 的映射，本次补 `problem_test.go` 的 403 映射断言，并在 `platform.quality.must_test` 登记 `permission_middleware`（status=planned）跟踪实现缺口。

## 否决方案

- **保留 `role_model` 与顶层 `protocols` / `actions`**：没有消费者，任何修改都是无意义的声明；用户已明确认为它们无用，删除并用真实载体（step / route）取代。
- **只在 `requirements` 写权限、不在载体写**：权限要求不落到执行层，无法被中间件或步骤解释器读取；且无法检查载体是否漏配。两侧同时声明并以双向集合相等作为硬约束，漂移才会被校验。
- **只在载体写权限、不建 `requirements` 索引**：无法得到全局「权限入口点」清单，也无法约束新增载体必须登记；与用户「入口点要在这里统计和列举」的要求相反。
- **保留 `entry_points` 旧名字或旧 `operation` 字段**：用户要求改名并要求字段语义为 action / protocol / service；不保留兼容。

## 后果

- 新增任一 `kind=perm` 的页面 step 或 service step，或新增任一非空 `route_policy.permissions`，都必须在 `platform.rbac.requirements` 对应组补一条完全一致的记录；只改一侧会被 `permission-requirement-sync` 报错。
- HTTP 权限要求重新回到 `cap.http_route.route_policy.permissions`，并继续以 operation ID 登记；`permission` 中间件依赖 `authorization` 装载的有效权限并读取该字段。
- 页面与 service 的 `perm` step 的 `when` 复用既有 when 分支（input/description/goto）规则；`permissions` 全集必须同时满足。
- `platform.configs.backend.security.roles.max_inheritance_depth` 被删除；项目若自行实现角色继承深度，需在项目配置中另行定义，不在本契约范围。
- `cap.http_route.permissions`、`kind=perm`、`requirements` 的生成统计均由 `make gen-check` 守护；`requirements.actions` 与 `requirements.services` 各有一条真实实例；其它没有 perm step 的载体仍允许为空列表。
- 运行时缺口：`authorization` / `permission` 中间件与有效权限装载尚未接线，`platform.quality.must_test.permission_middleware`（planned）要求在实现时补 403 测试。
