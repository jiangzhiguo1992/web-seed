# 功能契约（view）

功能契约描述页面容器、交互步骤与业务流程：页面里有什么、能做什么、如何调用后端协议。结构以 `contracts/_meta/view.pages.yaml`、`view.iframes.yaml`、`view.popups.yaml`、`view.flows.yaml`、`view.routes.yaml` 与 `view.widgets.yaml` 为准；本文件只解释模型。

## 1. 文件职责

| 文件 | 内容 |
|---|---|
| `routes.yaml` | 按 client_<name> 分组的四类静态路由：`index` / `pages` / `iframes` / `popups`，以及 `redirects`、`not_found` 与公共业务码统一视图处理 `codes` |
| `pages/*.yaml` | 顶层路由页面容器：`info`、`ui` 五槽位、`sources`、`actions` |
| `iframes/*.yaml`、`popups/*.yaml` | 内联嵌入视图与弹窗/抽屉容器：与 page 共用 `info`、`sources`、`actions` 模型，`ui` 是 widget 列表；iframe 仍归属 owner_client，可在 view.routes 与 plug.registry 中登记 |
| `topics.yaml` | 按 client_<name> 归属的 topic：payload、publishers / subscribers（均由 gen-graph 写回）；容器 `info.topics` 的 `list<{topic,consumer}>` 是手写订阅事实第一真相源 |
| `widgets.yaml` | `group → widget → variant → [完整 widget 路径]` 使用注册表（由 `gen-widget-usage` 生成） |
| `flows/*.yaml` | 业务 `operations`（params/returns/steps）、`info`（业务名/三类容器引用/协议/导出）、`rules` |

`view.*` 之间不再使用旧的平面 routes / 内联 `props` / page `kind=perm` 模型。规则内嵌在 flow 的 `rules:` 中（`id/summary/used_by`），只承载前端流程规则；每个 flow step 的 `rules` 是 `list<string>`，只写当前 step 自身引用的 `view.flows.<file>.rules.<id>`，不再有 `implemented_by`，也不再带入 service/lifecycle 底层规则；`rules[].used_by` 由 gen-graph 与 flow step.rules 双向对账。operation 通过 `export: true` 对外导出，并由 `info.exports` 精确登记。

### 1.1 页面契约与视觉实现的边界

- `view.pages` / `view.iframes` / `view.popups` 只声明 widget 的身份、variant、`bind` 到 `sources`/`info` 的关系，以及动作、生命周期等结构事实；**不声明 `_widgets` 的视觉属性、组件 props/slots，也不规定 widget 内部子部件与数据的映射**。
- widget 展示哪些已绑定字段、如何把数据映射到内部子部件、布局与视觉呈现，属于实现层（AI）的视觉设计职责，契约不约束。`_widgets` 中的 `props`/`renders`/`parts`/配方是组件实现接口与设计系统资料，不是页面需要填写的实例属性。
- 实现层必须消费并展示 `bind` 指定的全部数据；不得以“契约没有规定怎么展示”为由漏展示数据。数据是否应展示由 `sources` 与绑定决定，展示形式由实现决定。
- 需要改变数据内容时，改 `sources`/字段与 `bind`；需要改变视觉表现时，改 widget 实现或样式系统，不回写 `view.pages` / `view.iframes` / `view.popups` 的 widget 属性。

## 2. 关联关系

