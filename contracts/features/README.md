# 功能契约（features）

> 功能 = 页面结构 + 页面交互 + 业务流程 + 三层验收证据。描述“页面上有什么、能做什么、底层走哪个协议、每一步如何从用户操作验证到数据库”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述像素、颜色与组件实现**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 路由、菜单、布局、页面级权限 | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | `page` 根 `variant`（页面类型与组合约束）、`ui`（widget 树、字段、状态）、`actions`（交互与协议）、`layout`（排版变体） | 页面骨架、query 类型、表单校验、testid |
| `flows/<flow>.yaml` | 多条 `journeys`、业务 `kinds`、kind 的 `input/output/steps`、内嵌规则 | 动作编排、规则校验、调用闭包 |
| `scenarios/tables/<file>.yaml` | 从 `data.queries.*` 出发：入参 → 返回 → 表数据变化 | `contracts/generated/scenarios/tables.yaml` |
| `scenarios/protocols/http/<file>.yaml` | 从 `cap.protocols.http.*` 出发：请求 → 响应 → 表数据变化，并引用 tables 场景 | `contracts/generated/scenarios/protocols/http/manifest.yaml` |
| `scenarios/pages/<file>.yaml` | 页面动作 → 页面元素/数据变化 → 持久数据，并引用 protocols 场景 | `contracts/generated/scenarios/pages.yaml` |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，由 `kinds[].steps[].rules` 引用。`cap.services` 通过 service step 的 `rules` 反向引用 `feature.flows.<flow>.<rule>`；`implemented_by` 由 `gen-graph` 写回。

## 2. 唯一权威关系

```
pages.actions[].flow ──────────────> flows.kinds
pages.actions[].calls[].operation ─> cap.protocols.http
pages.actions[].calls[].capability ─> cap.services
pages.ui.widgets[].events ─────────> pages.actions
pages.layout[].regions ────────────> pages.ui 顶层 widget
flows.kinds[].steps[].protocols ───> cap.protocols.http
flows.kinds[].steps[].rules ───────> flows.rules
flows.rules[].implemented_by ──────> cap.services（gen-graph 写回）
scenario.tables[].query ───────────> data.queries
scenario.protocols.http[].steps[].operation ─> cap.protocols.http
scenario.protocols.http[].steps[].tables ────> scenario.tables
scenario.pages[].steps[].page/action ────────> pages
scenario.pages[].steps[].protocols ──────────> scenario.protocols.http
```

- **页面动作是 UI 触发的唯一源**：`flows.kinds[].ui` 已删除；flow-closure 从 `pages.actions[].flow` 反向展开入口，避免两张表互相漂移。
- **kind 的协议集合由 steps 派生**：不再手写 `kinds[].api`；`steps[].protocols` 的并集就是 kind 的协议集合。
- **kind 的规则集合由 steps 派生**：不再手写 `kinds[].rules`；每个 step 的 `rules` 按执行顺序声明。
- **只有 `features/scenarios/**` 允许引用 `data.*`**；pages/flows 不得引用表、查询或存储。

## 3. page：variant / ui / actions / layout

```yaml
id: feature.pages.login
page: login
route: feature.routes.login

ui:
  widgets:
    - { id: page_root, widget: page, variant: auth }
    - id: password_form
      widget: form
      props:
        fields: [ auth_type, identifier, password ]
        source: page
      events: { submit: submit }
      states: [ idle, loading ]
    - { id: login_error, widget: alert, variant: error, states: [ error ] }
    - { id: login_forbidden, widget: alert, variant: forbidden, states: [ forbidden ] }
  fields:
    - { name: identifier, widget: string, required: true, maxLength: 254, label: "账号标识" }
  view_states:
    idle: { when: "true" }
    loading: { when: "mutation.isPending" }
    error: { when: "mutation.isError", show: "problem.title" }
    forbidden: { when: "problem.code == 'AUTH_LOCKED'" }

actions:
  submit:
    flow: feature.flows.auth.login
    calls:
      - capability: cap.services.auth.login
        operation: cap.protocols.http.auth.login
        params:
          identifier: { from: form.identifier, type: _types.basics.string, required: true }
    effects:
      - { effect: close_and_redirect, route: feature.routes.account_list }
    on_error:
      - { error: "platform.errors.AUTH_INVALID_CREDENTIALS", ui: "inline" }

layout:
  - id: default
    regions:
      body:
        - { widget: password_form }
        - { widget: login_error }
        - { widget: login_forbidden }
```

