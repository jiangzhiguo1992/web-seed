# 功能契约（features）

> 功能 = 页面结构 + 页面交互 + 业务流程 + 三层验收证据。描述“页面上有什么、能做什么、底层走哪个协议、每一步如何从用户操作验证到数据库”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述像素、颜色与组件实现**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 按 client 分组的静态路由、redirects 与 not_found | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | `info`（名称/入参/出参/路由引用/topic 引用/初始化动作），标题在顶层 `summary`、`sources`（具名来源 → actions/widgets）、`ui`（五槽位 widget）、`actions.steps`（交互与协议）；全局 topic 注册在 `topics.yaml` | 页面骨架、query 类型、表单校验、testid |
| `topics.yaml` | 全局 topic 注册：payload、publishers、subscribers | topic 静态校验、页面 topic 双向核对 |
| `widgets.yaml` | 页面 widget 使用注册：由 `make gen-widget-usage` 生成，按 `_widgets` 全量列出 `group.widget → 完整 widget 路径 list`；未使用为空列表 | 页面 `ui` 使用静态校验 |
| `flows/<flow>.yaml` | `info`（pages/protocols/pipelines）与业务 `operations`、operation 的 `params/returns/steps`、内嵌软规则 | 动作编排、错误清单、调用闭包 |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，是 `id + summary + used_by` 的软约束索引；`summary` 是面向人和 AI 的业务语义，不参与结构校验。硬约束由 `steps[].errors`、`cap.services` steps 与 scenario 承载。`cap.services` 通过 service step 的 `rules` 引用 `feature.flows.<flow>.rules.<rule>`；规则与 operation 的 `used_by` 由 `gen-graph` 写回。

## 2. 唯一权威关系

```
pages.actions[].steps[kind=operations].operation ─> flows.operations
pages.actions[].steps[kind=operations] ─> cap.protocols.http + cap.services（经 flow operation 解析）
pages.info.inits / ui.*.triggers / 生命周期钩子 ─> pages.actions
widget.props.bind ─────────────────> pages.sources.<key>
pages.sources.<key>.actions[].action ─> pages.actions → feature.flows operations
pages.sources.<key>.widgets ──────> ui 完整路径（含父级 children）
pages.info.routes ────────────────> 由 gen-graph 从 routes / views.kind / broadcasts 推导（写回、禁手写）
pages.info.topics.consumer / actions.steps.broadcasts ─> topics.yaml.publishers/subscribers
pages.ui.widget ────────────────────────────────> widgets.yaml.widgets[group][widget]（完整 widget 路径 list）
flows.operations[].steps[].rules[].rule ───> flows.rules
flows.operations[].steps[].rules[].implemented_by ─> [cap.services.<file>.services.<service>.steps.<step>, ...]（backend step，全部直接实现步，gen-graph 写回）
flows.operations[].steps[].rules[].implemented_by ─> [self]（本地 frontend step）或 callee step（调用其他 operation）
flows.operations[].steps[].protocols ───> cap.protocols.http
flows.operations[].implemented_by ────> feature.pages（gen-graph 写回）
flows.rules[].used_by ──────────────> flows.operations（gen-graph 写回）
platform.errors.<module>.errors.<CODE>.used_by ───> contracts 下所有引用文件（scenarios 除外；gen-graph 写回）
scenario.tables[].query ───────────> data.queries
scenario.protocols.http[].steps[].operation ─> cap.protocols.http
scenario.protocols.http[].steps[].tables ────> scenario.tables
scenario.pages[].steps[].page/action ────────> pages
scenario.pages[].steps[].protocols ──────────> scenario.protocols.http
```

- **页面动作是 UI 触发的唯一源**：flow 不手写 UI 入口；checker 按 `pages.actions[].steps[kind=operations]` 反向校验 operation 认领，避免两张表互相漂移。
- **operation 的协议集合由 steps 派生**：`steps[].protocols` 的并集就是 operation 的协议集合。
- **规则随 step 显式组装**：每个 step 必须有非空 rules；所有 step 的 rules 并集必须等于 operation 后端闭包规则与页面 frontend 规则的并集，双向检查。
- **step 是数据流节点**：每个 step 的 input/output 必须成链，operation.returns 只能引用 step output；不允许悬空参数或返回值。
- **错误有唯一归属**：每个 step 显式列出 `errors: [{ error, sources: [ ... ] }]`，sources 必填且非空：backend sources 是闭包内的 service step ID 列表，必须列出全部 producer step；只有没有 step producer 时才写 protocol。frontend sources 是 `feature.flows.<flow>.rules.<rule>` ref 或 `self`，且错误必须属于 operation 闭包；operation 内错误并集必须等于 service 错误闭包。
- **只有 `scenarios/**` 允许引用 `data.*`**；pages/flows 不得引用表、查询或存储。