```
routes.yaml index/pages ────────────────> view.pages
routes.yaml iframes/popups ─────────────> view.iframes / view.popups
routes.yaml codes ──────────────────────> 公共业务码 {kind,target} 统一视图处理（命中码在容器 errors 中过滤）
container.actions[].steps[].operation ──> flows.operations（必须 export: true）
flows.info.pages/iframes/popups ────────> 直接调用 operation 的三类容器（gen-graph 写回）
flows.info.protocols ───────────────────> 全部 step.protocol 并集（gen-graph 写回）
flows.info.exports ─────────────────────> 全部 export: true 的 operation（gen-graph 写回）
flows.operations[].used_by ─────────────> 调用该 operation 的容器 action step（gen-graph 写回）
container.info.flows ──────────────────> 引用到的 flow step 完整 ID（gen-graph 写回，对账 flows.info.exports）
container.widget.widget ────────────────> _widgets 变体，或 view.iframes.<id> 可复用内联页面
container.widget.bind ──────────────────> sources.<sourceKey>（display 必须）或 info.params/returns.<signature>；嵌入 iframe 时按变量 id 与数据类型匹配其 params 签名
container.sources.<key>.schemas[] ────────> {id, type, fields}：schema 变量与递归字段树（支持 fields 嵌套）
container.sources.<key>.actions[] ───────> {kind, action, values}：values 显式连接本来源 schema 与动作 params/returns
container.info.routes ──────────────────> pages/iframes/popups 均有 entry/exit/pages/iframes/popups（各 family 的 entry 形状不同；gen-graph 写回）
container.info.topics ─────────────────> view.topics.client_<name>.<topic>.subscribers 与 action.used_by（gen-graph 写回；info.topics 是手写第一真相源）
steps.broadcasts ───────────────────────> topics.yaml publishers（gen-graph 写回）
flows.rules[].used_by ──────────────────> flow step（gen-graph 写回）
```

## 3. 三类容器：info / ui / sources / actions

三类容器共享同一套 schema；路由页面用 `ui.page` 引用 `_widgets.page` 的页面外壳，再声明固定五槽位 `header/footer/nav/aside/body`；iframe/popup 的 `ui` 是 widget 列表。

```yaml
id: view.pages.account_list
summary: "账号列表"
owner_client: plug.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: AccountListPage
  routes: { entry: [], exit: [], pages: [], popups: [] }
  topics: [ ]
  flows: [ ]
  exports: []
  inits: [view.pages.account_list.actions.loadList]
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
        operation: view.flows.account.operations.list_accounts
        goto: $end
```

### 3.1 info