### 3.1 variant 与 ui

- `page` 根节点的 `variant` 必填，必须在 `_meta/_pages.yaml` 的页面类型中注册；页面类型固定为 list/detail/form/dashboard/activity/auth/empty 七个，禁止追加；页面类型声明有序槽位、槽位级 widget 白名单、必填/禁用 widget 与总数上限。
- 页面类型示例：`list` / `detail` / `form` / `dashboard` / `auth` / `empty` / `activity`；`activity` 要求 `timeline`；`notification` 由动作 effects 触发。
- 多轴 widget 用 `variant` 选主轴、`variants: { axis: value }` 选其余轴；轴由 `_widgets.variants[].axis` 声明，同一轴只能选一个值。
- `ui.widgets` 是唯一的界面结构源；`widget` 应来自 `contracts/_meta/_widgets.yaml` 注册表（按一级分组 page/layout/...）；未注册 widget 不在契约层报错，由生成/实现阶段处理。
- 唯一根节点是 `widget: page`；其他 widget 都是顶层 widget，由 `layout` 放置；widget 不支持嵌套。
- `events` 的 value 必须是本页 action；事件名由生成器/组件解释，`_widgets` 不再声明事件注册表。一个 action 只能被一个 widget 事件（或 table 的 `props.row_actions`、form 的 `props.aux_actions`）绑定。
- `states` 声明该 widget 承载哪些 `view_state`；除 `when: "false"` 的不可达状态外，每个状态必须被至少一个 widget 承载。
- widget 特有属性统一写在 `ui.widgets[].props`；它是自由 map，由 `gen_pages`、组件 props 与 TypeScript 类型检查校验，不在契约层校验形状。
- 字段写在 `ui.fields`；form/table/detail/field widget 通过 `props.fields`/`props.field` 放置字段。每个字段必须被至少一个 widget 放置。
- `table` 的 props 需要 `data` + `fields`；行级动作写在 `props.row_actions`，动作必须读取 `row.*`。`timeline` 与 `detail` 需要 `data` + `fields`；`chart` 需要 `data` + `x` + `series`；`pagination` 需要 `data`。
- `filters`/`pagination` 配置在 `ui`；`filters` 非空时必须有且仅有一个 filters widget；`pagination` 存在时必须有且仅有一个 pagination widget。
- 视觉、颜色、间距、动画只在 `_widgets.yaml` 的 `variants`/`styles` 与 `_meta/_styles.yaml` 中表达；每个 widget 通过 `styles` 显式引用 `widgets.*` / `texts.*` / `controls.*` / `renders.*`，页面不得声明样式字段。

### 3.2 actions

- 有 `calls` 的动作必须声明 `flow`；无 `calls` 的纯导航/纯 UI 动作不得声明 `flow`。
- `flow` 指向 `feature.flows.<flow>.<kind>`；动作的 `calls[].operation` 集合必须等于该 kind 的 `steps[].protocols` 集合。
- `rules` 是该动作在前端执行或提示的业务规则；必须属于该 kind，且规则 `layers` 含 `frontend`。
- `effects` 是动作成功后的页面效果：`navigate`/`close_and_redirect`（route）、`open_dialog`/`close_dialog`/`show`/`hide`（widget）、`refresh`（本页 data key）、`toast`。
- `on_error` 的错误码必须是该动作某次 call 的 operation 业务错误码；`available_when` 的 lifecycle 与规则引用必须存在。

### 3.3 layout

