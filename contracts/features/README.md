# 功能契约（features）

> 功能 = 用户可感知的业务操作 + 页面规格 + 可执行验收。描述“业务 kind 如何闭环、页面上有哪些元素与动作、点击触发哪个 HTTP operation、每一步如何验收”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述组件树、像素布局与样式**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 路由、菜单、布局、页面级权限 | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | 查询数据源、元素布局、动作调用、字段、四态、筛选、分页、文案 | 页面骨架、query 类型、表单校验、测试骨架 |
| `flows/<flow>.yaml` | 业务 kind 闭环（journey）、UI 入口、HTTP operation 绑定、流程内嵌规则 | 页面动作编排、规则校验、E2E 骨架 |
| `scenarios/http/<file>.yaml` | 多步骤 HTTP 验收：请求 → 响应 → 持久数据差异 | `contracts/generated/scenarios/http.yaml` |
| `scenarios/pages/<file>.yaml` | 多步骤页面验收：页面动作 → 页面状态 → 持久数据差异 | `contracts/generated/scenarios/pages.yaml` |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，由 `kinds[].rules` 引用。`cap.services` 仍通过 `step.rules` 引用 `feature.flows.<flow>.<rule>`；`implemented_by` 由 `gen-graph` 反向写回。

## 2. 引用方向

```
features.scenarios ──flow/kind/rules──> features.flows
features.scenarios ──operation──> cap.protocols.http
features.scenarios ──page/action──> features.pages
features.scenarios ──data.*（仅 scenarios 允许）──> data.tables
features.flows ──ui.page/action──> feature.pages
features.flows ──api──> cap.protocols.http
features.flows ──kinds[].rules──> 本 flow 的 rules
features.flows.rules ──entity──> data.entities
features.pages ──data/actions.calls──> cap.services + cap.protocols.http
features.pages ──layout──> 本页 fields / actions / data / copy
features.pages ──available_when──> cap.lifecycles / feature.flows.rules
cap.services ──kind=logic|when──> feature.flows.rules
```

- `features.scenarios` 是唯一允许引用 `data.tables.*` / `data.queries.*` 的 features 子目录：验收需要精确断言持久化结果。
- `features.flows` / `features.pages` 不得引用持久化对象；页面只能通过 `cap.services` 取数据。
- `features.flows.rules.constraint.entity` 可以引用 `data.entities.*`（业务主体），但不得引用表/查询/存储。

## 3. flow：kind + journey

```yaml
id: feature.flows.account
journey: [ browse, create, view, update, activate, suspend, delete ]
kinds:
  - id: activate
    summary: "激活或解封账号"
    ui:
      - { page: feature.pages.account_detail, action: activate }
      - { page: feature.pages.account_list, action: activate }
    api: [ cap.protocols.http.account.activate ]
    rules:
      - feature.flows.account.activate_requires_pending_or_suspended
rules:
  - id: feature.flows.account.activate_requires_pending_or_suspended
    kind: policy
    summary: "..."
    decision: [...]
    implemented_by: [ cap.services.account.activate ]   # gen-graph 写回
    verified_by: [ scenario.http.account.create_then_activate ]
```

硬约束：

- `journey` 必须恰好覆盖全部 kind 一次；kind id 在本流程内唯一。
- 每个 kind 必须有非空 `api`；`ui` 可选，但一个 kind 可以列出多个页面入口。
- 有 `ui` 时，`api` 必须等于全部 UI 动作 `calls[].operation` 的集合；无 `ui` 时由 `api` 直接定义。
- 同一页面动作只能归属一个 kind；所有带 `calls` 的页面动作必须被某个 kind 认领。
- 所有 `used_by` 包含页面的 HTTP operation 必须至少出现在一个 kind 的 `api` 中。
- 每条规则必须被至少一个 kind 引用；kind 规则的 `implemented_by` 至少有一个 service 必须在 kind 的 `api` 调用闭包内；`kind=constraint` 必须有可判定的 `entity/field/op/value`；`invariant` 必须有 rulesdsl `assert`；`policy` 必须有非空 `decision`。
- 非 `call` 的 `decision.target` 必须先在 `policy_targets` 注册。
- `policy` / `invariant` 必须有 `verified_by`：指向 `scenario.http.*` / `scenario.pages.*` 的某个步骤 `rules`，或测试文件；否则 `contract-check` 报 `flow-rule-verified`。

## 4. page：数据源 + 动作 + 元素布局

```yaml
data:
  list:
    capability: cap.services.account.list
    operation: cap.protocols.http.account.list   # 必填；service 一致且本页在 used_by
actions:
  suspend:
    calls:
      - capability: cap.services.account.suspend
        operation: cap.protocols.http.account.suspend
        params:
          id: { from: row.id, type: _types.basics.id, required: true }
          reason: { from: form.reason, type: _types.basics.string, required: true }
    permission: platform.security.permissions.account_write
    available_when: { transition: cap.lifecycles.account.transitions.suspend }
    on_error: [ { error: "platform.errors.ACCOUNT_ILLEGAL_TRANSITION", ui: "toast" } ]
layout:
  - { id: account_table, region: body, kind: table, fields: [ number, status ], data: list, actions: [ activate, delete ] }
  - { id: suspend_form, region: body, kind: form, fields: [ reason ], action: suspend, source: row }
```

元素 kind：