- `info.name` 是 TS 页面组件名（PascalCase 且以 `Page` 结尾），不再与文件 stem 相同；文件 ID 仍由文件 stem 派生；flow 的 `info.name` 是 PascalCase 业务名（位于 `info.pages` 前，不带统一后缀，跨全部 flow 唯一）。
- action key 与 flow operation id 一律 lowerCamelCase，不再用 `_` 前缀区分是否 export；`export` 字段单独表达导出语义。`owner_client` 必须是 `plug.registry.clients` 中登记的 client，并与路由挂载 client 一致。
- `info.params` / `info.returns`：按签名分组的 KV，字段可省略；没有入参 / 出参时整个字段必须省略，不写 `default: []`、`{}` 或空签名列表。pages/iframes/popups 都支持 params/returns。page 的 views input 按 input id 匹配且 type 必须与目标 params 一致（必填项全覆盖）；popup 的 `popup_in` input 同理；iframe 的 params 由宿主 widget.bind 的变量 id 与数据类型匹配。
- `info` 字段顺序为 `name → deprecated → params → returns → routes → topics → flows → exports → inits`；`info.topics` 是手写的 `list<{topic,consumer}>`（`topic` 为完整 topic ID，`consumer` 为本容器动作完整 ID），是订阅事实第一真相源；`info.flows` 是引用的 flow step 完整 ID 列表（与 flows.info.exports 对账，由 gen-graph 写回）；`info.inits` 是容器挂载时执行的动作完整 ID。
- `info.routes` 按容器族区分生成字段：pages 为 `entry[{action,value?}]`、`exit[{action,value?}]`、`pages/iframes/popups[{target,action}]`；iframes 为 `entry[{view,value?}]`、`exit[{action,value?}]`、`pages/iframes/popups[{target,action}]`；popups 为 `entry[{view,action,value?}]`、`exit[{action,value?}]`、`pages/iframes/popups[{target,action}]`。entry 的 `value` 是命中的 params/returns 签名 key，没有命中签名时省略，不写 `default` 占位。
- 名称边界：`view.routes.<clientKey>.iframes` 是 client 的 URL 路由挂载列表（项为 `{title,id,path,iframe}`），只被 route checker 与 index 解析；容器 `info.routes.iframes` 是 `iframe_in` step 的出边索引（项为 `{target,action}`）。顶层 iframe 路由不会生成容器 `info.routes.entry`，`page_widget` 嵌入或 `iframe_in` 也不会自动生成顶层 route。clientKey 是 `client_<name>`，必须与注册表 client `<name>` 对应；顶层统一带前缀，不需要再靠保留字段规避冲突。路由 `id` 只在 client 内唯一（完整 ID 带 client），`path` 在所有 client 间全局唯一。
- iframe 的 `routes.entry.view` 是完整宿主 view ID（page/iframe/popup），由宿主 `page_widget.widget: view.iframes.<id>` 的实际嵌入或 `iframe_in` 打开关系生成；多个宿主和同一宿主多次引用按 `(view,value)` 去重。iframe 之间不得形成嵌入环。宿主 `widget.bind` 的变量 id 与数据类型集合必须唯一命中 iframe 的一个 `info.params` 签名（source schema.id 或宿主 info 项 id 与 params.id 同名且类型一致），`iframe_in` 按 step.input id 命中签名并校验必填参数覆盖与来源类型一致，命中的 key 写入 `entry.value`；无 params 时不得给宿主传递 bind 数据且省略 value。
- popup 的 `routes.entry.view` 是包含该 action 的宿主 view 完整 ID，`entry.action` 是 `popup_in` step 或 `errors.show` 的 alert/toast 所在 step，`entry.value` 是该 `popup_in` step.input 命中的 params 签名 key；`routes.exit` 覆盖 `popup_out` step 并记录命中的 returns 签名。iframe 与 popup 的返回值同样由 `info.returns` 声明，调用方通过 `iframe_out`/`popup_out` 的 output 对账。

### 3.2 sources 与 bind