## 3. page：info / sources / ui / actions

```yaml
id: feature.pages.login
summary: "登录页"
owner_client: platform.registry.clients.admin
schema_version: 1
stability: draft
do_not: []
info:
  name: login
  params: { default: [] }
  returns: {}
  routes: { entry: [], exit: [], nav: [], overlay: [] }
  topics: []
  inits: []
ui:
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: login_form
      summary: "登录表单"
      widget: _widgets.input.form.variants.default
      props:
        - bind: form
          type: _types.structures.object
          fields:
            - {description: "账号标识", name: identifier, type: _types.customs.auth_identifier, nullable: false, edit: true, autocomplete: username}
            - {description: "密码", name: password, type: _types.basics.string, nullable: false, edit: true, autocomplete: current-password, secret: true}
      triggers:
        - {event: click, action: feature.pages.login.actions.submit, summary: "登录"}
sources:
  form:
    actions:
      - {action: feature.pages.login.actions.submit, from: params}
    widgets:
      - ui.body.login_form
actions:
  submit:
    summary: "提交登录"
    params:
      - {id: identifier, type: _types.customs.auth_identifier, nullable: false, description: "账号标识"}
      - {id: password, type: _types.basics.string, nullable: false, description: "密码"}
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "调用登录接口"
        input:
          - {id: identifier, value: params.identifier, description: "账号标识"}
          - {id: password, value: params.password, description: "密码"}
        output: []
        errors: []
        operation: feature.flows.auth.operations.login
        goto: navigate
      - id: navigate
        kind: views
        summary: "进入账号列表"
        input: []
        output: []
        errors: []
        views: {kind: navigate, target: feature.routes.admin.account_list}
        goto: $end
```

### 3.1 info：身份、签名、路由引用、topic 与初始化

- `info.name` 必须等于文件 stem。`info.params` / `info.returns` 是按业务场景分组的 KV；params 项为 `{id, type, required, description}`；route 页 params 签名必须恰好一个且参数集合等于路由 `:param`，route 页不得声明 returns；非 route 页由 `close_self` 的 `step.output` 唯一匹配 returns 签名。
- 页面文件头 `owner_client` 是唯一 client 归属；route 挂载组的 client 必须等于页面的 `owner_client`，`client-binding` / `route-structure` 双向校验。
- `info.routes` 是 `gen-graph` 写回的四张表：`entry[{action,value}]`、`exit[{action,value}]`、`nav[{action,target}]`、`overlay[{action,target}]`，禁止手写漂移。`entry` 精确覆盖全部打开/跳转到本页的 step（具体到 steps），`value` 是本页 params 签名 key；目标页无 params 时省略 `value`。固定值 `*` 只用于声明的 not_found 页且恰好一条，固定值 `index` 表示根页面且必须等于 `/` redirect 的目标路由。`exit` 的 `action` 是本页 `close_self` step（关闭本页并返回上一页），`value` 是本页 returns 签名 key；固定值 `index` 表示根页面无法退出。`nav` 精确等于全部 `views.navigate` step 与目标 route；`overlay` 精确等于全部 `views.open_page` step 与目标 page。checker 校验 step 的 `input/output` 命中签名并覆盖 required 项。
- `info.topics` 只引用 `topics.yaml` 的 topic 并声明本页 consumer 动作；`topics.yaml` 的 publishers/subscribers 具体到动作 step，checker 双向核对。
- `info.inits` 是挂载时按顺序执行的本页动作完整 ID 列表；每个 init 动作必须声明 `info.params` 并集的全部参数（类型与 required 对齐），且不得再被 trigger、topic 或生命周期钩子绑定。没有初始化动作时写 `inits: []`。

### 3.2 sources：具名数据源

