# 功能契约（features）

功能契约描述页面容器、交互步骤与业务流程：页面里有什么、能做什么、如何调用后端协议。结构以 `contracts/_meta/feature.pages.yaml`、`feature.iframes.yaml`、`feature.popups.yaml`、`feature.flows.yaml`、`feature.routes.yaml` 与 `feature.widgets.yaml` 为准；本文件只解释模型。

## 1. 文件职责

| 文件 | 内容 |
|---|---|
| `routes.yaml` | 按 client 分组的四类静态路由：`index` / `pages` / `iframes` / `popups`，以及 `redirects`、`not_found` 与公共业务码统一视图处理 `codes` |
| `pages/*.yaml` | 顶层路由页面容器：`info`、`ui` 五槽位、`sources`、`actions` |
| `iframes/*.yaml`、`popups/*.yaml` | 嵌入框架与弹窗/抽屉容器：与 page 共用 `info`、`sources`、`actions` 模型，`ui` 是 widget 列表 |
| `topics.yaml` | 全局 topic：payload、publishers / subscribers（均由 gen-graph 写回）；容器 `info.topics` 的 `list<{topic,consumer}>` 是手写订阅事实第一真相源 |
| `widgets.yaml` | `group → widget → variant → [完整 widget 路径]` 使用注册表（由 `gen-widget-usage` 生成） |
| `flows/*.yaml` | 业务 `operations`（params/returns/steps）、`info`（业务名/三类容器引用/协议/导出）、`rules` |

`feature.*` 之间不再使用旧的平面 routes / 内联 `props` / page `kind=perm` 模型。规则内嵌在 flow 的 `rules:` 中（`id/summary/used_by`），只承载前端流程规则；每个 flow step 的 `rules` 是 `list<string>`，只写当前 step 自身引用的 `feature.flows.<file>.rules.<id>`，不再有 `implemented_by`，也不再带入 service/lifecycle 底层规则；`rules[].used_by` 由 gen-graph 与 flow step.rules 双向对账。operation 通过 `export: true` 对外导出，并由 `info.exports` 精确登记。

## 2. 关联关系