- `sources.<key>.schemas` 是 `list<object>`，每项为 `{id, type, fields}`：`id` 是 lowerCamelCase 的代码变量名，在所属来源内唯一；`type` 与递归 `fields` 描述这一组来源数据。`sources.<key>.actions[]` = `{kind, action, values}`：`action` 必须是本容器真实动作，`kind: to_params` 表示 values 选中的 schema 顶层字段提供动作参数，`kind: by_returns` 表示 values 选中的 schema 类型取自动作返回值，不再声明 `field`。
- `sources.<key>.actions[].values` 必填、非空且不允许重复，每项是从 `sources` 开始的完整路径 `sources.<当前sourceKey>.schemas.<id>`，只能引用同一 source 的真实 schema。脚本双向对账：每个 values 都必须解析到存在的 schema；每个 schema 至少被一个 values 引用；`kind=to_params` 时每个动作必填参数都必须被选中 schema 的顶层字段覆盖、每个选中 schema 至少贡献一个参数，同名参数类型兼容（有默认值的可选参数可省略）；`kind=by_returns` 时每个动作 return 类型都必须被选中 schema 类型覆盖、每个选中 schema 至少匹配一个 return。
- `schemas[].fields[]` 为 `{id, description, value, type, nullable, default?, edit?, validation?, autocomplete?, secret?, fields?}`（`id` 在 `description` 前）。`value` 必须由所属 `schemas.type` 的值加 `.` 再拼该类型真实存在的字段路径构成，支持逐级字段与数组段（如 `items[].id`）；结构化（object/list/set/array/map）字段可在其 `fields` 下递归列出子字段，子字段 `value` 仍使用同一 schema.type 起算的完整路径。字段 `type`、`nullable` 必须与 `value` 指向的来源字段兼容。
- `fields[].description` 是业务语义软约束描述；`edit: true` 的字段必须声明非空 `validation`，用自然语言写清校验内容，不能写表达式或伪代码，并且必须被 step 输入以 `params.<id>` 消费。
- 路由页的 `:param` 集合必须等于唯一一个 `info.params` 签名的参数集合，且路径参数必须 `required: true`；`info.inits` 的每个动作必须承接页面 `info.params` 并集的全部参数（同名、类型一致、required 对齐），并集外参数要么有 `default`，要么必须由本容器 `sources.actions[kind=to_params]` 的选中 schema 顶层字段提供；每个页面 `info.params` 必须被 initializer 承接、被步骤以完整 `info.params` 路径消费或被 widget 绑定。
- 容器的每个 `info.returns` 项必须至少被一个当前容器 `*_out` step 的 `output` 产出，不得声明无生产者/无人返回的出参；`actions.steps[]` 中除 `views.*_out` 外每个 `output` 必须被后续 `step.input` 或本动作 `returns.value` 消费；`views.*_out` 的每个 `output` 必须有同名 `step.input` 提供真实来源，类型兼容且 nullable 不得收窄，`step.input` 也不得出现没有 output 的多余参数层。
- `widget.bind` 是组件展示数据的绑定列表：`kind=display` 时必须非空且每一项都必须引用 `sources.<sourceKey>`，不能绑定 `info` 来绕过数据来源；其他 kind 视需要声明，可引用 `sources.<sourceKey>` 或 `info.params.<signature>` / `info.returns.<signature>`，不展示数据时省略。`sources.<key>.widgets` 必须与绑定 `sources.<key>` 的 widget 完整路径双向精确一致；`sources.actions` 不推导 `used_by`。不展示数据的静态提示应使用 `feedback` 或删除，不得伪装成 `display`。
- 当 widget 引用 `view.iframes.<id>` 时，widget.bind 的变量集合来自所绑定 sources 的 {schema.id, schema.type} 或宿主 info 签名项的 {id, type}；必须与目标 iframe 的恰好一个 params 签名唯一匹配（schema.id 必须与 params.id 同名、类型一致，必填参数全部被绑定，每个绑定值都对应签名中的项），否则 checker 报错。多个宿主可以命中不同签名；没有声明 params 的 iframe 不允许宿主绑定数据。

### 3.3 ui 与 widget

- 页面 `ui` 字段顺序：`page → header → footer → nav → aside → body`；`ui.page` 必填并引用 `_widgets.page.<widget>.variants.<variant>`。iframe/popup 的 `ui` 直接是 widget 列表。
- page_widget 字段顺序：`id → summary → kind → widget → bind → disabled → visible → on_showed → on_hided → on_refreshed → on_focused → triggers → container → children`。`kind` 必填，枚举为 `layout | navigation | input | display | action | feedback`；`widget` 可引用 `_widgets.<kind>.<widget>.variants.<variant>`（一级分组必须等于 kind），也可引用 `view.iframes.<id>` 作为可复用内联页面。`kind=layout` 只能引用 `_widgets.layout`，必须声明 `container` 且 `children` 至少一项；非 layout 不得声明 `container` 或 `children`。布局由 `kind=layout` 的 `widget` 表达，`container` 不再有 `layout` 字段。`kind=display` 必须有非空 `bind` 且只引用 `sources`；其他 kind 的 bind 按需声明。
- `triggers[]` = `{event, summary, action, params}`；`event` 是物理交互事件且必须由目标 widget 的 `_widgets` 声明；`action` 是本容器动作完整 ID；`params` 必填，是当前 widget.bind 所绑定 sources 的 schema 全路径列表，且必须与该 source 对应该 action 的 `to_params` 绑定精确一致。`disabled`（原 `enable`）是 page_widget 的启用性守卫动作引用，必须声明 boolean enabled return；`visible` 守卫同理。
- `container` 只属于 `kind=layout`，字段为 `{scroll, overflow, stretch}`；`kind=layout` 必须同时声明 `container` 与非空 `children`，`container`/`children` 不可出现在其他 kind 上。

