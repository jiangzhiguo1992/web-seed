# 功能契约（features）

> 功能 = 页面结构 + 页面交互 + 业务流程 + 三层验收证据。描述“页面上有什么、能做什么、底层走哪个协议、每一步如何从用户操作验证到数据库”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述像素、颜色与组件实现**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 路由、菜单、布局、页面级权限 | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | `page`（名称/挂载形态/入参/出参/引用索引/初始化步骤/页面状态）、`sources`（数据、字段级 bind、筛选）、`topics`（页面内广播）、`actions.steps`（交互与协议）、`ui`（五槽位 widget） | 页面骨架、query 类型、表单校验、testid |
| `flows/<flow>.yaml` | 多条 `pipelines` 路径、业务 `operations`、operation 的 `params/returns/steps`、内嵌软规则 | 动作编排、错误清单、调用闭包 |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，是 `id + summary + used_by` 的软约束索引；`summary` 是面向人和 AI 的业务语义，不参与结构校验。硬约束由 `steps[].errors`、`cap.services` steps 与 scenario 承载。`cap.services` 通过 service step 的 `rules` 引用 `feature.flows.<flow>.rules.<rule>`；规则与 operation 的 `used_by` 由 `gen-graph` 写回。

## 2. 唯一权威关系

```
pages.actions[].operation ─────────> flows.operations
pages.actions[].steps[].kind=backend ─> cap.protocols.http + cap.services
page.init / ui.*.triggers / topics[].subscribe ─> pages.actions
pages.sources.fields[].bind.read ──> pages.sources.data
pages.sources.data ───────────────> cap.services + cap.protocols.http（读侧）
pages.page.refs ──────────────────> 由 gen-graph 从 routes / navigate / open_page / topics 推导（写回、禁手写）
flows.operations[].steps[].rules[].rule ───> flows.rules
flows.operations[].steps[].rules[].implemented_by ─> [cap.services.<file>.services.<service>.steps.<step>, ...]（backend step，全部直接实现步，gen-graph 写回）
flows.operations[].steps[].rules[].implemented_by ─> [self]（frontend step，本地函数名由 operation + step 派生）
flows.operations[].steps[].protocols ───> cap.protocols.http
flows.operations[].implemented_by ────> feature.pages（gen-graph 写回）
flows.rules[].used_by ──────────────> flows.operations（gen-graph 写回）
platform.errors.errors[].used_by ───> flows.operations[].steps（gen-graph 写回）
scenario.tables[].query ───────────> data.queries
scenario.protocols.http[].steps[].operation ─> cap.protocols.http
scenario.protocols.http[].steps[].tables ────> scenario.tables
scenario.pages[].steps[].page/action ────────> pages
scenario.pages[].steps[].protocols ──────────> scenario.protocols.http
```

- **页面动作是 UI 触发的唯一源**：flow 不手写 UI 入口；flow-closure 从 `pages.actions[].operation` 反向展开，避免两张表互相漂移。
- **operation 的协议集合由 steps 派生**：`steps[].protocols` 的并集就是 operation 的协议集合。
- **规则随 step 显式组装**：每个 step 必须有非空 rules；所有 step 的 rules 并集必须等于 operation 后端闭包规则与页面 frontend 规则的并集，双向检查。
- **step 是数据流节点**：每个 step 的 input/output 必须成链，operation.returns 只能引用 step output；不允许悬空参数或返回值。
- **错误有唯一归属**：每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空：backend source 是闭包内的 service step ID 列表，必须列出全部 producer step；只有没有 step producer 时才写 protocol。frontend source 是 `feature.flows.<flow>.rules.<rule>` ref 或 `self`，且错误必须属于 operation 闭包；operation 内错误并集必须等于 service 错误闭包。
- **只有 `scenarios/**` 允许引用 `data.*`**；pages/flows 不得引用表、查询或存储。

## 3. page：page 对象 / sources / topics / actions / ui

```yaml
id: feature.pages.login
summary: "登录页"
schema_version: 1
stability: draft
do_not: []
page:
  name: login
  presentation: route
  params:
    route:
      - { id: return_to, type: _types.basics.string, required: false, description: "登录后返回地址" }
  refs:
    inbound: [ { from: feature.routes.routes.login, kind: route, value: route } ]
    outbound: [ { to: feature.pages.account_list, kind: navigate, value: route } ]
  init:
    - { id: load, kind: backend, summary: "加载当前会话", capability: cap.services.auth.services.profile, operation: cap.protocols.http.auth.paths./me.get, output: [ { id: profile, type: cap.services.auth.schemas.Profile } ], goto: state }
    - { id: state, kind: set_state, summary: "进入就绪态", target: page, value: idle, goto: $end }
  view_states:
    copy: { title: "登录", description: "使用账号密码登录" }
    states:
      loading: {}
      idle: {}
      error: {}
      forbidden: {}

ui:
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: login_form
      widget: form
      props: { fields: [ identifier, password ] }
      triggers: [ { on: submit, action: submit } ]
      states: [ idle, loading ]
    - { id: login_error, widget: alert, variant: error, states: [ error ] }
```