```
routes.yaml index/pages  ───────────────> feature.pages
routes.yaml iframes/popups ─────────────> feature.iframes / feature.popups
routes.yaml codes ──────────────────────> 公共业务码 {kind,target} 统一视图处理（命中码在容器 errors 中过滤）
container.actions[].steps[].operation ──> flows.operations（必须 export: true）
flows.info.pages/iframes/popups ────────> 直接调用 operation 的三类容器（gen-graph 写回）
flows.info.protocols ───────────────────> 全部 step.protocol 并集（gen-graph 写回）
flows.info.exports ─────────────────────> 全部 export: true 的 operation（gen-graph 写回）
flows.operations[].used_by ─────────────> 调用该 operation 的容器 action step（gen-graph 写回）
container.info.flows ──────────────────> 引用到的 flow step 完整 ID（gen-graph 写回，对账 flows.info.exports）
container.widget.widget ────────────────> _widgets 变体，或 feature.iframes.<id> 可复用内联页面
container.widget.bind ──────────────────> sources.<sourceKey>（display 必须）或 info.params/returns.<signature>
container.sources.<key>.schemas[] ────────> {id, type, fields}：schema 变量与递归字段树（支持 fields 嵌套）
container.sources.<key>.actions[] ───────> {kind, action, values}：values 显式连接本来源 schema 与动作 params/returns
container.info.routes ──────────────────> entry/exit/pages/iframes/popups（gen-graph 写回；嵌入 iframe 继承宿主 entry/exit）
container.info.topics ─────────────────> feature.topics.broadcasts[].subscribers 与 action.used_by（gen-graph 写回；info.topics 是手写第一真相源）
steps.broadcasts ───────────────────────> topics.yaml publishers（gen-graph 写回）
flows.rules[].used_by ──────────────────> flow step（gen-graph 写回）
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
  routes: { entry: [], exit: [], pages: [], iframes: [], popups: [] }
  topics: [ ]
  flows: [ ]
  exports: []
  inits: [feature.pages.account_list.actions.loadList]
ui:
  page: _widgets.page.dashboard.variants.default
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: emptyState
      summary: "页面空态提示"
      kind: feedback
      widget: _widgets.feedback.empty_state.variants.default
sources: { }
actions:
  loadList:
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
- action key 与 flow operation id 一律 lowerCamelCase，不再用 `_` 前缀区分是否 export；`export` 字段单独表达导出语义。`owner_client` 必须是 `platform.registry.clients` 中登记的 client，并与路由挂载 client 一致。
- `info.params` / `info.returns`：按签名分组的 KV，字段可省略；没有入参 / 出参时整个字段必须省略，不写 `default: []`、`{}` 或空签名列表。`ui` 的进入/退出签名通过 `views` 的 input/output id 匹配。
- `info` 字段顺序为 `name → deprecated → params → returns → routes → topics → flows → exports → inits`；`info.topics` 是手写的 `list<{topic,consumer}>`（`topic` 为完整 topic ID，`consumer` 为本容器动作完整 ID），是订阅事实第一真相源；`info.flows` 是引用的 flow step 完整 ID 列表（与 flows.info.exports 对账，由 gen-graph 写回）；`info.inits` 是容器挂载时执行的动作完整 ID。
- `info.routes` 是五张生成表：`entry[{action,value?}]`、`exit[{action,value?}]`、`pages/iframes/popups[{target,action}]`（target 在 action 前）。`value` 是实际命中的 params/returns 签名 key；没有命中签名时省略 value，不写 `default` 占位。由 `gen-graph` 从全部容器的 `views` 步骤（含 errors.show 的 alert/toast 入口）、根路由与 not_found 计算后写回，禁止手写漂移。
- 通过 `page_widget.widget: feature.iframes.<id>` 嵌入宿主的内联页面与宿主一起打开/关闭：其 `info.routes.entry/exit` 继承宿主页面的 entry/exit（宿主也可递归继承）；若内联页面还可通过 `iframe_in/iframe_out` 单独打开/关闭，则自身 action 引用也并入 entry/exit。内联页面不再作为只能由页面动作弹出的独立弹框。

### 3.2 sources 与 bind

- `sources.<key>.schemas` 是 `list<object>`，每项为 `{id, type, fields}`：`id` 是 lowerCamelCase 的代码变量名，在所属来源内唯一；`type` 与递归 `fields` 描述这一组来源数据。`sources.<key>.actions[]` = `{kind, action, values}`：`action` 必须是本容器真实动作，`kind: to_params` 表示 values 选中的 schema 顶层字段提供动作参数，`kind: by_returns` 表示 values 选中的 schema 类型取自动作返回值，不再声明 `field`。
- `sources.<key>.actions[].values` 必填、非空且不允许重复，每项是从 `sources` 开始的完整路径 `sources.<当前sourceKey>.schemas.<id>`，只能引用同一 source 的真实 schema。脚本双向对账：每个 values 都必须解析到存在的 schema；每个 schema 至少被一个 values 引用；`kind=to_params` 时每个动作必填参数都必须被选中 schema 的顶层字段覆盖、每个选中 schema 至少贡献一个参数，同名参数类型兼容（有默认值的可选参数可省略）；`kind=by_returns` 时每个动作 return 类型都必须被选中 schema 类型覆盖、每个选中 schema 至少匹配一个 return。
- `schemas[].fields[]` 为 `{id, description, value, type, nullable, default?, edit?, validation?, autocomplete?, secret?, fields?}`（`id` 在 `description` 前）。`value` 必须由所属 `schemas.type` 的值加 `.` 再拼该类型真实存在的字段路径构成，支持逐级字段与数组段（如 `items[].id`）；结构化（object/list/set/array/map）字段可在其 `fields` 下递归列出子字段，子字段 `value` 仍使用同一 schema.type 起算的完整路径。字段 `type`、`nullable` 必须与 `value` 指向的来源字段兼容。
- `fields[].description` 是业务语义软约束描述；`edit: true` 的字段必须声明非空 `validation`，用自然语言写清校验内容，不能写表达式或伪代码，并且必须被 step 输入以 `params.<id>` 消费。
- `widget.bind` 是组件展示数据的绑定列表：`kind=display` 时必须非空且每一项都必须引用 `sources.<sourceKey>`，不能绑定 `info` 来绕过数据来源；其他 kind 视需要声明，可引用 `sources.<sourceKey>` 或 `info.params.<signature>` / `info.returns.<signature>`，不展示数据时省略。`sources.<key>.widgets` 必须与绑定 `sources.<key>` 的 widget 完整路径双向精确一致；`sources.actions` 不推导 `used_by`。不展示数据的静态提示应使用 `feedback` 或删除，不得伪装成 `display`。

### 3.3 ui 与 widget

- 页面 `ui` 字段顺序：`page → header → footer → nav → aside → body`；`ui.page` 必填并引用 `_widgets.page.<widget>.variants.<variant>`。iframe/popup 的 `ui` 直接是 widget 列表。
- page_widget 字段顺序：`id → summary → kind → widget → bind → enable → visible → on_showed → on_hided → on_refreshed → triggers → container → children`。`kind` 必填，枚举为 `layout | navigation | input | display | action | feedback`；`widget` 可引用 `_widgets.<kind>.<widget>.variants.<variant>`（一级分组必须等于 kind），也可引用 `feature.iframes.<id>` 作为可复用内联页面。`kind=layout` 只能引用 `_widgets.layout`，必须声明 `container` 且 `children` 至少一项；非 layout 不得声明 `container` 或 `children`。布局由 `kind=layout` 的 `widget` 表达，`container` 不再有 `layout` 字段。`kind=display` 必须有非空 `bind` 且只引用 `sources`；其他 kind 的 bind 按需声明。
- `triggers[]` = `{event, action, summary}`；`event` 由目标 widget 的 `_widgets` 声明；`action` 是本容器动作完整 ID。`enable` 已上移为 page_widget.enable（启用守卫动作，必须声明 boolean enabled return）；`visible` 守卫同理。
- `container` 只属于 `kind=layout`，字段为 `{scroll, overflow, stretch}`；`kind=layout` 必须同时声明 `container` 与非空 `children`，`container`/`children` 不可出现在其他 kind 上。

### 3.4 actions、steps、views 与 async

- 动作字段：`summary/params/returns/steps`。`params[]` = `{id,type,nullable,default?,description}`；`returns[]` = `{id,type,value,nullable,description}`。
- `steps[].kind` 只能是 `operations | actions | broadcasts | providers | views | when`；每步必须声明 `input/output/errors` 与 `goto`，`goto` 只能指向后续 step 或 `$end`。`kind=providers` 时必须声明非空 `provider` 自然语言步骤描述（不是表达式或伪代码），其他 kind 不得声明 `provider`。
- `steps[].views.kind` 只能是：`page_in | page_out | iframe_in | iframe_out | popup_in | popup_out | visible | refresh | animation`。`*_in` 的 target 是对应容器的完整 ID 且 input 命中目标 params 签名；`*_out` 必须 target 当前容器且 output 命中本容器 returns 签名；`visible` 控制 widget 显示/隐藏，`visible` / `refresh` / `animation` 的 target 是本容器内 widget 全路径，refresh 目标必须声明 `on_refreshed`。
- `async` = `{open: bool, goto?: string}`：`open: true` 时同步流程仍按 `goto` 继续；异步完成转 `async.goto`（省略或 `$end` 表示结束），`async.goto` 必须指向后续 step 或 `$end`。
- 页面 `when` 分支为 `{inputs: list<string>,description,goto}`，`inputs` 每项都必须在本步 `input` 中声明，可同时判断多个输入值；`description` 是触发条件的业务描述（软约束，不是表达式）；flow 与 cap.services 的 when 同形。
- 页面动作不再支持 `kind=perm` 或 `permissions`；权限由 flow step 的 `permissions` 与 `platform.rbac.requirements.flows` 双向对齐。
- `steps[].errors` 为 `{error, code?, show, sources}`；`show` 为 `{kind, title, target}`（title 在 kind 后），`kind` ∈ `page|iframes|alert|field|toast`：page/iframes 指向对应容器 ID，alert 固定指向 `feature.popups.common_alert`，toast 固定指向 `feature.popups.common_toast`，field 指向本容器 widget 全路径；`sources` 必须指向实际产生该错误的 flow step（字符串 stepRef），错误码必须已声明；operations 的错误覆盖 operation 的错误闭包。`feature.routes.codes` 当前登记 10002（未认证）→ 登录页、10006（限流）→ 通用轻提示、10007（服务端错误）→ 通用提示框、60020/60021（令牌无效/过期）→ 登录页；命中这些公共业务码的容器 errors 必须移除，对账错误闭包时自动过滤。
- 每个 action 必须被 trigger、init、topic、生命周期等引用；`widget.triggers` 与 `actions.used_by` 双向精确对账：每个 trigger 的 widget 路径必须出现在目标 action 的 `used_by`，每条 `used_by` widget 路径必须由该 widget 的 trigger 或生命周期引用产生，同时计入 init/topic 等来源，由 checker/gen-graph 防止悬空与漂移。
- 所有 toast 类展示统一调用 `feature.popups.common_toast`（自动消失、可叠加）；alert 类提示统一引用 `feature.popups.common_alert`（不自动消失，用户主动 close）；页面/iframe/popup 不得直接把 alert/toast 作为 UI widget 渲染，也不得直接渲染 `_widgets.feedback.toast`。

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
    used_by: [feature.pages.account_create.actions.submit.steps.call]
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
- 不手写 `used_by`、`exports`、`flows`、`routes`、`publishers`、`subscribers` 等生成字段；`info.topics` 是手写订阅事实第一真相源。
- 不复制 service 内部 query/table 链到 flow；flow 只通过 operation/step/protocol 引用协议与规则。