| kind | 必需 | 语义 |
|---|---|---|
| `field` | `field` | 单字段展示 |
| `form` | `fields`、`action` | 表单；可带 `actions` 辅助按钮；`source: page|row` |
| `table` | `fields`、`data` | 表格；`actions` 为行动作 |
| `detail` | `fields`、`data` | 详情字段组 |
| `button` | `action` | 独立动作按钮 |
| `filters` | — | 页面筛选项容器 |
| `pagination` | `data` | 分页器 |
| `copy` | `field: title|description` | 静态文案 |

硬约束：

- `layout` 非空；元素 id 唯一；`region` 只允许 `header/toolbar/body/aside/footer`。
- 每个 `fields[]` 必须被至少一个元素放置；每个 action 必须被恰好一个 form/button/table 绑定；每个 data key 必须被至少一个 table/detail/pagination 消费。
- `form.*` 参数必须由绑定 form 的 `fields` 覆盖；`row.*` 参数必须来自 table 行动作或 `source: row` 的 form。
- table/detail 的列必须由对应 data 的 service 返回。
- 本页 `used_by` 中的每个 GET operation 必须被某个 `data.operation` 绑定，每个非 GET operation 必须被某个 action call 绑定。
- `on_error` 的错误码必须是该动作某次 call 的 operation 业务错误码；`invalidates` 只能引用本页 `data` key。
- `view_states` 四态（loading/empty 或 idle/error/forbidden）缺一不可；`view_states.*.action` 必须是本页动作。
- `from` 只允许 `query` / `route.params` / `form` / `row` / `device` / `user` / `page` / `auth` 前缀。
- 页面不得展示 secret 字段；只有输入字段可以声明 `secret: true`。

**不约束**：像素坐标、间距、颜色、动画、组件复用。位置只到 `region + 元素顺序`；视觉由 `platform/design/tokens.json` 与实现决定。

## 5. scenario：两类、多步骤、绑定 kind

HTTP：

```yaml
id: scenario.http.account
scenarios:
  - name: create_then_activate
    flow: feature.flows.account
    actor: { anonymous: false, permissions: [ platform.security.permissions.account_write ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        kind: create
        operation: cap.protocols.http.account.create
        rules: [ feature.flows.account.number_format ]
        when: { body: { number: "A-002", nickname: "Bob", user_id: null } }
        then: { response: { status: 201 }, db: { added: {...}, changed: {}, removed: {}, unchanged: strict }, events: [ cap.events.account.created ] }
      - id: activate
        kind: activate
        operation: cap.protocols.http.account.activate
        when: { path: { id: 1001 } }
        then: { response: { status: 200 }, db: { added: {}, changed: {...}, removed: {}, unchanged: strict } }
```

页面：

```yaml
id: scenario.pages.account
scenarios:
  - name: create_success
    flow: feature.flows.account
    actor: { anonymous: false, permissions: [ platform.security.permissions.account_write ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        kind: create
        page: feature.pages.account_create
        action: submit
        input: { number: "A-101", nickname: "Carol" }
        then:
          route: feature.routes.account_detail
          db: { added: {...}, changed: {}, removed: {}, unchanged: strict }
```

硬约束：

- 每个步骤的 `kind` 必须属于 `flow`；HTTP 步骤的 operation 必须是该 kind 的 `api`；页面步骤的 page/action 必须是该 kind 的 UI 入口。
- 步骤 `rules` 必须属于该 kind；`then.response.status` 必须是 operation 的有效响应；`role/permissions/events` 必须存在。
- 页面步骤的 `input` key 必须是本页字段；`then.route` 必须存在；`then.state` 必须是本页 view_state；`visible/hidden` 必须是本页布局元素 ID。
- `given.db` + 全部步骤必须覆盖流程链上的表；每一步 `then.db` 只能写该步骤 service 的写表；`then.db.unchanged: strict` 必须声明。
- 场景名在文件内唯一；步骤 id 在场景内唯一。
- 页面步骤可用 `path_params` 提供路由参数、`row`（`table` + `key`）定位表格行；只有读取 `row.*` 的动作才允许 `row`。
- `steps[].clock` 可覆盖本步骤注入时钟（`given.clock` 仍是 schema 默认时间），用于多步骤 `updated_at` 断言。
- 页面实现使用 `page.<page>.field/action/element/row/state` testid；Playwright runner 只依赖 testid，不写 CSS。执行方式见 `docs/playbooks/acceptance-pages.md`。
- 认证等非确定 secret 列用 `then.db.ignore_columns` 按步骤忽略；expected 行不得再写这些列。响应里的随机 token 用 `then.response.ignore_fields`，末端必须是响应 schema 的 `read_only` 字段。规则见 `docs/adr/0004-nondeterministic-column-assertions.md`。

## 6. 不做的事

- 不定义组件层级、样式、间距、颜色、像素坐标。
- 不定义接口字段类型 → 由 `capabilities/http` 生成，页面契约只引用。
- 不在 flow 里复制 service 内部步骤/查询/表链 → flow 只引用 operation 与规则，闭包由 checker 校验、由生成清单展开。
- 不在页面/流程里引用 `data.tables` / `data.queries` / `data.storage`；只有 `features/scenarios` 例外。
- 不写不可执行的散文规则；policy/invariant 必须可执行或被行为断言覆盖。