sources:
  data:
    profile:
      capability: cap.services.auth.services.profile
      operation: cap.protocols.http.auth.paths./me.get
      params: {}
  fields:
    - id: identifier
      widget: string
      required: true
      label: "账号标识"
      bind:
        write: form.identifier
        mode: write
        to: [ { widget: login_form, prop: fields } ]
  filters: []

topics:
  login_succeeded:
    summary: "登录成功"
    payload:
      - { id: account_id, type: _types.customs.id, required: true, description: "账号 ID" }
    subscribe:
      - { action: refresh_profile }

actions:
  refresh_profile:
    summary: "刷新当前账号"
    steps:
      - { id: refresh, kind: refresh, summary: "刷新账号来源", sources: [ profile ], goto: $end }
  submit:
    summary: "提交登录"
    operation: feature.flows.auth.operations.login
    steps:
      - { id: call, kind: backend, summary: "调用登录接口", capability: cap.services.auth.services.login, operation: cap.protocols.http.auth.paths./login.post, input: [ { id: identifier, value: form.identifier, type: _types.basics.string, required: true } ], output: [ { id: result, type: cap.services.auth.schemas.AuthResult } ], goto: emit }
      - { id: emit, kind: emit, summary: "广播登录成功", topic: login_succeeded, input: [ { id: account_id, value: step.call.output.result.account_id, type: _types.customs.id, required: true } ], goto: navigate }
      - { id: navigate, kind: navigate, summary: "进入账号列表", route: feature.routes.routes.account_list, goto: $end }
    errors:
      - { error: platform.errors.auth.errors.AUTH_INVALID_CREDENTIALS, show: toast }

### 3.1 page 对象

- `page.name` 必须等于文件 stem；`page.presentation` 只有 `route` / `dialog` / `drawer`，容器映射固定为 `route→page`、`dialog→dialog`、`drawer→drawer`。
- `page.params` / `page.returns` 是按来源/接收方分组的 KV：key 是 `route` 或页面 ID，value 是该来源/接收方的参数/返回值列表。route 页只能有 `route`；dialog/drawer 的 key 必须是真实 inbound 引用。
- `page.refs` 是生成字段（`generated: true` + `write: forbidden`）：`inbound/outbound` 由 `gen-graph` 从 `feature.routes`、`navigate`/`open_page`、宿主↔弹窗 `topics` 推导；`kind` 封闭为 `route|navigate|dialog|drawer|topic`，`value` 在存在签名或 topic 时指向对应 key；无 params/returns 的弹窗引用可省略。
- `page.init` 是按顺序执行的初始化步骤，和 `actions.steps` 共用同一 step 结构；它只承载挂载时额外的前端/后端操作，不复制 action 系统。source 的初始加载由 `PageShell` 负责。
- `page.view_states` 是页面状态机：`copy` 是全局文案，`states` 是每个状态的开关、动作与可选状态文案。`loading/error/forbidden` 必填，`empty` 或 `idle` 至少有一个。

### 3.2 sources：数据、字段绑定与筛选

- `sources.data` 是读侧来源：每个 key 绑定 `capability + operation + params`；每个 GET operation 必须被一个 source 认领。
- `sources.fields` 是字段级读写绑定，不在 UI 里重复一份模型清单：
  - `read` 是 `{ source, field }`；`field` 必须是该 source 的 service 返回字段，`secret` 字段不得读取。
  - `write` 必须是 `form.<field>`，该字段必须可写，并被至少一个 step 的 `input` 消费。
  - `mode` 是 `read` / `write` / `two_way`，必须与 `read`/`write` 一致。
  - `to` 指向本页 widget 的数据型 prop，封闭为 `fields` / `field` / `x` / `series`。
- `sources.filters` 是筛选控件；`id` 必须对应 `sources.data.*.params` 的 query 参数名。
- 每个 source 至少被一个 `bind.read` 或 widget `props.source` 消费；每个 form 字段至少被一个 `write` 绑定。