- `sources` 是 map：key 是数据源名，值只有 `actions` 与 `widgets`。
- `sources.<key>.actions[]` = `{action, from, field?}`；`from: returns` 表示取该动作返回值展示，`field` 必填且必须由某个 `step.output` 产生；`from: params` 表示该数据源作为动作入参，`field` 省略时 props fields 必须精确覆盖动作 params。
- `action` 必须是本页动作完整 ID。`widgets` 必须是完整 `ui` 路径（`ui.<slot>.<widget>[.children.<widget>...]`），与 `props.bind` 双向精确一致；每个 source 至少被一个 widget 绑定，每个 widget 的 bind 必须声明在 sources。

### 3.3 ui：五槽位与 widget

- `ui` 固定五个槽位 `header/footer/nav/aside/body`，全部必填；只有 `body` 必须非空。渲染顺序固定为 `header → footer → nav → aside → body`。
- widget 字段顺序为 `id → summary → widget → visible → on_created → on_destroyed → on_refreshed → props → triggers → container → children`。
- `widget` 必须是 `_widgets.<group>.<widget>.variants.<variant>` 完整引用；变体必须由 `_widgets.yaml` 声明，同一轴只能选一个变体。`widgets.yaml` 由 `make gen-widget-usage` 生成，按 `_widgets` 全量列出 `group.widget → 完整 widget 路径 list`；未使用为空列表。
- `props` 是 list：每条 `bind + type + fields`。`fields[]` 必填 `description/name/type/nullable`，可选 `default/expr/edit/autocomplete/secret`；`edit` 缺省 false。没有 `values`、`label`、`widget`、`enum`、`render`、`minLength`、`maxLength`。
- `triggers[]` = `{event, action, enable?, summary}`；`event` 是物理交互（`click/double_click/long_press/drag/scroll/row_click`），由目标 widget 在 `_widgets` 声明；`action`/`enable` 是动作完整 ID。`enable` 动作必须声明 boolean `enabled` returns，`visible` 动作必须声明 boolean `visible` returns。
- `container` 是对象 `{scroll, overflow, stretch, items}`：`scroll` 为 `none/vertical/horizontal/both`，`overflow` 为 `clip/visible`，`stretch` 为 boolean；`items[]` = `{id, layout}`，`layout` 必填，items 必须与 `children` 一一对应；`container` 与 `children` 必须成对出现。`gen_pages` 把 `scroll`/`overflow`/`stretch` 渲染为内联样式，`layout` 渲染为子项 `data-layout`。

### 3.4 页面动作与 steps

- 动作字段为 `summary/params/returns/steps`；`params/returns` 必须显式声明，可为空列表。`params[]` = `{id, type, nullable, default?, description}`，`nullable` 必填，省略 `default` 表示必填；`returns[]` = `{id, type, value, nullable, description}`，`value` 必须写全限定路径 `feature.pages.<page>.actions.<action>.steps.<step>.output.<name>`。每个动作必须被恰好一个 trigger、`info.inits`、topic consumer 或 on_created/on_destroyed 生命周期钩子绑定，或被 visible/enable/on_refreshed 引用。
- `steps[].kind` 封闭为 `operations | actions | broadcasts | providers | views | when`；每步必须有 `goto`，只能指向本动作更靠后的 step 或 `$end`；步骤 id 在动作内唯一。
- 每步必须声明 `input/output/errors`。`input[]` = `{id, value, description, default?}`，`value` 只能是 `params.<field>`、`feature.pages.<page>.info.params.<signature>.<field>` 或全限定 `feature.pages.<page>.actions.<action>.steps.<step>.output.<out>.<path>`（可读本页其他 action 的已加载 source）；`output[]` = `{id, type, nullable, description?}`。
- `operations` 必须且只能声明 `operation`；`input` 的 id 必须等于 operation 参数并覆盖 required，`output` 必须是 operation returns 子集。
- `broadcasts` 必须声明全局 `topics.yaml` 中的 topic，`input` 是广播载荷；`views` 的 `kind` 封闭为 `navigate | open_page | close_page | close_self | refresh | other`，`target` 按 kind 解释：navigate=route ID、open_page=page ID、close_page=要关闭的 page ID、refresh=widget 全路径（从 `feature.pages.<page>.ui` 开始，含全部父节点，目标 widget 必须声明 `on_refreshed`），close_self/other 省略；`other` 必须写 `description`；`open_page` 不声明 presentation；非 route 页统一以 dialog 打开。
- `when` 分支只有 `input/expr/goto`；表达式只引用本步 `input.<name>`、字面量与比较/布尔运算符。
- `providers` 用于本地文件/摄像头等设备侧数据获取，获取逻辑只写在 `summary`；不得声明 operation/action/broadcast/views/when。
- 错误映射写在 `steps[].errors`：`{error, show, description, sources}`，`show` 为 `inline|toast|field|alert|page`，`sources` 非空且必须指向产生该错误的 flow/page step；页面不产错，禁止 `self`；operations 的错误必须精确覆盖 operation 的全部 step errors（每个错误都要给出 show）。