- `layout` 是排版变体列表；必须恰好一个 `id: default`。
- 每个变体必须把每个顶层 widget 恰好放置一次；`regions` 的 key 必须是该页面类型在 `_pages.yaml` 声明的槽位。
- `_pages.yaml` 的槽位规则决定每个槽位的必填性、最大 widget 数、允许的 widget 白名单，以及页面级必填/禁用 widget 与总数上限。
- 非 default 变体必须声明 `on`（`state` 或 `action` 二选一），且触发点不得重复；排版变化必须有明确触发点。`gen_pages` 生成 default 与 `on` 条件布局：`on.state` 按 `props.state` 切换，`on.action` 在对应动作触发时切换；state 布局优先于 action 布局。

## 4. flow：journeys + kinds + steps + rules

```yaml
id: feature.flows.account

journeys:
  - { id: lifecycle, summary: "主闭环", path: [ browse, create, view, update, activate, suspend, delete ] }
  - { id: list_actions, summary: "列表行级动作", path: [ browse, activate, suspend, delete ] }

kinds:
  - id: create
    summary: "创建账号"
    input:
      - { name: number, type: _types.basics.account_number, required: true, description: "账号编号" }
    output:
      - { name: account, type: data.entities.account, description: "创建后的账号" }
    steps:
      - { id: validate, summary: "校验编号与昵称", layer: backend, rules: [ feature.flows.account.number_format ] }
      - { id: create, summary: "写入账号", layer: backend, protocols: [ cap.protocols.http.account.create ] }

rules:
  - id: feature.flows.account.number_format
    kind: constraint
    layers: [ frontend, backend ]
    summary: "账号编号格式"
    errors: [ platform.errors.ACCOUNT_NUMBER_INVALID ]
    entity: data.entities.account
    field: number
    op: pattern
    value: "^[A-Za-z0-9_-]{4,64}$"
    implemented_by: [ cap.services.account.create ]
```

- `journeys` 是多条独立用户路径；每条 `path` 是 kind 的有序序列，不表达分支。每个 kind 至少出现在一条路径中，路径内不得重复 kind。
- `kinds[].input` 是业务入参，必须命中 kind 服务闭包内的参数或对象字段；有 UI 时，页面动作读取的 `form/row/route` 输入必须被声明。
- `kinds[].output` 是业务出参，必须命中服务返回名/返回字段；失败时可用 `{ name: err, type: error }`。
- `kinds[].steps` 是业务执行步骤，不是 service 内部实现步骤；`layer=frontend` 由页面执行，`layer=backend` 由 service 执行。
- 每个 step 的 `protocols` 与 `rules` 按执行顺序声明；step 的规则 `layers` 必须包含该 step 的 `layer`。
- `rules[].layers` 至少一项：`backend` 必须有非空 `implemented_by` 且至少一个实现在引用它的 kind 调用闭包内；`frontend` 必须被至少一个页面动作的 `rules` 或 `available_when.rules` 引用。
- `policy`/`invariant` 必须有 `verified_by`：指向 `scenario.protocols.http.*` / `scenario.pages.*` 的步骤 `rules`，或测试文件。

## 5. scenario：三层验收，正向 + 反向

### 5.1 tables（query 层）

```yaml
scenarios:
  - name: create_account
    summary: "CreateAccount 数据层验收"
    dimension: positive
    query: data.queries.account.create_account
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    input: { id: 1001, status: 0, number: "A-001", nickname: "Alice", user_id: null }
    expect:
      db:
        added: { data.tables.account: [ { id: 1001, status: 0, number: "A-001", nickname: "Alice" } ] }
        changed: { }
        removed: { }
        unchanged: strict
```

- `query` 必须存在；`input` 的 key 必须是 query 参数（`ctx` 除外），必填参数不得缺失。
- `expect.returns` 的 key 必须是 query 返回名；positive 必须断言全部非 err 返回，entity 返回值按实体字段校验；negative 不得声明 returns。
- `expect.db` 只能写 query 的写表；读 query 不得有 `added/changed/removed`；`unchanged: strict` 必填。
- `dimension=positive` 不得有 `expect.error`；`dimension=negative` 必须有 `expect.error`，且不得有数据变化。
- 反向用例覆盖 query 声明的业务错误；错误码必须属于 `query.errors`。

### 5.2 protocols/http（协议层）