### 3.3 ui：五个固定槽位与 widget

- `ui` 固定为 `header/footer/nav/aside/body` 五个槽位，全部必填；只有 `body` 必须非空，其余可以为空数组。
- 每个槽位是有序 widget 实例列表；`flex` 容器可以用 `widgets` 递归嵌套，深度上限是 `limits.max_widget_depth`。
- widget 实例有 `id/summary/widget/variant/variants/props/triggers/states/widget_states/when/widgets`。
- `states` 承载页面级 view_state；`widget_states` 是 widget 自己的局部状态组，`when` 只解析本 widget 的局部状态。
- `props` 与 `triggers` 的 key 必须是该 widget 在 `_widgets.yaml` 声明的白名单。二次确认属于触发点（`triggers[].confirm`），按钮文案属于 `props.label`，不写在 action 里。

### 3.4 topics：宿主↔弹窗广播

- `topics` 是前端事件，不是 `cap.events` 的后端领域事件。每个 topic 声明 `summary`、可选 `payload` 和 `subscribe`。
- 发布点写在 `actions.steps[].kind=emit`，由 gen-graph/checker 反推；不单独维护 publish 列表。emit 的 `input` 必须覆盖 payload 的 required 字段，required 载荷必须写 `required: true`，每项必须声明 `type`。
- `subscribe[].action` 必须是本页动作；订阅动作不要求 widget trigger，也不能同时被 trigger 或 `page.init` 绑定。
- 同名 topic 的 payload 类型与 required 必须一致；同名 topic 的发布者与订阅者必须属于同一宿主↔dialog/drawer 簇，发布者与订阅者之间必须存在 `open_page` 关系，禁止全局广播。
- 同一宿主对同一弹窗不得同时使用 `refresh_on_close` 与订阅其 topic。

### 3.5 actions 与 steps

- `kind` 封闭为 `frontend|backend|navigate|open_page|close_page|refresh|emit|set_state`；条件分支写在 step 的 `when` 字段，不是独立步骤。
- 有 `backend` step 的动作必须声明 `operation`，且全部 `backend.operation` 的集合必须等于该 operation 的 `steps[].protocols` 集合；无 `backend` 的动作不得声明 `operation`。
- `goto` 只能指向本动作/`page.init` 更靠后的 step 或 `$end`，保证无环；每个 step 必须从第一个 step 可达。
- `backend` 必须有 `capability/operation`；`navigate` 必须有 `route`；`open_page` 必须有 `page`；`refresh` 必须有 `sources`；`close_page` 只能出现在非 route 页面；`emit` 必须有 `topic`。
- `set_state` 的 `target` 是 `page` 或 `widget`：`page` 切页面 view_state；`widget` 切指定 widget 的 `widget_states`，必须带 `widget/state/value`。
- `input.value` 只能引用 `form/route.params/row/query/device/user/page/auth/topic` 或前序 `step.<id>.output.<name>`；`output` 必须是 service returns 的子集。
- action 的 `errors` 是该动作错误码到界面呈现的映射；错误码必须属于该动作某个 step 的业务错误。
- 页面的 label、confirm、pending、错误呈现不写在 action 里：按钮文案在 `props.label`，二次确认在 `triggers[].confirm`，提交中状态在 `page.view_states.states.loading.actions`。

## 4. flow：pipelines + operations + rules + steps

```yaml
id: feature.flows.account

pipelines:
  - { id: lifecycle, summary: "主闭环", path: [ browse, create, view, update, activate, suspend, delete ] }

operations:
  - id: create
    summary: "创建账号"
    params:
      - { id: number, type: _types.customs.account_number, required: true, description: "账号编号" }
    returns:
      - { id: account, type: data.entities.account, value: step.create.account, description: "创建后的账号" }
      - { id: err, type: error, value: '*', description: "失败时返回错误" }
    steps:
      - id: validateForm
        summary: "表单本地校验编号格式"
        kind: frontend
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output: [ ]
        errors: [ ]
        rules:
          - { rule: feature.flows.account.rules.number_format, implemented_by: [ self ] }
      - id: validate
        summary: "校验编号唯一性"
        kind: backend
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output: [ ]
        errors:
          - { error: platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN, source: [ cap.services.account.services.create.steps.check_unique, cap.services.account.services.create.steps.create_account ] }
        rules:
          - { rule: feature.flows.account.rules.number_unique, implemented_by: [ cap.services.account.services.create.steps.check_unique ] }
      - id: create
        summary: "写入账号"
        kind: backend
        protocols: cap.protocols.http.account.paths./admin.post
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output:
          - { id: account, type: data.entities.account, description: "创建后的账号" }
        errors: [ ]
        rules:
          - { rule: feature.flows.account.rules.number_format, implemented_by: [ cap.services.account.services.create.steps.validate ] }
    implemented_by:
      - feature.pages.account_create

rules:
  - id: number_format
    summary: "账号编号格式"
    used_by: [ feature.flows.account.operations.create ]
```

