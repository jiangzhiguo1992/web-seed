# 功能契约（features）

> 功能 = 页面结构 + 页面交互 + 业务流程 + 三层验收证据。描述“页面上有什么、能做什么、底层走哪个协议、每一步如何从用户操作验证到数据库”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述像素、颜色与组件实现**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 路由、菜单、布局、页面级权限 | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | `info`（名称/标题/入参/出参/引用索引/广播频道/初始化动作）、`sources`（读侧来源、字段、筛选）、`ui`（五槽位 widget）、`receivers`（广播接收）、`actions.steps`（交互与协议） | 页面骨架、query 类型、表单校验、testid |
| `flows/<flow>.yaml` | 多条 `pipelines` 路径、业务 `operations`、operation 的 `params/returns/steps`、内嵌软规则 | 动作编排、错误清单、调用闭包 |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，是 `id + summary + used_by` 的软约束索引；`summary` 是面向人和 AI 的业务语义，不参与结构校验。硬约束由 `steps[].errors`、`cap.services` steps 与 scenario 承载。`cap.services` 通过 service step 的 `rules` 引用 `feature.flows.<flow>.rules.<rule>`；规则与 operation 的 `used_by` 由 `gen-graph` 写回。

## 2. 唯一权威关系

```
pages.actions[].steps[kind=operations].operation/source ─> flows.operations
pages.actions[].steps[kind=operations] ─> cap.protocols.http + cap.services（经 flow operation 解析）
pages.info.init / ui.*.triggers / receivers.*.actions ─> pages.actions
widget.binds ──────────────────────> pages.sources.data / sources.fields / sources.info
pages.sources.data.operation ──────> feature.flows operations（读侧）
pages.info.refs ───────────────────> 由 gen-graph 从 routes / views / broadcasts 推导（写回、禁手写）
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

- **页面动作是 UI 触发的唯一源**：flow 不手写 UI 入口；flow-closure 从 `pages.actions[].steps[kind=operations]` 反向展开，避免两张表互相漂移。
- **operation 的协议集合由 steps 派生**：`steps[].protocols` 的并集就是 operation 的协议集合。
- **规则随 step 显式组装**：每个 step 必须有非空 rules；所有 step 的 rules 并集必须等于 operation 后端闭包规则与页面 frontend 规则的并集，双向检查。
- **step 是数据流节点**：每个 step 的 input/output 必须成链，operation.returns 只能引用 step output；不允许悬空参数或返回值。
- **错误有唯一归属**：每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空：backend source 是闭包内的 service step ID 列表，必须列出全部 producer step；只有没有 step producer 时才写 protocol。frontend source 是 `feature.flows.<flow>.rules.<rule>` ref 或 `self`，且错误必须属于 operation 闭包；operation 内错误并集必须等于 service 错误闭包。
- **只有 `scenarios/**` 允许引用 `data.*`**；pages/flows 不得引用表、查询或存储。

## 3. page：info / sources / ui / receivers / actions

```yaml
id: feature.pages.login
summary: "登录页"
schema_version: 1
stability: draft
do_not: []
info:
  name: login
  summary: "登录页"
  params: {}
  returns: {}
  refs:
    inbound: []
    outbound: []
  topics: []
  init: []
ui:
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: login_form
      widget: _widgets.input.form.variants.default
      binds:
        - { field: identifier, value: sources.fields.identifier }
        - { field: password, value: sources.fields.password }
      triggers:
        - { on: submit, action: submit, summary: "登录" }
sources:
  fields:
    - { id: identifier, widget: string, required: true, label: "账号标识" }
    - { id: password, widget: password, required: true, minLength: 12, label: "密码", secret: true }
receivers: {}
actions:
  submit:
    summary: "提交登录"
    steps:
      - id: call
        kind: operations
        summary: "调用登录接口"
        operation: feature.flows.auth.operations.login
        input:
          - { id: identifier, value: form.identifier, type: _types.customs.auth_identifier, required: true }
          - { id: password, value: form.password, type: _types.basics.string, required: true, secret: true }
        goto: navigate
      - { id: navigate, kind: views, summary: "进入账号列表", views: { type: navigate, route: feature.routes.routes.account_list }, goto: $end }
```

### 3.1 info：身份、签名与初始化

- `info.name` 必须等于文件 stem；页面不再有 `page.name/presentation`，路由挂载与容器由 `feature.routes` 的 `layout` 和 `views.open_page.container` 决定。
- `info.params` / `info.returns` 是按来源/接收方分组的 KV：route 页 params key 为 `default`，dialog/drawer 的 key 命名其来源/接收方。
- `info.refs` 由 `gen-graph` 从路由、`views.navigate`、`views.open_page`、`broadcasts` 推导并写回，禁止手写漂移。
- `info.topics` 声明本页拥有并发布的广播频道名列表；`info.init` 是挂载时按顺序执行的动作名列表，动作必须存在且只能被 trigger、init、receiver 之一绑定。

### 3.2 sources：读侧来源、字段与筛选

- `sources.data.<key>.operation` 必须是 `feature.flows.<flow>.operations.<op>`；页面不得直接引用 `cap.services` / `cap.protocols.http`。
- `sources.data.<key>.params` 的 key 必须等于 operation 参数名，`from` 只允许 `query/route.params/device/user/page/auth`。
- `sources.fields` 是字段元数据；字段必须被至少一个 widget `binds` 或 actions step 的 `form.<field>` 消费。
- `sources.filters.id` 必须对应该页 `sources.data.*.params` 里的 query 参数。
- `PageShell` 挂载时执行 `info.init` 的动作；`source` 步骤把返回值写回 `sources.data.<key>`。

### 3.3 ui：五槽位与 widget

- `ui` 固定为 `header/footer/nav/aside/body`，全部必填；只有 `body` 必须非空。
- widget 字段顺序为 `id → summary → widget → animation → visible → binds → triggers → items → states → widgets`。
- `widget` 必须是 `_widgets.<group>.<widget>.variants.<variant>` 完整引用；页面状态到界面效果的映射由 widget `states.page` 表达；`states.page` 的当前值取 `props.state`。
- `binds.value` 只能是 `sources.data.<key>`、`sources.fields.<id>`、`sources.info.name/summary`。
- `states` 的每个值定义界面效果：`visible` / `disabled` / `copy.title` / `copy.description`；`items` 是 tabs/command_palette 的静态选项。

### 3.4 receivers：广播接收

- `receivers` 必填，key 是频道名；`emitted_by` 必须精确等于该频道全部 `broadcasts` 步骤的发送动作。
- `actions` 是收到广播后按顺序执行的本页动作；这些动作不得再被 trigger 或 `info.init` 绑定。
- 频道全局唯一；只发送不接收、只接收不发送都由 checker 报错。`subscribe` 已删除。

### 3.5 actions 与 steps

- 动作只有 `summary` 与 `steps`；`permission`、`available_when`、动作级 `operation`、动作级 `errors` 已删除。权限来自 operation 在 `platform.security.access` 的绑定。
- `steps[].kind` 封闭为 `operations | broadcasts | views | when`；每步必须有 `goto`，只能指向本动作更靠后的 step 或 `$end`。
- `operations` 必须且只能有一个 `operation` 或 `source`；`input/output/errors` 必须与 flow operation 签名一致；`source` 从 `sources.data.<key>` 解析 operation。
- `broadcasts` 必须声明本页 `info.topics` 中的频道，`input` 是该频道的广播载荷，不再声明 payload 结构。
- `views.type` 封闭为 `navigate | open_page | close_page | refresh | set_state`；按类型声明 `route/page/params/returns/container/sources/widget/state/value`。
- `when` 分支只有 `input/expr/goto`；表达式只引用本步 `input.<name>`、字面量与比较/布尔运算符。
- 错误映射写在 `steps[].errors`：`{ error, show, field? }`，`show` 为 `inline|toast|field|alert|page`。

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
- flow step 声明 `goto`，可用 `kind=when` 表达分支；`goto` 只能指向更靠后的 step 或 `$end`，分支表达式只引用本步 `input.<name>` 与字面量，checker 保证无环。
- `kind=when` 属于前端控制流：它必须有非空 `rules`，且 `rules[].implemented_by` 固定为 `[ self ]`，不参与 service 闭包。
- 每个 step 必须声明 `input/output`（可为空）。`step.input.value` 只能是 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`，支持 `[index]`；每个 step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- 带 protocol 的 step：input 必须覆盖目标 service 的必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 的子集，type 同族兼容。
- 每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空列表：带 protocol 的 backend source 是本步 protocol/implemented_by 闭包内的 service step ID，有具体 step producer 时必须列全；只有没有 step producer 时才写 protocol。无 protocol 的 backend source 是本步声明的直接实现 step，不要求列出 implemented_by 的全部错误。frontend source 是本步 rule ID 或 `self`；operation 内所有 step.errors 的并集必须等于 operation 闭包内 service 错误闭包。
- `steps[].rules` 必须有非空；允许跨 flow 引用已声明的 rules。backend step 的每条 rule 的 `implemented_by` 是必填的非空列表，由 `gen-graph` 写回 operation 闭包内该规则的全部直接实现 step ID；无 protocol 的 backend step 该列表只作完整实现展示，errors 仍以本步声明的 source 为准。frontend step 的 `implemented_by` 固定为 `[ self ]`，本地函数名由 operation 名 + step 名派生。
- 页面动作不再声明 `rules`/`available_when`；动作权限由 operation 在 `platform.security.access` 的绑定决定。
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
- 不手写 UI 入口；页面动作只通过 `actions[].steps[kind=operations]` 引用 flow operation。规则随 step 显式组装，operation 的协议集合继续由 steps 派生。