### 3.4 actions、steps、views 与 async

- 动作字段：`summary/params/returns/steps`。`params[]` = `{id,type,nullable,default?,description}`；`returns[]` = `{id,type,value,nullable,description}`。
- `steps[].kind` 只能是 `operations | actions | broadcasts | providers | views | when`；每步必须声明 `input/output/errors` 与 `goto`，`goto` 只能指向后续 step 或 `$end`。`kind=providers` 时必须声明非空 `provider` 自然语言步骤描述（不是表达式或伪代码），其他 kind 不得声明 `provider`。
- `steps[].views.kind` 只能是：`page_in | page_out | iframe_in | iframe_out | popup_in | popup_out | disable | visible | refresh | focus | animation`。`page_in/iframe_in/popup_in` 的 target 是对应容器的完整 ID 且 input 命中目标 params 签名；`page_out/iframe_out/popup_out` 的目标是当前容器且 output 按 id 命中当前容器 returns 签名、覆盖 required 项、type 与 return 项一致；`disable/visible/refresh/focus` 的 target 是本容器内 widget 全路径，且分别要求目标声明 `disabled`/`visible`/`on_refreshed`/`on_focused`；`disabled`/`visible`/`on_refreshed`/`on_focused` 声明还必须分别被至少一个 `disable`/`visible`/`refresh`/`focus` 目标引用；`animation` 的 target 也是本容器 widget 全路径，但不约束目标额外声明。
- `async` = `{open: bool, wait: bool, goto?: string}`：`wait` 必填、默认 `true`，表示同步流程是否等待当前异步返回；`wait=false` 时必须声明 `async.goto`，`wait=true` 时可省略（等待完成后按步骤自身 `goto` 继续）。`wait=false` 时该 step 的输出只能由 `async.goto` 完成分支可达的后续步骤消费，普通 `goto`/when 分支和 action `returns` 不得读取；`wait=true` 时等待完成后可按普通分支消费。`async.goto` 仅在 `open=true` 时可写，非 `$end` 时必须指向后续 step 或 `$end`。
- 页面 `when` 分支为 `{inputs: list<string>,description,goto}`，`inputs` 每项都必须在本步 `input` 中声明，可同时判断多个输入值；`description` 是触发条件的业务描述（软约束，不是表达式）；flow 与 biz.services 的 when 同形。
- 页面动作不再支持 `kind=perm` 或 `permissions`；权限由 flow step 的 `permissions` 与 `plug.rbac.requirements.flows` 双向对齐。
- `steps[].errors` 为 `{error, code?, show, sources}`，flow step 的 `error` 与 `code` 一并透传到 view，`code` 比对必须与 flow 声明一致；`show` 为 `{kind, title, target}`（title 在 kind 后），`kind` ∈ `page|iframes|alert|field|toast`：page/iframes 分别指向 `view.pages`/`view.iframes` 完整 ID，alert 固定指向 `view.popups.common_alert`，toast 固定指向 `view.popups.common_toast`，field 指向本容器 widget 全路径；`sources` 必须指向实际产生该错误的 flow step（字符串 stepRef），错误码必须已声明；operations 的错误覆盖 operation 的错误闭包。`view.routes.codes` 当前登记 10002（未认证）→ 登录页、10006（限流）→ 通用轻提示、10007（服务端错误）→ 通用提示框、60020/60021（令牌无效/过期）→ 登录页；命中这些公共业务码的容器 errors 必须移除，对账错误闭包时自动过滤。
- 每个 action 必须被 trigger、init、topic、生命周期等引用；`widget.triggers` 与 `actions.used_by` 双向精确对账：每个 trigger 的 widget 路径必须出现在目标 action 的 `used_by`，每条 `used_by` widget 路径必须由该 widget 的 trigger 或生命周期引用产生，同时计入 init/topic 等来源，由 checker/gen-graph 防止悬空与漂移。
- 所有 toast 类展示统一调用 `view.popups.common_toast`（自动消失、可叠加）；alert 类提示统一引用 `view.popups.common_alert`（不自动消失，用户主动 close）；页面/iframe/popup 不得直接把 alert/toast 作为 UI widget 渲染，也不得直接渲染 `_widgets.feedback.toast`。

