# 功能契约（features）

功能契约描述页面容器、交互步骤与业务流程：页面里有什么、能做什么、如何调用后端协议。结构以 `contracts/_meta/feature.pages.yaml`、`feature.iframes.yaml`、`feature.popups.yaml`、`feature.flows.yaml`、`feature.routes.yaml` 与 `feature.widgets.yaml` 为准；本文件只解释模型。

## 1. 文件职责

| 文件 | 内容 |
|---|---|
| `routes.yaml` | 按 client 分组的四类静态路由：`index` / `pages` / `iframes` / `popups`，以及 `redirects`、`not_found` |
| `pages/*.yaml` | 顶层路由页面容器：`info`、`ui` 五槽位、`sources`、`actions` |
| `iframes/*.yaml`、`popups/*.yaml` | 嵌入框架与弹窗/抽屉容器：与 page 共用 `info`、`sources`、`actions` 模型，`ui` 是 widget 列表 |
| `topics.yaml` | 全局 topic：payload、publishers、subscribers（由 gen-graph 写回） |
| `widgets.yaml` | `group → widget → variant → [完整 widget 路径]` 使用注册表（由 `gen-widget-usage` 生成） |
| `flows/*.yaml` | 业务 `operations`（params/returns/steps）、`info`（业务名/三类容器引用/协议/导出）、`rules` |

`feature.*` 之间不再使用旧的平面 routes / 内联 `props` / page `kind=perm` 模型。规则内嵌在 flow 的 `rules:` 中（`id/summary/used_by`），只承载前端流程规则；每个 flow step 的 `rules` 是 `list<string>`，只写当前 step 自身引用的 `feature.flows.<file>.rules.<id>`，不再有 `implemented_by`，也不再带入 service/lifecycle 底层规则；`rules[].used_by` 由 gen-graph 与 flow step.rules 双向对账。operation 通过 `export: true` 对外导出，并由 `info.exports` 精确登记。

## 2. 关联关系

```
routes.yaml index/pages  ───────────────> feature.pages
routes.yaml iframes/popups ─────────────> feature.iframes / feature.popups
container.actions[].steps[].operation ──> flows.operations（必须 export: true）
flows.info.pages/iframes/popups ────────> 直接调用 operation 的三类容器（gen-graph 写回）
flows.info.protocols ───────────────────> 全部 step.protocol 并集（gen-graph 写回）
flows.info.exports ─────────────────────> 全部 export: true 的 operation（gen-graph 写回）
flows.operations[].used_by ─────────────> 调用该 operation 的容器 action step（gen-graph 写回）
container.widget.bind ──────────────────> container.sources.<key> 或 info
container.sources.<key>.schemas[] ────────> 该来源绑定的多个 type 与 fields（用于字段展示与校验）
container.info.routes ──────────────────> entry/exit/pages/iframes/popups（gen-graph 写回）
container.info.topics / steps.broadcasts ─> topics.yaml（gen-graph 写回）
flows.rules[].used_by ──────────────────> flow/service step（gen-graph 写回）
```

## 3. 三类容器：info / ui / sources / actions

三类容器共享同一套 schema；路由页面用 `ui.page` 引用 `_widgets.page` 的页面外壳，再声明固定五槽位 `header/footer/nav/aside/body`；iframe/popup 的 `ui` 是 widget 列表。

```yaml
id: feature.pages.account_list
summary: "账号列表"
owner_client: platform.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: AccountListPage
  params: {}
  returns: {}
  routes: { entry: [], exit: [], pages: [], iframes: [], popups: [] }
  topics: []
  exports: []
  inits: [feature.pages.account_list.actions._loadList]
ui:
  page: _widgets.page.dashboard.variants.default
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: titleCopy
      summary: "标题"
      kind: display
      widget: _widgets.display.text.variants.body
      bind: [info]
sources:
  items:
    schemas:
      - type: data.entities.account
        fields:
          - { description: "账号编号", id: number, value: data.entities.account.number, type: _types.customs.AccountNumber, nullable: true, edit: false }
    actions:
      - action: feature.pages.account_list.actions._loadList
        from: params
    widgets: [ui.body.titleCopy]
actions:
  _loadList:
    summary: "加载列表"
    params: []
    returns: []
    steps:
      - id: load
        kind: operations
        summary: "读取列表"
        input: []
        output: []
        errors: []
        operation: feature.flows.account.operations.list_accounts
        goto: $end
```