```yaml
scenarios:
  - name: create_success
    summary: "创建账号成功"
    actor: { anonymous: false, permissions: [ platform.security.permissions.account_write ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        dimension: positive
        operation: cap.protocols.http.account.create
        rules: [ feature.flows.account.number_format ]
        tables: [ scenario.tables.account.create_account ]
        when: { body: { number: "A-001", nickname: "Alice", user_id: null } }
        then:
          response: { status: 201 }
          db:
            added: { data.tables.account: [ { id: 1001, ... } ] }
            changed: { }
            removed: { }
            unchanged: strict
```

- 从 `operation` 出发，不引用页面或 flow kind；`when.path/query` 必须与 operation 参数一致，必填 query 不得缺失。
- `steps[].tables` 引用 tables 场景；其 query 必须在 operation 服务查询闭包内，且每个写表至少被一个引用场景覆盖。
- 页面动作没有 `calls` 时，页面场景可以省略 `protocols`；有 `calls` 时必须覆盖全部 call operation。
- `rules` 必须是存在的规则且 `layers` 含 `backend`；至少一个 `implemented_by` 在 operation 服务闭包内。
- `dimension=positive` 必须无 `then.error` 且 status < 400；`dimension=negative` 必须有 `then.error` 且 status >= 400，错误码必须是 operation 业务错误。
- 只为覆盖矩阵而写、尚未具备真实请求体的场景标 `pending: true`；`acceptance_http` 默认跳过，`-include-pending` 才执行。
- 事件、响应头、响应体、`ignore_fields`、`ignore_columns` 规则与旧 HTTP 场景一致。

### 5.3 pages（页面层）

```yaml
scenarios:
  - name: create_success
    flow: feature.flows.account
    actor: { anonymous: false, permissions: [ platform.security.permissions.account_write ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        dimension: positive
        kind: create
        page: feature.pages.account_create
        action: submit
        rules: [ feature.flows.account.number_format ]
        protocols: [ scenario.protocols.http.account.create_success ]
        input: { number: "A-101", nickname: "Carol", user_id: null }
        then:
          route: feature.routes.account_detail
          db:
            added: { data.tables.account: [ { id: 1001, ... } ] }
            changed: { }
            removed: { }
            unchanged: strict
```

- `flow` 必须存在；`kind` 必须属于该 flow；`page.action` 必须存在且其 `flow` 必须等于 `flow.kind`。
- `protocols` 引用的协议场景必须覆盖该动作全部 call operation；每个引用场景至少要命中一个 call operation；动作没有 `calls` 时可省略 `protocols`。
- `input` 的 key 必须是本页字段；`path_params` 必须与路由参数一致；`row.table` 必须是 table widget，`row.key` 必须是该数据源返回列。
- `then.visible/hidden` 引用 widget ID；`then.state` 引用 `ui.view_states`；`then.data` 的 key 必须是本页 data key。
- `dimension=positive` 不得有 `then.error`；`dimension=negative` 必须有 `then.error`，且必须是动作 `on_error` 或某个 operation 的业务错误。
- 页面尚未实现、仅用于固定动作/协议链路的场景标 `pending: true`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
- `given.db` + 全部步骤必须覆盖动作 service 链上的表；每步 `then.db` 只允许该步动作的写表；`unchanged: strict` 必填。
- 数据层 `make gen-scenarios-strict-tables` 要求每个 query 有正向、每个非 err 返回被断言、每个错误有反向；协议/页面层分别用 `-strict-protocols` / `-strict-pages`。

## 6. 不做的事

- 不定义组件实现、样式、间距、颜色、像素坐标；只定义 widget 类型、事件、变体与排版区域。
- 不复制 service 内部 query/table 链到 flow；flow 只引用 protocol、service 与规则，闭包由 checker 校验、由 flow-closure 展开。
- 不在 pages/flows 引用 `data.tables` / `data.queries` / `data.storage`；只有 `scenarios/**` 例外。
- 不写不可执行的散文规则；policy/invariant 必须可执行或被行为断言覆盖。
- 不手写 `kinds[].ui`、`kinds[].api`、`kinds[].rules`；分别由页面动作、steps、steps 派生。