## 4. flow：pipelines + operations + rules + steps

```yaml
id: feature.flows.account
summary: "账号流程"
owner_client: platform.registry.clients.admin
info:
  pages: [feature.pages.account_create, feature.pages.account_detail]
  protocols: [cap.protocols.http.account.paths.admin.v1.account.post]
  pipelines:
    - id: lifecycle
      summary: "主闭环"
      path:
        - { operation: browse }
        - { operation: create }
        - { operation: view }
        - { operation: feature.flows.auth.operations.login }      # 跨流程单 operation
        - { pipeline: list_actions }                               # 本流程另一条 pipeline
        - { pipeline: feature.flows.auth.info.pipelines.session }  # 跨流程整条 pipeline

operations:
  - id: create
    summary: "创建账号"
    params:
      - { id: number, type: _types.customs.account_number, description: "账号编号" }
    returns:
      - { id: account, type: data.entities.account, value: feature.flows.account.operations.create.steps.create.output.account, nullable: false, description: "创建后的账号" }
      - { id: err, type: error, value: '*', nullable: false, description: "失败时返回错误" }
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
        goto: validate
      - id: validate
        summary: "校验编号唯一性"
        kind: backend
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output: [ ]
        errors:
          - { error: platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN, sources: [ cap.protocols.http.account.paths.admin.v1.account.post.response.409 ] }
        rules:
          - { rule: feature.flows.account.rules.number_unique, implemented_by: [ cap.services.account.services.create.steps.check_unique ] }
        goto: create
      - id: create
        summary: "写入账号"
        kind: backend
        protocol: cap.protocols.http.account.paths.admin.v1.account.post
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output:
          - { id: account, type: data.entities.account, nullable: false, description: "创建后的账号" }
        errors: [ ]
        rules:
          - { rule: feature.flows.account.rules.number_format, implemented_by: [ cap.services.account.services.create.steps.validate ] }
        goto: $end
    implemented_by:
      - feature.pages.account_create.actions.submit.steps.call

rules:
  - id: number_format
    summary: "账号编号格式"
    used_by: [ feature.flows.account.operations.create.steps.validateForm ]
```