### 3.1 info

- `info.name` 是 TS 页面组件名（PascalCase 且以 `Page` 结尾），不再与文件 stem 相同；文件 ID 仍由文件 stem 派生；flow 的 `info.name` 是 PascalCase 业务名（位于 `info.pages` 前，不带统一后缀，跨全部 flow 唯一）。
- 未导出的 page/iframe/popup action key 必须以 `_` 开头（当前全部页面动作均为未导出）；`export: true` 的 action key 不得带 `_`，flow operation 同理。`owner_client` 必须是 `platform.registry.clients` 中登记的 client，并与路由挂载 client 一致。
- `info.params` / `info.returns`：按签名分组的 KV。`ui` 的进入/退出签名通过 `views` 的 input/output id 匹配。
- `info` 字段顺序为 `name → deprecated → params → returns → routes → topics → exports → inits`；`info.topics` 只引用 `topics.yaml` 的 topic，`info.exports` 是生成字段，位于 `topics` 之下；`info.inits` 是容器挂载时执行的动作完整 ID。
- `info.routes` 是五张生成表：`entry[{action,value}]`、`exit[{action,value}]`、`pages/iframes/popups[{action,target}]`。由 `gen-graph` 从全部容器的 `views` 步骤、根路由与 not_found 计算后写回，禁止手写漂移。

### 3.2 sources 与 bind

- `sources.<key>.schemas` 是 `list<object>`，每项为 `{type, fields}`，用于承载一个来源可以绑定的多个对象与多个类型；`sources.<key>.actions[]` = `{action, from, field?}`，`from: returns` 取动作返回值并由 `field` 定位，`from: params` 是动作入参且 `field` 可省略。
- `schemas[].fields[]` 为 `{description,id,value,type,nullable,default?,edit?,validation?,autocomplete?,secret?}`。`id` 是 lowerCamelCase 字段标识，`value` 必须由所属 `schemas.type` 的值加 `.` 再拼该类型真实存在的字段路径构成，支持逐级字段与数组段（如 `items[].id`），每一段都必须存在且 `[]` 只能跟在列表字段后；字段 `type`、`nullable` 必须与 `value` 指向的来源字段兼容。
- `fields[].description` 是业务语义软约束描述；`edit: true` 的字段必须声明非空 `validation`，用自然语言写清校验内容，不能写表达式或伪代码，并且必须被 step 输入以 `params.<id>` 消费。
- `widget.bind` 是来源名列表，值只能是该容器 `sources` 的 key 或 `info`；`sources.<key>.widgets` 与 `widget.bind` 双向精确一致。`info` 绑定读取容器 `name` 与 `summary`。

### 3.3 ui 与 widget

- 页面 `ui` 字段顺序：`page → header → footer → nav → aside → body`；`ui.page` 必填并引用 `_widgets.page.<widget>.variants.<variant>`。iframe/popup 的 `ui` 直接是 widget 列表。
- page_widget 字段顺序：`id → summary → kind → widget → bind → visible → on_created → on_destroyed → on_refreshed → triggers → container → children`。`kind` 必填，枚举为 `navigation | input | display | action | feedback`，`widget` 必须引用对应 kind 分组的 `_widgets.<kind>.<widget>.variants.<variant>`；`layout` 不能作为 page_widget，只能通过 `container.layout` 引用。
- `triggers[]` = `{event, action, enable?, summary}`；`event` 由目标 widget 的 `_widgets` 声明；`action`/`enable` 是本容器动作完整 ID。
- `container` 与 `children` 成对出现；`container.layout` 必填并引用 `_widgets.layout.<widget>.variants.<variant>`；`container.items[]` 与 `children` 一一对应。

### 3.4 actions、steps、views 与 async