## 4. flow：operations / rules / steps

```yaml
id: view.flows.account
summary: "账号流程"
owner_client: plug.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: Account
  pages: [view.pages.account_list]
  iframes: []
  popups: []
  protocols: []
  exports: [view.flows.account.operations.create]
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
          - view.flows.account.rules.example
        goto: $end
    used_by: [view.pages.account_create.actions.submit.steps.call]
rules:
  - { id: example, summary: "规则说明", used_by: [view.flows.account.operations.create.steps.create] }
```

- `operations[].export` 控制是否可被容器 `kind=operations` 调用；调用方生成 `used_by`，`info.exports` 精确列出全部导出 operation。
- `operations[].params/returns` 允许为空；除 `err` 外 return 的 `value` 必须引用前序 step output；最后一项必须是 `{id: err, type: error, value: "*"}`。
- `operations[].params[].validation` 必填且不得为空白，必须是该参数校验逻辑的自然语言描述（不是表达式或伪代码）；`operations[].params[].type`、`default` 与 `nullable` 规则保持不变。
- flow step 的 `kind` 为 `frontend | backend | when`；每个 step 至少一条 `rules`，元素为 `view.flows` 规则 ID；不再声明 `implemented_by`，不继承后端 service/lifecycle 规则。backend step 的 input（认证注入的 accountID/accessToken 除外）必须命中目标 protocol request 的 path/query/header/body 到 service 参数的实际映射，且覆盖 required 的 path/query/header 输入与 required request body 的必填字段/非空对象；协议未接线的 service 参数不得出现在 flow step 输入中。
- 可选对象参数允许整体省略；但它一旦被 flow step 通过任意直接字段部分提供，必须传整体参数或覆盖该对象全部 required 字段（全部字段可选的仅需至少一个字段），由 `flow-step-io` 校验。
- 校验分工：`flow-step-protocol` 负责协议边界（必填 path/query/header/body 输入覆盖、输入必须命中 request 映射、成功响应字段映射，同一缺失输入只报一次）；`flow-step-io` 负责流程内部 step/operation 之间的引用类型、nullable、消费，以及非协议必填的 service 必填参数缺失；归一化失败由 `http-shape` 报错，不补报必填缺失。
- flow `steps[].errors` 的每项是 `{error, code?, sources}`：`error` 是错误全限定 ID，`code` 是协议声明的业务码并原样透传到 view 的同名 `error`/`code` 字段，`sources` 是非空来源 ID 字符串列表（self、流程规则、flow step 或 protocol 具体响应）；checker 与 protocol/错误码表逐项对账。
- flow `info.pages/iframes/popups/protocols/exports` 都是生成字段，需与全部容器调用和 step 集合精确一致；flow 只声明 operations，operation 是唯一入口，每个 operation 必须被调用方或 `used_by` 追踪。
- flow 的 `info.protocols` 可以为空（纯 frontend flow）；非空时必须等于全部 step.protocol 的并集。
- 权限使用 `plug.rbac.requirements.flows`；service 权限使用 `requirements.services`；协议权限使用 `requirements.protocols`。

## 5. 不做的事

- 不定义组件样式、间距、颜色与像素坐标，也不要求页面/iframe/popup 声明 widget 的视觉属性或内部部件数据映射；只定义 widget 类型、事件、变体和区域。
- 不在 view 契约引用 `data.tables` / `data.queries` / `data.storage`。
- 不手写 `used_by`、`exports`、`flows`、`routes`、`publishers`、`subscribers` 等生成字段；`info.topics` 是手写订阅事实第一真相源。
- 不复制 service 内部 query/table 链到 flow；flow 只通过 operation/step/protocol 引用协议与规则。