- `info.pipelines` 是多条独立流水线；每条 `path` 是组合项的有序序列，不表达分支。每项必须且只能写 `operation`（单个 operation）或 `pipeline`（整条 pipeline）；短名限本流程，全限定 ID 可跨流程。pipeline 引用递归展开且不得成环；展开后的 operation 序列必须非空、同一路径内不得重复，路径签名按展开结果判重；每个 flow 的每个 operation 必须至少出现在本 flow 的某条展开路径中，跨流程引用不能替代本流程覆盖。
- `operations[].params` 是业务入参，允许为空，项为 `{id, type, nullable?, default?, description}`，省略 `default` 表示必填，必须命中 operation 服务闭包内的参数或对象字段；页面动作的每个 call param 与 read source param 都必须是 `params` 中声明的名字。
- `operations[].returns` 是业务出参，允许为空；每项必须有 `nullable`，除 `err` 外必须有 `value` 指向 `params.<path>` 或 `feature.flows.<flow>.operations.<op>.steps.<step>.output.<output>.<path>`；`err` 只能出现一次、type=error、`value: "*"`。
- `operations[].steps` 是业务执行步骤：`kind=frontend` 是页面本地函数（id 用 camelCase，必须非空 rules，不得带 protocol）；`kind=backend` 是 service（id 用 snake_case，每步至多一个 `protocol`，也可在 operation 上声明统一 `protocol`）。
- flow step 声明 `goto`，可用 `kind=when` 表达分支；`goto` 只能指向更靠后的 step 或 `$end`，分支表达式只引用本步 `input.<name>` 与字面量，checker 保证无环。
- `kind=when` 属于前端控制流：它必须有非空 `rules`，且 `rules[].implemented_by` 固定为 `[ self ]`，不参与 service 闭包。
- 每个 step 必须声明 `input/output`（可为空）；`output[]` = `{id, type, nullable, description?}`。`step.input.value` 只能是 `params.<path>` 或全限定 `feature.flows.<flow>.operations.<operation>.steps.<step>.output.<output>.<path>`，支持 `[index]`；input 项可用 `default` 声明缺省值；每个 step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- 带 protocol 的 step：input/output 的 id 必须复用目标 service 的参数/返回名；input 必须覆盖 protocol 的必填 query 与目标 service 的必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 的子集，type 同族兼容。
- 每个 step 显式列出 `errors: [{ error, sources: [ ... ] }]`，sources 必填且非空列表：backend sources 必须是 `cap.protocols.<proto>...response.<status>`；flow 调用源的 sources 必须是被调 operation 的具体 step ID；frontend 本地错误的 source 是本步 rule ID 或 `self`。无 protocol 的 backend sources 是本步声明的直接实现 step，不要求列出 implemented_by 的全部错误。operation 内所有 step.errors 的并集必须覆盖 protocol 声明的错误；每个错误在该 status 下必须被 protocol 声明。
- `steps[].rules` 必须有非空；允许跨 flow 引用已声明的 rules。backend step 的每条 rule 的 `implemented_by` 是必填的非空列表，由 `gen-graph` 写回 operation 闭包内该规则的全部直接实现 step ID；无 protocol 的 backend step 该列表只作完整实现展示，errors 仍以本步声明的 sources 为准。frontend step 的 `implemented_by` 固定为 `[ self ]`，本地函数名由 operation 名 + step 名派生。
- 页面动作不再声明 `rules`/`available_when`；动作权限由 operation 在 `platform.rbac.requirements.protocols` 的 `permissions` 及页面 step kind=perm 的 `permissions` 决定。
- `rules[]` 只保留 `id/summary/used_by`：`summary` 是软约束摘要（不可执行）；`used_by` 是引用该规则的 service step 或 flow step 集合，由 `gen-graph` 写回。
- `operations[].implemented_by` 是实现该 operation 的页面 action step 集合，由 `gen-graph` 写回为多行列表；每个 operation 至少有一个页面入口。
- `platform.errors.<module>.errors.<CODE>` 的 `used_by` 是 `{ id, count }` 列表，记录 contracts 契约字段中引用该错误的契约文件头 ID 与次数；description/do_not/comment 等说明性文本、scenarios 与自身错误文件不参与统计，由 `gen-graph` 写回并双向校验；wire、backend、frontend 都按直接引用统计。

## 5. 验收场景

三层验收场景的字段、约束与示例已移到 [`scenarios/README.md`](../scenarios/README.md)：

- `scenarios/tables/<file>.yaml`：query 入参 → 返回 → 表数据；
- `scenarios/protocols/http/<file>.yaml`：operation → 请求/响应 → 表数据；
- `scenarios/pages/<file>.yaml`：页面动作 → 页面元素/数据 → 持久数据。

页面与流程契约不得引用 `data.*`；持久化断言只属于 `scenarios/**`。

## 6. 不做的事

- 不定义组件实现、样式、间距、颜色、像素坐标；只定义 widget 类型、事件、变体与排版区域。
- 不复制 service 内部 query/table 链到 flow；flow 只引用 protocol、service 与规则，闭包由 checker 校验（含 step 级 rules/errors/sources）。
- 不在 pages/flows 引用 `data.tables` / `data.queries` / `data.storage`；只有 `scenarios/**` 例外。
- 不写不可执行的散文规则；policy/invariant 必须可执行或被行为断言覆盖。
- 不手写 UI 入口；页面动作只通过 `actions[].steps[kind=operations]` 引用 flow operation。规则随 step 显式组装，operation 的协议集合由 steps 或 operation 的 `protocol` 派生。