- 动作字段：`summary/params/returns/steps`。`params[]` = `{id,type,nullable,default?,description}`；`returns[]` = `{id,type,value,nullable,description}`。
- `steps[].kind` 只能是 `operations | actions | broadcasts | providers | views | when`；每步必须声明 `input/output/errors` 与 `goto`，`goto` 只能指向后续 step 或 `$end`。`kind=providers` 时必须声明非空 `provider` 自然语言步骤描述（不是表达式或伪代码），其他 kind 不得声明 `provider`。
- `steps[].views.kind` 只能是：`page_in | page_out | iframe_in | iframe_out | popup_in | popup_out | refresh | animation`。`*_in` 的 target 是对应容器的完整 ID 且 input 命中目标 params 签名；`*_out` 必须 target 当前容器且 output 命中本容器 returns 签名；`refresh` / `animation` 的 target 是本容器内 widget 全路径，refresh 目标必须声明 `on_refreshed`。
- `async` = `{open: bool, goto?: string}`：`open: true` 时同步流程仍按 `goto` 继续；异步完成转 `async.goto`（省略或 `$end` 表示结束），`async.goto` 必须指向后续 step 或 `$end`。
- 页面 `when` 分支为 `{inputs: list<string>,description,goto}`，`inputs` 每项都必须在本步 `input` 中声明，可同时判断多个输入值；`description` 是触发条件的业务描述（软约束，不是表达式）；flow 与 cap.services 的 when 同形。
- 页面动作不再支持 `kind=perm` 或 `permissions`；权限由 flow step 的 `permissions` 与 `platform.rbac.requirements.flows` 双向对齐。
- `steps[].errors` 为 `{error, show, description, sources}`；`show` ∈ `inline|toast|field|alert|page`；`sources` 必须指向实际产生该错误的 flow step（字符串 stepRef），错误码必须已声明；operations 的错误覆盖 operation 的错误闭包。
- 每个 action 必须被 trigger、init、topic、生命周期等引用，且 binding 与 `used_by` 由 checker/gen-graph 精确对账。
- 所有 toast 类展示统一调用 `feature.popups.common_toast`；页面/iframe/popup 不得直接渲染 `_widgets.feedback.toast`。

## 4. flow：operations / rules / steps

```yaml
id: feature.flows.account
summary: "账号流程"
owner_client: platform.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: Account
  pages: [feature.pages.account_list]
  iframes: []
  popups: []
  protocols: []
  exports: [feature.flows.account.operations.create]
operations:
  - id: create
    summary: "创建账号"
    export: true
    params: []
    returns:
      - { id: err, type: error, value: "*", nullable: false, description: "错误" }
    steps:
      - id: create
        summary: "执行"
        kind: frontend
        input: []
        output: []
        errors: []
        rules:
          - feature.flows.account.rules.example
        goto: $end
    used_by: [feature.pages.account_create.actions._submit.steps.call]
rules:
  - { id: example, summary: "规则说明", used_by: [feature.flows.account.operations.create.steps.create] }
```

- `operations[].export` 控制是否可被容器 `kind=operations` 调用；调用方生成 `used_by`，`info.exports` 精确列出全部导出 operation。
- `operations[].params/returns` 允许为空；除 `err` 外 return 的 `value` 必须引用前序 step output；最后一项必须是 `{id: err, type: error, value: "*"}`。
- `operations[].params[].validation` 必填且不得为空白，必须是该参数校验逻辑的自然语言描述（不是表达式或伪代码）；`operations[].params[].type`、`default` 与 `nullable` 规则保持不变。
- flow step 的 `kind` 为 `frontend | backend | when`；每个 step 至少一条 `rules`，元素为 `feature.flows` 规则 ID；不再声明 `implemented_by`，不继承后端 service/lifecycle 规则。
- flow `steps[].errors[].sources` 的每项是对象 `{code?, err}`：`code` 是协议声明的业务码，`err` 是 `platform.i18n.*` 字符串 ID，由 checker 与 protocol/错误码表逐项对账；不再接受旧的协议路径字符串。
- flow `info.pages/iframes/popups/protocols/exports` 都是生成字段，需与全部容器调用和 step 集合精确一致；flow 只声明 operations，operation 是唯一入口，每个 operation 必须被调用方或 `used_by` 追踪。
- flow 的 `info.protocols` 可以为空（纯 frontend flow）；非空时必须等于全部 step.protocol 的并集。
- 权限使用 `platform.rbac.requirements.flows`；service 权限使用 `requirements.services`；协议权限使用 `requirements.protocols`。

## 5. 不做的事

- 不定义组件样式、间距、颜色与像素坐标；只定义 widget 类型、事件、变体和区域。
- 不在 feature 契约引用 `data.tables` / `data.queries` / `data.storage`。
- 不手写 `used_by`、`exports`、`routes`、`publishers`、`subscribers` 等生成字段。
- 不复制 service 内部 query/table 链到 flow；flow 只通过 operation/step/protocol 引用协议与规则。
