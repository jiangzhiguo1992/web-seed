---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 page、sources / ui 五槽位与 actions.steps / 业务 operation / 三层验收）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/features/**` 的页面、flow、规则与验收场景。
> 不适用：只改实现、只改平台约定（分别见 `contract-change.md` 与对应组 README）。

## 0. 硬前提

1. **先读** `contracts/features/README.md`、`_meta/_widgets.yaml`、`_meta/feature.pages.yaml`、`_meta/feature.flows.yaml`、`_meta/scenario.{tables,protocols.http,pages}.yaml`、`contracts/features/routes.yaml`。
2. **一个业务主体一个 flow**：`features/flows/<feature>.yaml` 承载 pipelines、operations、rules 与 steps；规则不再单独建目录。
3. **一个 PR 闭环**：契约 + 生成物 + 实现 + 测试；禁止先合契约后补实现。
4. **一次最多改 5 个契约文件**；超过先拆功能。

## 1. 定位功能

```bash
grep -n "<关键词>" contracts/features/flows/*.yaml contracts/features/pages/*.yaml contracts/features/routes.yaml
```

先回答：

- 业务 operation 是什么？它出现在哪些 pipelines 路径中？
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
page:
  name: <page>
  presentation: route              # route | dialog | drawer；容器映射固定
  params:                          # 按来源分组；route 页只有 route，且与 :param 完全一致
    route:
      - { id: id, type: _types.customs.id, required: true, description: "..." }
  returns:                         # 仅 dialog/drawer；按接收方页面分组
    feature.pages.<host>:
      - { id: id, type: _types.customs.id, required: true, description: "..." }
  refs:                            # 生成字段；不要手写，由 make gen-graph 写回
    inbound: []
    outbound: []
  init: []                         # 挂载时执行的额外步骤；与 actions.steps 同构
  view_states:
    copy: { title: "...", description: "..." }
    states:
      loading: {}
      idle: {}
      error: {}
      forbidden: {}

ui:
  header:
    - { id: create_btn, widget: button, variant: primary, props: { label: "新建" }, triggers: [ { on: click, action: create } ] }
  footer:
    - { id: pager, widget: pagination, props: { source: list, limit_default: 20, limit_max: 100 } }
  nav: []
  aside: []
  body:
    - id: <widget>
      widget: <registered widget>
      props: { ... }
      triggers:
        - { on: <channel>, action: <action>, label: "...", confirm: { title: "...", body: "..." } }
```

sources:
  data:
    list:
      capability: cap.services.<service>.<method>
      operation: cap.protocols.http.<file>.<operation>
      params: { ... }
  fields:
    - id: nickname
      widget: string
      label: "昵称"
      bind:
        read: [ { source: detail, field: nickname } ]
        write: form.nickname
        mode: two_way
        to:
          - { widget: detail_fields, prop: fields }
          - { widget: edit_form, prop: fields }
  filters:
    - { id: status, enum: cap.lifecycles.<entity>.states.values, label: "状态" }

actions:
  <action>:
    summary: "..."
    operation: feature.flows.<feature>.operations.<operation>   # 有 backend step 时必填
    permission: platform.security.permissions.permissions.<permission>
    available_when: { ... }
    steps:
      - { id: validate, kind: frontend, summary: "...", rules: [ feature.flows.<feature>.rules.<rule> ], goto: call }
      - { id: call, kind: backend, summary: "...", capability: cap.services.<service>.<method>, operation: cap.protocols.http.<file>.<operation>, input: [ { id: nickname, value: form.nickname, type: _types.customs.account_nickname, required: true } ], output: [ ], errors: [ platform.errors.<domain>.errors.<CODE> ], goto: navigate }
      - { id: navigate, kind: navigate, summary: "...", route: feature.routes.routes.<page>, input: [ { id: id, value: step.call.output.account.id, type: _types.customs.id, required: true } ], goto: $end }
    errors:
      - { error: platform.errors.<domain>.errors.<CODE>, show: field, field: nickname }

dialog/drawer 返回：

```yaml
# 调用方
- id: open
  kind: open_page
  summary: "打开创建弹窗"
  page: feature.pages.dictionary_create
  output: [ { id: id, type: _types.customs.id } ]
  goto: refresh
- { id: refresh, kind: refresh, summary: "刷新列表", sources: [ list ], goto: $end }

# 弹窗内
- id: close
  kind: close_page
  summary: "关闭弹窗"
  input: [ { id: id, value: step.call.output.id, type: _types.customs.id, required: true } ]
  output: [ { id: id, type: _types.customs.id } ]
  goto: $end
```

- `page.name` 必须等于文件 stem；`presentation` 只有 `route` / `dialog` / `drawer`；容器映射固定为 `route→page`、`dialog→dialog`、`drawer→drawer`。
- `feature.routes` 是唯一挂载源：`route` 页必须被恰好一个 route 挂载；`not_found` 是唯一不挂载的 route 页；dialog/drawer 不得被 route 挂载，且必须被至少一个 `open_page` 打开。
- `page.params` / `page.returns` 是按来源/接收方分组的 KV；`route` key 对应路由挂载，dialog/drawer 的 key 必须命中真实 inbound 引用。
- `page.init` 与 `actions.steps` 同构，承载挂载时额外步骤；不要另造一套初始化步骤类型。
- `ui` 固定为 `header`/`footer`/`nav`/`aside`/`body` 五个槽位且全部必填；只有 `body` 必须非空；工具条放在 `header`（`section` 的 `toolbar` 变体）。
- 槽位内是扁平、有序的 widget 实例列表；`flex` 容器可以用 `widgets` 嵌套子 widget，`_meta/feature.pages.yaml` 的 `nodes.page_widget` 自引用保证递归结构。嵌套深度上限由 `limits.max_widget_depth` 提供（当前 32），checker 与 gen_pages 共用。
- widget 实例 ID 全页唯一；`props` 与 `triggers` 的 key 必须是该 widget 在 `_widgets.yaml` 声明；`props` 值必须匹配声明的 kind；未声明直接报错。
- `triggers.on` 必须由该 widget 的 `triggers` 声明；一个 action 必须被恰好一个 trigger、topic 订阅或 `page.init` 绑定。确认、按钮文案属于触发点（`triggers[].confirm` / `props.label`），不属于 action。
- `sources.data` 是读侧来源；每个 source key 必须被至少一个 `sources.fields[].bind.read` 或 widget `props.source` 消费；本页 `used_by` 中的每个 GET operation 必须被一个 `source.operation` 认领。
- `sources.fields` 的 `read` 是 `{source, field}`，字段必须由该 source 的 service 返回且不得是 `secret`；`write` 必须是 `form.<field>` 且被至少一个 step 消费；`mode` 为 `read`/`write`/`two_way`；`to` 指向本页 widget 的 `fields`/`field`/`x`/`series`。
- table/detail/timeline/form 的 `props.fields` 是显示顺序，集合必须与 `bind.to` 完全一致；form 字段必须被绑定。
- `page.view_states.states` 必须有 loading/error/forbidden + empty 或 idle；每个 `enabled: true`（默认）状态必须被一个 widget 的 `states` 承载；`enabled: false` 表示当前页面没有对应 UI。
- widget 的 `widget_states` 是它自己的局部状态组：`{ initial, values }`；`when` 只解析本 widget 的局部状态。`when` 全部条件 AND，并与页面 `state` 同时生效。
- action step 可用 `kind: set_state`，`target: page` 切页面 view_state，`target: widget` 切指定 widget 的 `widget_states`；`value` 必须合法。
- `actions.steps` 是权威形状；`kind` 只能是 `frontend`/`backend`/`navigate`/`open_page`/`close_page`/`refresh`/`emit`/`set_state`；条件分支写在 step 的 `when` 字段，不是独立步骤。有 backend step 的动作必须声明 `operation`，其 backend operation 集合必须等于该 operation 的 `steps[].protocols` 集合。
- `goto` 只能向后或 `$end`；每个 step 必须可达；`when` 的 `goto` 必填且只能向后；`step.<id>.output.<name>` 只能引用前序 step。
- `errors` 写在 action 的 `errors`（错误码 → `inline`/`toast`/`field`/`alert`/`page`）；step 的 `errors` 是该 backend operation 的业务错误码。
- 运行时 `PageShell` 顺序执行 `steps`：`backend` 调 API client，`navigate` 切路由，`open_page` 开弹窗/抽屉，`close_page` 关闭，`refresh` 触发 `{ page, sources }`；`open_page.output` 会挂起宿主动作，`close_page.output` 返回值后从下一步恢复。`route.params.*` 来自 `page.params` 与宿主注入的 `routeParams`。

### 2.1.1 topics（页面内与宿主↔弹窗）

```yaml
topics:
  account_deleted:
    summary: "账号已删除"
    payload:
      - { id: id, type: _types.customs.id, required: true, description: "已删除账号 ID" }
    subscribe:
      - { action: refresh_after_delete }

actions:
  refresh_after_delete:
    summary: "删除后刷新详情"
    steps:
      - { id: refresh, kind: refresh, summary: "刷新账号详情", sources: [ detail ], goto: $end }
```

- `topics` 在顶层，与 `sources`/`actions` 平级；`publish` 不手写，由 `actions.steps[].kind=emit` 派生。
- `emit` 步骤必须声明 `topic`，`input` 必须覆盖 topic payload 的 `required` 字段且不得包含未声明载荷；类型必须与 payload 声明一致。
- `subscribe.action` 必须是本页动作；订阅动作不要求 widget trigger，也不能同时被 trigger 或 `page.init` 绑定。
- 同一个 topic 全局至少有一个 emit 与一个 subscribe；同名 topic 的 payload 字段类型与 required 必须一致。
- 运行时 `PageShell` 维护当前宿主与弹窗页面：emit 会把 payload 分发给已加载页面的订阅动作；订阅动作通过 `topic.*` 读取载荷，可执行 refresh/navigate 等普通步骤。当前只支持宿主↔弹窗与同页订阅，不提供跨路由全局总线。

### 2.2 flow 结构

```yaml
id: feature.flows.<feature>
pipelines:
  - { id: main, summary: "...", path: [ <operation>, <operation> ] }
operations:
  - id: <operation>
    summary: "..."
    params: [ { id: ..., type: ..., required: true, description: "..." } ]
    returns:
      - { id: ..., type: ..., value: step.<step>.<output>, description: "..." }
      - { id: err, type: error, value: '*', description: "失败时返回错误" }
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
          - { error: platform.errors.<domain>.errors.<CODE>, source: cap.protocols.http.<domain>.paths.<path>.<method> }
        rules:
          - { rule: feature.flows.<feature>.rules.<rule>, implemented_by: cap.services.<...> }
      - id: call
        summary: "..."
        kind: backend
        protocols: cap.protocols.http.<...>
        input: [ { id: ..., value: params.<...>, description: "..." } ]
        output: [ { id: ..., type: cap.services.<...>.schemas.<Type>, description: "..." } ]
        errors: [ ]
        rules:
          - { rule: feature.flows.<feature>.rules.<rule>, implemented_by: cap.services.<...> }
    implemented_by: [ feature.pages.<page> ]   # gen-graph 写回；每个 operation 至少一个页面
rules:
  - id: <rule>
    summary: "..."
    used_by: [ feature.flows.<feature>.operations.<operation> ]   # gen-graph 写回
```

- 每个 operation 至少出现在一条 pipelines path 中；路径内不得重复 operation。
- operation 的协议集合由 `steps[].protocols` 并集派生；每个 step 必须有非空 rules。
- `params` 必须命中 operation 服务闭包的参数或对象字段；页面动作的每个 call param 与 read source param 都必须是 `params` 中声明的名字。
- `returns` 除 `err` 外必须有 `value` 指向 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`；`err` 只能出现一次，type=error，`value: "*"`。
- 每个 step 必须声明 `input/output`（可为空）；`step.input.value` 只能是 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`，支持 `[index]`；step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- `kind=frontend` 的 step id 用 camelCase 本地函数名，必须非空 rules，不得带 protocol；每条 rule 禁止 `implemented_by`，本地函数名由 operation 名 + step 名派生。
- `kind=backend` 用 snake_case，每步至多一个 protocol；每条 rule 的 `implemented_by` 是可选的 service ID（`make gen-graph` 从闭包写回一个）。
- 每个 step 显式列出单行 `errors: [{ error, source }]`：backend source 是 protocol 或 implemented_by service；frontend 自身抛出的错误可省略 source，也可引用 frontend rule；operation 内所有 step.errors 并集必须等于 operation 闭包内 service 错误闭包。
- 带 protocol 的 step：input 必须覆盖目标 service 必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 子集，type 同族兼容。
- `rules` 只保留 `id/summary/used_by`；`summary` 是业务语义摘要，不参与结构校验。硬约束由 step.errors、service steps 与 scenario 承载。
- `cap.services` 仍在 step 的 `rules` 里引用 `feature.flows.<feature>.rules.<rule>`；页面动作 `rules` 必须属于该 operation 的 frontend step，`available_when.rules` 必须属于 operation 的 step.rules 并集。
- `platform.errors.errors[].used_by` 由 `make gen-graph` 写回：列出返回该错误的 flow step，并与 step.errors 双向校验。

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
          error: platform.errors.<CODE>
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
          route: feature.routes.<route>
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

- 页面只能通过生成的 API client 调用 `steps[].capability`；禁止直接写 URL 或引用 `data.*`。
- 错误码、字段、枚举、权限必须来自契约；不要自造字符串。
- 四态、actions 的 loading/error 与 steps 按 `features/pages` 实现；`page.view_states.states.*.enabled: false` 表示该状态没有 UI。
- 生成页优先按 `feature.routes` 的 path 挂载（`:param` 自动解析为 route.params）；`/pages/<page>` 保留为调试入口。`PageShell` 消费 `pageMeta.actions[].steps` 的 backend/navigate/open_page/close_page/refresh/set_state，以及触发点携带的 confirm 文案。
- 页面场景由 Playwright runner 执行；元素定位使用槽位内 widget 的 `id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-protocols` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools` 通过
- [ ] 每个 flow operation 至少出现在一条 pipelines path；每个 operation 的 steps 非空
- [ ] 每个带 backend step 的页面动作都被 flow operation 认领，operation 集合完全一致
- [ ] 每个页面 `ui.body` 非空，widget ID 全页唯一，字段 bind/source/状态/动作都被绑定
- [ ] 使用 `topics` 时，每个 topic 有 emit 与 subscribe，payload 跨页一致，订阅动作未被 trigger/page.init 重复绑定
- [ ] 新增/修改的 query 有 tables 场景；协议层引用 tables；页面层引用 protocols
- [ ] 正向与反向维度均有覆盖；negative 有明确错误码
- [ ] `make gen-flow-closure-check` 通过；新增 operation 的调用闭包已更新
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