- `pipelines` 是多条独立流水线；每条 `path` 是 operation 的有序序列，不表达分支。每个 operation 至少出现在一条路径中，路径内不得重复 operation。
- `operations[].params` 是业务入参，允许为空，必须命中 operation 服务闭包内的参数或对象字段；页面动作的每个 call param 与 read source param 都必须是 `params` 中声明的名字。
- `operations[].returns` 是业务出参，允许为空；除 `err` 外必须有 `value` 指向 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`；`err` 只能出现一次、type=error、`value: "*"`。
- `operations[].steps` 是业务执行步骤：`kind=frontend` 是页面本地函数（id 用 camelCase，必须非空 rules，不得带 protocol）；`kind=backend` 是 service（id 用 snake_case，每步至多一个 protocol）。
- flow step 不声明 `when/goto`：分支与跳转由 service step 的 `when/goto`、lifecycle 状态与错误闭包承载；flow step 只表达业务分解与数据流，避免出现两套不可执行的控制流。
- 每个 step 必须声明 `input/output`（可为空）。`step.input.value` 只能是 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`，支持 `[index]`；每个 step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- 带 protocol 的 step：input 必须覆盖目标 service 的必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 的子集，type 同族兼容。
- 每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空列表：带 protocol 的 backend source 是本步 protocol/implemented_by 闭包内的 service step ID，有具体 step producer 时必须列全；只有没有 step producer 时才写 protocol。无 protocol 的 backend source 是本步声明的直接实现 step，不要求列出 implemented_by 的全部错误。frontend source 是本步 rule ID 或 `self`；operation 内所有 step.errors 的并集必须等于 operation 闭包内 service 错误闭包。
- `steps[].rules` 必须有非空；允许跨 flow 引用已声明的 rules。backend step 的每条 rule 的 `implemented_by` 是必填的非空列表，由 `gen-graph` 写回 operation 闭包内该规则的全部直接实现 step ID；无 protocol 的 backend step 该列表只作完整实现展示，errors 仍以本步声明的 source 为准。frontend step 的 `implemented_by` 固定为 `[ self ]`，本地函数名由 operation 名 + step 名派生。
- 页面动作 `rules` 必须属于该 operation 的 frontend step；`available_when.rules` 必须属于 operation 的 step.rules 并集。
- `rules[]` 只保留 `id/summary/used_by`：`summary` 是软约束摘要（不可执行）；`used_by` 是引用该规则的 operation 集合，由 `gen-graph` 写回。
- `operations[].implemented_by` 是通过 `steps[].protocols` 实现该 operation 的页面集合，由 `gen-graph` 写回为多行列表；每个 operation 至少有一个页面入口。
- `platform.errors.errors[].used_by` 是返回该错误的 flow step 集合，由 `gen-graph` 写回并双向校验。

## 5. 验收场景

三层验收场景的字段、约束与示例已移到 [`scenarios/README.md`](../scenarios/README.md)：

- `scenarios/tables/<file>.yaml`：query 入参 → 返回 → 表数据；
- `scenarios/protocols/http/<file>.yaml`：operation → 请求/响应 → 表数据；
- `scenarios/pages/<file>.yaml`：页面动作 → 页面元素/数据 → 持久数据。

页面与流程契约不得引用 `data.*`；持久化断言只属于 `scenarios/**`。

## 6. 不做的事

- 不定义组件实现、样式、间距、颜色、像素坐标；只定义 widget 类型、事件、变体与排版区域。
- 不复制 service 内部 query/table 链到 flow；flow 只引用 protocol、service 与规则，闭包由 checker 校验、由 flow-closure 展开（含 step 级 rules/errors/source）。
- 不在 pages/flows 引用 `data.tables` / `data.queries` / `data.storage`；只有 `scenarios/**` 例外。
- 不写不可执行的散文规则；policy/invariant 必须可执行或被行为断言覆盖。
- 不手写 UI 入口；页面动作的 `operation` 是唯一入口。规则随 step 显式组装，operation 的协议集合继续由 steps 派生。
