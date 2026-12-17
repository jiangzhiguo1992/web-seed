---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 page、sources / ui 五槽位与 actions.steps / 业务 operation / 三层验收）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/features/**` 的页面、flow、规则与验收场景。
> 不适用：只改实现、只改平台约定（分别见 `contract-change.md` 与对应组 README）。

## 0. 硬前提

1. **先读** `contracts/features/README.md`、`_meta/_widgets.yaml`、`_meta/feature.pages.yaml`、`_meta/feature.flows.yaml`、`_meta/scenario.{tables,protocols.http,pages}.yaml`、`contracts/features/routes.yaml`、`contracts/features/topics.yaml`。
2. **一个业务主体一个 flow**：`features/flows/<feature>.yaml` 承载 info（pages/protocols/pipelines）、operations、rules 与 steps；规则不再单独建目录。
3. **一个 PR 闭环**：契约 + 生成物 + 实现 + 测试；禁止先合契约后补实现。
4. **一次最多改 5 个契约文件**；超过先拆功能。

## 1. 定位功能

```bash
grep -n "<关键词>" contracts/features/flows/*.yaml contracts/features/pages/*.yaml contracts/features/routes.yaml
```

先回答：

- 业务 operation 是什么？它出现在哪些 `info.pipelines` 路径中？
- 每个 operation 由哪些页面动作触发？动作调用哪些 protocol？
- 页面由哪些 widget 组成？字段、状态、动作绑定在哪里？
- 哪一层验收能证明这条链路：tables → protocols → pages？

## 2. 改契约

| 要改什么 | 改哪里 |
|---|---|
| 入口/菜单/布局 | `features/routes.yaml` |
| 页面 page/ui/字段绑定/sources/动作步骤 | `features/pages/<page>.yaml` |
| 业务 operation 路径/输入输出/规则/步骤 | `features/flows/<feature>.yaml` |
| query 层验收 | `scenarios/tables/<file>.yaml` |
| protocol 层验收 | `scenarios/protocols/http/<file>.yaml` |
| 页面验收 | `scenarios/pages/<file>.yaml` |

### 2.1 page 结构

```yaml
id: feature.pages.<page>
summary: "页面标题"
owner_client: platform.registry.clients.admin                 # 文件头归属 client；必须在 registry.clients 中登记
stability: draft
info:
  name: <page>                     # 必须等于文件 stem
  params:                          # 入参签名，按业务场景命名；只有一个时命名为 default
    default:
      - {id: id, type: _types.customs.id, required: true, description: "..."}
  returns: {}                      # route 页必须为空；弹窗/抽屉由 close_self output 匹配
  routes:                          # 生成字段；不要手写，由 make gen-graph 写回
    entry: []
    exit: []
    nav: []
    overlay: []
  topics: []                       # 引用全局 topics.yaml；可为空
  inits:                           # 挂载时按顺序执行的本页动作完整 ID
    - feature.pages.<page>.actions.load_list

ui:
  header: []
  footer:
    - id: pager
      summary: "分页"
      widget: _widgets.navigation.pagination.variants.default
      props:
        - bind: list
          type: _types.structures.object
          fields:
            - {description: "分页结果", name: page, type: _types.basics.integer.32, nullable: true, edit: false}
  nav: []
  aside: []
  body:
    - id: data_table
      summary: "列表"
      widget: _widgets.display.table.variants.default
      props:
        - bind: list
          type: _types.structures.object
          fields:
            - {description: "ID", name: id, type: _types.customs.id, nullable: false, edit: false}
            - {description: "昵称", name: nickname, type: _types.basics.string, nullable: true, edit: false}
      triggers:
        - {event: row_click, action: feature.pages.<page>.actions.edit, summary: "编辑"}

sources:
  list:
    actions:
      - {action: feature.pages.<page>.actions.load_list, from: returns, field: page}
    widgets:
      - ui.footer.pager
      - ui.body.data_table
actions:
  load_list:
    summary: "加载列表"
    params: []
    returns:
      - {id: page, type: _types.structures.object, value: feature.pages.<page>.actions.<action>.steps.call.output.page, nullable: false, description: "分页结果"}
    steps:
      - id: call
        kind: operations
        summary: "调用列表接口"
        input:
          - {id: offset, value: params.offset, description: "分页偏移"}
        output:
          - {id: page, type: _types.structures.object, nullable: false}
        errors: []
        operation: feature.flows.<feature>.operations.<operation>
        goto: $end
  edit:
    summary: "..."
    params:
      - {id: nickname, type: _types.customs.account_nickname, nullable: false, description: "昵称"}
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "..."
        input:
          - {id: nickname, value: params.nickname, description: "昵称"}
        output: []
        errors:
          - {error: platform.errors.<module>.errors.<CODE>, show: field, description: "昵称不合法", sources: [feature.flows.<feature>.operations.<operation>.steps.validateForm]}
        operation: feature.flows.<feature>.operations.<operation>
        goto: navigate
      - id: navigate
        kind: views
        summary: "..."
        input:
          - {id: id, value: feature.pages.<page>.actions.<action>.steps.call.output.id, description: "记录 ID"}
        output: []
        errors: []
        views: {kind: navigate, target: feature.routes.admin.<page>}
        goto: $end
```

dialog/drawer 打开与返回：

```yaml
# 调用方
- id: open
  kind: views
  summary: "打开创建弹窗"
  input:
    - {id: id, value: feature.pages.<page>.info.params.default.id, description: "父节点 ID"}
  output: []
  errors: []
  views: {kind: open_page, target: feature.pages.dictionary_create}
  goto: $end

# 弹窗内
- id: close
  kind: views
  summary: "关闭弹窗"
  input: []
  output:
    - {id: id, type: _types.customs.id, nullable: false}
  errors: []
  views: {kind: close_self}
  goto: $end
```

- 页面只有 `info`（身份/签名/routes/topics/inits）、`sources`、`ui`、`actions`；没有 `presentation`、`refs`、`receivers`、`init`。
- `feature.routes` 是唯一挂载源：顶层按 client 名分组（client 必须是 platform.registry.clients 中已登记的 client），`not_found` 是唯一不挂载的页面 ID；dialog/drawer 不得被 route 挂载，必须由 `open_page` 打开。非 route 页统一以 dialog 形态打开。
- `feature.routes.redirects` 必填且是静态路径映射（不支持 `:param`）；checker 校验 `from` 不与路由冲突、`to` 可解析到路由或另一条 redirect 且无环，`gen_pages` 生成 `page-redirects.ts` 供 `page-route` 使用。
- `info.params` / `info.returns` 是按业务场景命名的 KV；route 页至多一个 params 签名，带 `:param` 时签名参数集合必须等于路由参数，returns 必须为空；签名由 `step.input` / `step.output` 的 id 唯一匹配。`info.params[]` 使用 `required`，`info.returns[]` 使用 `required`；route 参数必须 required。
- `info.inits` 是本页动作**完整 ID** 列表；每个 init 动作必须声明 `info.params` 并集的全部参数（类型与 required 对齐）；动作仍然只能被 trigger、inits、topic 或生命周期钩子之一绑定。
- `info.routes` 由 `make gen-graph` 写回：entry 是进入本页的 step，exit 是本页 `close_self`（关闭本页并返回上一页）的 step，nav 是 `views.navigate` 及其 route，overlay 是 `views.open_page` 及其 page。entry 的 `value` 是本页 params 签名，exit 的 `value` 是本页 returns 签名。固定值：entry 可用 `*`（仅 not_found，任意入口）或 `index`（根页面），exit 可用 `index`（根页面无法退出）。每个页面至少一条 entry 和 exit。
- `info.topics` 只引用全局 `topics.yaml` 并声明本页 consumer；`topics.yaml` 的 publishers/subscribers 具体到动作 step，checker 双向核对；broadcasts 的 input 必须命中 topic payload 且类型兼容，并覆盖 required。
- `ui` 固定为 `header`/`footer`/`nav`/`aside`/`body` 五个槽位且全部必填；只有 `body` 必须非空；工具条放在 `header`（`section` 的 `toolbar` 变体）。
- 槽位内是扁平、有序的 widget 实例列表；容器用 `container: {scroll, overflow, stretch, items: [{id, layout}]}` + `children` 嵌套子 widget，items 与 children 必须一一对应，`layout` 必填；`scroll`/`overflow` 是硬枚举，`gen_pages` 把它们渲染为容器内联样式；`items[].layout` 只写 `data-layout` 提示；嵌套深度上限写死在脚本中（当前 100）。
- widget 实例必须声明 `summary`；实例 ID 全页唯一；`widget` 必须是 `_widgets.<group>.<widget>.variants.<variant>[.<variant>...]` 完整引用，变体必须由 `_widgets.yaml` 声明；未注册或缺失变体直接报错。
- `props` 是 list：每条必须是 `bind + type + fields`；没有 `values`。`fields[]` 必填 `description/name/type/nullable`，可选 `default/expr/edit/autocomplete/secret`；`edit` 和 `secret` 缺省 false。`edit:true` 的字段才进入表单，`default` 会作为表单初值，`expr` 会在详情渲染时计算。
- `props.fields[].edit=true` 的字段必须被动作 step 以 `params.<field>` 消费；display widget 不得绑定 `secret` 字段；同一 widget 内字段名唯一。
- `triggers` 的 `event` 只允许 `click/double_click/long_press/drag/scroll/row_click`，且必须由目标 widget 声明；`action` 是本页动作完整 ID，`enable` 是启用性守卫动作完整 ID；一个 action 必须被恰好一个 trigger、topic、`info.inits` 或生命周期钩子绑定，或被 `visible`/`enable` 守卫引用；触发点的 `summary` 是按钮文案/无障碍标签。
- `sources` 是 map：key 是数据源名，值只有 `actions` 与 `widgets`。`from: returns` 取动作返回值展示，`field` 必填且必须由某个 `step.output` 产生；`from: params` 表示数据源作为动作入参。`widgets` 必须是完整 `ui.<slot>.<widget>[.children.<widget>...]` 路径，并与 `props.bind` 双向精确一致。
- `actions` 字段为 `summary`/`params`/`returns`/`steps`；`params/returns` 可为空列表但必须显式声明。`params[]` = `{id, type, nullable, default?, description}`，`nullable` 必填，省略 `default` 表示必填。`nullable:true` 且省略 `default` 表示必填但可显式传 `null`；需要可省略时必须写 `default: null`。`returns[]` = `{id, type, value, nullable, description}`，`value` 必须写全限定路径 `feature.pages.<page>.actions.<action>.steps.<step>.output.<name>`。
- `actions.steps` 是权威形状；`kind` 只能是 `operations`/`actions`/`broadcasts`/`views`/`when`/`providers`；每步必须声明 `input/output/errors`。`operations` 必须且只能声明 `operation`；`providers` 只用于设备/本地文件/摄像头等外部数据，获取逻辑写在 `summary`。
- `goto` 只能向后或 `$end`；每个 step 必须可达；`when` 的 `goto` 必填且只能向后；全限定 `feature.pages.<page>.actions.<action>.steps.<step>.output.<name>` 只能引用前序 step 或本页已加载 source。
- `views.kind` 只能是 `navigate/open_page/close_page/close_self/refresh/other`；`target` 按 kind 解释：navigate=route ID、open_page=page ID、close_page=要关闭的 page ID、refresh=widget 全路径（从 `feature.pages.<page>.ui` 开始，含全部父节点；目标 widget 必须声明 `on_refreshed`，运行时执行该动作）；`close_self` 关闭本页；`other` 必须写 `description` 且不得声明 target；`views` 不声明 presentation，非 route 页统一以 dialog 打开。
- widget 不再声明 `states`；页面状态由实现根据业务状态解释。
- `errors` 写在 step 的 `errors`（`{error, show, description, sources}`，`show` 为 `inline|toast|field|alert|page`）；operations step 必须精确覆盖该 operation 全部 step errors，`sources` 非空且必须指向产生该错误的 flow/page step；页面不产错，禁止 `self`。
- 运行时 `PageShell` 顺序执行 `steps`：`operations` 调 API client，`views.navigate` 切路由，`views.open_page` 开弹窗/抽屉，`views.close_self` 在非 route 页关闭弹窗/抽屉，在 route 页执行浏览器返回；`views.close_page` 关闭指定的其他页面，`views.refresh` 执行目标 widget 的 `on_refreshed` 动作（宿主提供 refresh prop 时由宿主接管）；`open_page` 带 `output` 会挂起宿主动作，`close_self` 返回值后从下一步恢复；弹窗关闭成功时刷新宿主的全部 sources，取消/遮罩关闭不刷新。`params.<field>` 来自当前动作入参（表单回写值或路由参数），全限定 `feature.pages.*` 路径按页面/动作/步骤解析。

### 2.2 flow 结构

```yaml
id: feature.flows.<feature>
summary: "..."
owner_client: platform.registry.clients.admin                 # 文件头归属 client；必须在 registry.clients 中登记
info:
  pages: [feature.pages.<page>]    # 直接引用本 flow operation 的页面，双向校验
  protocols: [cap.protocols.http.<domain>.paths.<path>.<method>]  # step.protocol 并集；owner_client 必须等于文件头
  pipelines:
    - id: main
      summary: "..."
      path:
        - { operation: <operation> }                              # 本流程 operation 写短名
        - { operation: feature.flows.<other>.operations.<op> }    # 跨流程单 operation 写全限定 ID
        - { pipeline: <pipeline> }                                # 本流程整条 pipeline
        - { pipeline: feature.flows.<other>.info.pipelines.<id> } # 跨流程整条 pipeline
operations:
  - id: <operation>
    summary: "..."
    params: [ { id: ..., type: ..., nullable: false, description: "..." } ]
    returns:
      - { id: ..., type: ..., value: feature.flows.<feature>.operations.<operation>.steps.<step>.output.<output>, nullable: false, description: "..." }
      - { id: err, type: error, value: '*', nullable: false, description: "失败时返回错误" }
    steps:
      - id: validateForm
        summary: "..."
        kind: frontend
        input: [ { id: ..., value: params.<...>, description: "..." } ]
        output: [ ]
        errors: [ ]
        rules:
          - { rule: feature.flows.<feature>.rules.<rule> }
      - id: validate
        summary: "..."
        kind: backend
        input: [ { id: ..., value: params.<...>, description: "..." } ]
        output: [ ]
        errors:
          - { error: platform.errors.<module>.errors.<CODE>, sources: [cap.protocols.http.<domain>.paths.<path>.<method>] }
        rules:
          - { rule: feature.flows.<feature>.rules.<rule>, implemented_by: cap.services.<...> }
      - id: call
        summary: "..."
        kind: backend
        input: [ { id: ..., value: params.<...>, description: "..." } ]
        output: [ { id: ..., type: cap.services.<...>.schemas.<Type>, nullable: false, description: "..." } ]
        errors: [ ]
        protocol: cap.protocols.http.<...>
        rules:
          - { rule: feature.flows.<feature>.rules.<rule>, implemented_by: cap.services.<...> }
    implemented_by: [ feature.pages.<page> ]   # gen-graph 写回；每个 operation 至少一个页面
rules:
  - id: <rule>
    summary: "..."
    used_by: [ feature.flows.<feature>.operations.<operation> ]   # gen-graph 写回
```

- 每个 operation 至少出现在一条 `info.pipelines` 的展开路径中；pipeline 引用递归展开且不得成环；展开后同一路径内不得重复 operation，路径签名按展开结果判重。
- operation 的协议集合由 `steps[].protocol` 并集派生，并写回 `info.protocols`；每个 step 必须有非空 rules。
- `params` 必须命中 operation 服务闭包的参数或对象字段；页面动作的每个 call param 与 read source param 都必须是 `params` 中声明的名字。
- `returns` 每项必须有 `nullable`；除 `err` 外必须有 `value` 指向 `params.<path>` 或 `feature.flows.<feature>.operations.<operation>.steps.<step>.output.<output>.<path>`；页面动作 `returns` 的 `value` 必须指向前序 step output；`err` 只能出现一次，type=error，`value: "*"`。
- 每个 step 必须声明 `input/output`（可为空）；`step.input.value` 只能是 `params.<path>` 或全限定 `feature.flows.<feature>.operations.<operation>.steps.<step>.output.<output>.<path>`，支持 `[index]`；step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- `kind=frontend` 的 step id 用 camelCase 本地函数名，必须非空 rules，不得带 protocol；本地 frontend step 的 rule 写 `implemented_by: [ self ]`，调用其他 flow operation 时写 `implemented_by: [ <callee step> ]`。
- `kind=backend` 用 snake_case，每步至多一个 `protocol`；每条 rule 的 `implemented_by` 是可选的 service step ID（`make gen-graph` 从闭包写回一个）。
- 每个 step 显式列出单行 `errors: [{ error, sources }]`：backend sources 是 protocol 或 implemented_by service；frontend 自身抛出的错误可写 `sources: [self]`，也可引用 frontend rule；operation 内所有 step.errors 并集必须等于 operation 闭包内 service 错误闭包。
- 带 `protocol` 的 step：input 必须覆盖目标 service 必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 子集，type 同族兼容。
- `rules` 只保留 `id/summary/used_by`；`summary` 是业务语义摘要，不参与结构校验。硬约束由 step.errors、service steps 与 scenario 承载。
- `cap.services` 仍在 step 的 `rules` 里引用 `feature.flows.<feature>.rules.<rule>`；页面动作不再声明 `rules`/`available_when`，动作权限由 operation 在 `platform.rbac.requirements.protocols` 的 `permissions` 决定。
- `platform.errors.<module>.errors.<CODE>` 的 `used_by` 由 `make gen-graph` 扫描 contracts 下所有契约文件引用写回（scenarios 不参与统计），并与实际引用双向校验。
- `kind: wire` 可由后端协议/服务、页面和流程引用；`kind: frontend` 只能由 frontend flow step 与 page 引用；`kind: backend` 只能由后端代码/data/capabilities 错误来源使用，并通过 platform.protocol.http.response.wire_mappings 转为 wire。

### 2.3 scenario 三层

顺序固定：先 tables，再 protocols，最后 pages。

**tables**：

```yaml
scenarios:
  - name: <name>
    dimension: positive
    query: data.queries.<domain>.<query>
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.<t>: [ ... ] } }
    input: { ... }
    expect:
      db: { added: {...}, changed: {...}, removed: {...}, unchanged: strict }
```

**protocols/http**：

```yaml
scenarios:
  - name: <name>
    actor: { anonymous: false, permissions: [ ... ] }
    given: { clock: "...", id_seq: [ ... ], db: { ... } }
    steps:
      - id: <step>
        dimension: negative
        operation: cap.protocols.http.<...>
        rules: [ feature.flows.<feature>.rules.<rule> ]
        tables: [ scenario.tables.<file>.<name> ]
        when: { ... }
        then:
          error: platform.errors.<module>.errors.<CODE>
          response: { status: 4xx }
          db: { added: {}, changed: {}, removed: {}, unchanged: strict }
```

**pages**：

```yaml
scenarios:
  - name: <name>
    flow: feature.flows.<feature>
    actor: { anonymous: false, permissions: [ ... ] }
    given: { clock: "...", id_seq: [ ... ], db: { ... } }
    steps:
      - id: <step>
        dimension: positive
        operation: <operation>
        page: feature.pages.<page>
        action: <action>
        rules: [ feature.flows.<feature>.rules.<rule> ]
        protocols: [ scenario.protocols.http.<file>.<name> ]
        input: { ... }
        then:
          route: feature.routes.<client>.<route>
          db: { added: {...}, changed: {}, removed: {}, unchanged: strict }
```

- 协议场景从 operation 出发，不引用页面/flow operation；`steps[].tables` 必须覆盖该步写表。
- 页面场景的 `page.action` 必须绑定 `flow.operation`；动作有 backend step 时 `protocols` 必填且覆盖全部 backend operation，纯导航动作可省略。
- tables 的 positive 场景必须用 `expect.returns` 断言全部非 err 返回；negative 不得声明 returns。
- 页面尚未实现时，页面场景标 `pending: true`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
- 每层 `dimension=negative` 必须有 `expect.error`/`then.error`，positive 禁止。
- `given.db` + 全部步骤必须覆盖链路表；每步 `then.db` 只能写该步 service 的写表。

## 3. 校验

```bash
make gen-graph
make contract-check
```

`contract-check` 会校验：widget/props/trigger 注册表、page/ui 五槽位、字段 bind/read/write/to、sources、actions.steps 控制流、flow pipelines/operation I/O/规则组装/step 数据流、三层场景引用/维度/表覆盖、features 数据边界。

## 4. 生成

```bash
make gen
make gen-rule-tests
make gen-check
```

`gen_pages` 为每个 `feature.pages` 生成 render function、`pageMeta` 与按页动态 import 的 `page-registry.ts`；字段/筛选项的 `enum` 会被解析成 select options。`gen_api_client` 从 HTTP 契约生成 `operations.ts`，`gen_openapi_types` 生成 `openapi.ts`，前端按 operation ID 调用并获得请求/响应类型。

新增/删除规则后运行 `make gen-rule-ids`。严格覆盖目标分层：`make gen-scenarios-strict-tables` / `-strict-protocols` / `-strict-pages`；`make gen-scenarios-strict` 是三层合并。

## 5. 实现

- 页面只能通过生成的 API client 调用 `steps[].operation`；禁止直接写 URL 或引用 `data.*`。
- 错误码、字段、枚举、权限必须来自契约；不要自造字符串。
- actions 的 loading/error 与 steps 按 `features/pages` 实现；每个 operations step 必须为该 operation 的全部错误给出 show 映射；页面不再声明 `states`、`views.state` 或静态 `visible/disabled/copy`。
- 新增/调整 client↔module 归属时，同步 registry 内 `clients.<client>.modules` 与 `modules.<module>.clients` 两侧（name，不是全路径）；`contract-check` 报 `client-module-binding`。
- 新增 page / flow / protocol 时，必须在对应 `clients.<client>` 的 `pages/flows/protocols` 中登记完整 ID；`client-inventory` 做双向校验，悬空或遗漏都会失败。
- 新增 protocol / service / lifecycle / query / entity / table / enum 时，必须在对应 `modules.<module>` 的 `protocols/services/lifecycles/queries/entities/tables/enums` 中登记完整 ID；`module-inventory` 做双向校验，悬空或遗漏都会失败。协议同时登记到 client 与 module 两侧。
- `feature.pages` / `feature.flows` / `cap.protocols.*` 文件头的 `owner_client` 必须是已登记 client；页面 owner_client 必须等于其路由组，flow 的全部 protocol 必须与 flow 同 owner_client，project app 的 client 必须等于其 include 的 HTTP 文件 owner_client；`owner-client` / `client-binding` / `http-client` 做硬校验。
- `platform.architecture`（`contracts/platform/architecture.yaml`）：只负责 `apps/` 目录下的约束，`tree`、`dependencies`、`relations` 都只允许 `apps/` 路径；`apps/` 之外（contracts、docs、scripts 等）一律不管。`tree` 唯一根节点是 `apps`，只显式定义地基性特殊节点（配置/入口/生成物固定文件/单测辅助/特殊目录等）；范式化内容写在所在目录的 `file_naming`/`file_formats`（隐式文件）与 `dir_naming`/`dir_file_formats`（隐式子目录及其规则域文件）里，不再每新增一个文件/模块就改 tree（如 `internal/modules` 下 `account`/后续模块由 `dir_naming`/`dir_file_formats` 覆盖）。`.gitkeep` 不写入 tree、不参与任何校验。节点仅 `id`/`props`/`children`，props 为单行 flow mapping；id/kind/ignore 等值不加引号，description 等文案双引号；显式特殊节点可位于规则之外，禁止为个别文件放宽规则。`relations` 只允许 `apps/` 内字面文件对或 `{name}` 通配文件路径模板（模板骨架与渲染结果必须在 `apps/` 内，mapped 单行 flow 列表）；目录本身不是合法端点，目录下批量文件映射写 `apps/.../{name}` 模板；primary 缺失要清理/重新生成 mapped，mapped 缺失要按 primary 重建。新增/调整依赖边界时同步 `apps/` 内目录级 `dependencies` 的 `id`/`description`/`children`（目录可显式或由 dir_naming 隐式覆盖），依赖只能沿父链单向指向祖先目录；外部库版本只由 `platform.versions` 与 manifest 对账。
- 生成页优先按 `feature.routes` 的 path 挂载（`:param` 自动解析为页面 `info.params`）；`/pages/<page>` 保留为调试入口。`PageShell` 消费 `pageMeta.actions[].steps` 的 operations/actions/broadcasts/views/when/providers/perm、`pageMeta.inits`、`pageMeta.topics` 与生命周期钩子，以及触发点携带的 confirm 文案。
- 页面场景由 Playwright runner 执行；元素定位使用槽位内 widget 的 `id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-protocols` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools` 通过
- [ ] 每个 flow operation 至少出现在一条 `info.pipelines` path；每个 operation 的 steps 非空
- [ ] 每个 actions.steps[kind=operations] 都被 flow operation 认领，operation 集合完全一致
- [ ] 每个页面 `ui.body` 非空，widget ID 全页唯一，字段 bind/source/状态/动作都被绑定
- [ ] 使用 `info.topics` 时，每个 topic 已在 `topics.yaml` 注册；publishers 对应 `broadcasts` 步骤，subscribers 对应页面 consumer，接收动作未被 trigger/inits 重复绑定
- [ ] 新增/修改的 query 有 tables 场景；协议层引用 tables；页面层引用 protocols
- [ ] 正向与反向维度均有覆盖；negative 有明确错误码
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
