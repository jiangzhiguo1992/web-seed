---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 presentation 与 ui.slots / 业务 operation / 三层验收）的完整流程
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
| 页面 ui.slots/字段/四态/动作 | `features/pages/<page>.yaml` |
| 业务 operation 路径/输入输出/规则/步骤 | `features/flows/<feature>.yaml` |
| query 层验收 | `scenarios/tables/<file>.yaml` |
| protocol 层验收 | `scenarios/protocols/http/<file>.yaml` |
| 页面验收 | `scenarios/pages/<file>.yaml` |

### 2.1 page 结构

```yaml
id: feature.pages.<page>
page: <page>
presentation: route              # route | dialog | drawer；容器映射固定

ui:
  sources:
    list:
      capability: cap.services.<service>.<method>
      operation: cap.protocols.http.<file>.<operation>
      params: { ... }
  slots:
    toolbar:
      - { id: create_btn, widget: button, variant: primary, triggers: [ { on: click, action: create } ] }
    body:
      - id: <widget>
        widget: <registered widget>
        props: { ... }
        triggers:
          - { on: <channel>, action: <action> }
    footer:
      - { id: pager, widget: pagination, props: { source: list } }
  fields: [ ... ]
  view_states: { ... }

actions:
  <action>:
    operation: feature.flows.<feature>.operations.<operation>   # 有 calls 时必填
    calls:
      - capability: cap.services.<service>.<method>
        operation: cap.protocols.http.<file>.<operation>
    rules: [ feature.flows.<feature>.rules.<frontend rule> ]
    effects:
      - { effect: navigate, route: feature.routes.routes.<page> }
```

- `presentation` 只有 `route` / `dialog` / `drawer` 三个值；容器映射固定为 `route→page`、`dialog→dialog`、`drawer→drawer`。
- `feature.routes` 是唯一挂载源：`route` 页必须被恰好一个 route 挂载；`feature.routes.not_found.page` 是唯一不挂载的 route 页；dialog/drawer 不得被 route 挂载，且必须被至少一个 `open_page` 打开。
- `ui.slots` 是唯一的界面结构源；槽位固定为 `header`/`toolbar`/`body`/`aside`/`footer`，`body` 必须非空；每个槽位是有序的 widget 实例列表。
- `ui.slots[].widget` 必须来自 `_meta/_widgets.yaml` 且 `placements` 含 `page`；未注册、不可页面放置或没有 gen_pages renderer 的 widget 直接报错。
- widget 实例 ID 全页唯一；没有 `page` 哨兵根节点，widget 不支持嵌套。
- `props` 与 `triggers` 的 key 必须是该 widget 在 `_widgets.yaml` 声明；`props` 值必须匹配声明的 kind；未声明直接报错。
- `triggers` 的 `on` 必须由该 widget 的 `triggers` 声明；一个 action 必须被恰好一个 trigger 绑定。
- `ui.sources` 的每个 key 必须被至少一个 table/detail/timeline/chart/pagination 消费；本页 `used_by` 中的每个 GET operation 必须被一个 source 认领。
- 每个字段必须被至少一个 widget 放置；form 通过 `props.fields`，table/detail/timeline 通过 `props.fields` + `props.source`。
- `view_states` 必须有 loading/error/forbidden + empty 或 idle；每个 `enabled: true`（默认）状态必须被一个 widget 的 `states` 承载；`enabled: false` 表示当前页面没有对应 UI。
- 每个 action 的 `calls[].operation` 集合必须等于其 operation 的 `steps[].protocols` 集合。
- `effects` 只允许 `navigate` / `open_page` / `close_page` / `refresh` / `toast`；route/page/source 引用必须存在；`close_page` 只能出现在非路由页。
- 运行时 `PageShell` 把 `refresh` 与成功关闭的 `open_page.refresh_on_close` 转成 `refresh` 事件，payload 为 `{ page, sources }`；默认按 `pageMeta.sources` 调 `api.call` 并合并数据；挂载后也会加载初始 sources，传入 `refresh` prop 可覆盖 refresh 行为。`data` 仍用于注入静态上下文。`refresh_on_close` 只在带 `calls` 的动作成功后关闭弹窗时触发；取消、遮罩关闭不触发。`PageShell` 监听 `props.page`：切页会关闭弹窗并清空旧页面的 data/state，再重新加载目标页 sources。
- `PageShell` 的 `routeParams` 用于解析 `route.params.*`；`resolveFrom` 支持点路径与 param `default`，宿主可注入 `query/user/device/page/auth` 上下文。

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
- 页面场景的 `page.action` 必须绑定 `flow.operation`；动作有 `calls` 时 `protocols` 必填且覆盖全部 call operation，纯导航动作可省略。
- tables 的 positive 场景必须用 `expect.returns` 断言全部非 err 返回；negative 不得声明 returns。
- 页面尚未实现时，页面场景标 `pending: true`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
- 每层 `dimension=negative` 必须有 `expect.error`/`then.error`，positive 禁止。
- `given.db` + 全部步骤必须覆盖链路表；每步 `then.db` 只能写该步 service 的写表。

## 3. 校验

```bash
make gen-graph
make contract-check
```

`contract-check` 会校验：widget/props/trigger 注册表、presentation/ui.slots、字段-source-状态-动作绑定、flow pipelines/operation I/O/规则组装/step 数据流、三层场景引用/维度/表覆盖、features 数据边界。

## 4. 生成

```bash
make gen
make gen-rule-tests
make gen-check
```

`gen_pages` 为每个 `feature.pages` 生成 render function、`pageMeta` 与按页动态 import 的 `page-registry.ts`；字段/筛选项的 `enum` 会被解析成 select options。`gen_api_client` 从 HTTP 契约生成 `operations.ts`，`gen_openapi_types` 生成 `openapi.ts`，前端按 operation ID 调用并获得请求/响应类型。

新增/删除规则后运行 `make gen-rule-ids`。严格覆盖目标分层：`make gen-scenarios-strict-tables` / `-strict-protocols` / `-strict-pages`；`make gen-scenarios-strict` 是三层合并。

## 5. 实现

- 页面只能通过生成的 API client 调用 `calls[].capability`；禁止直接写 URL 或引用 `data.*`。
- 错误码、字段、枚举、权限必须来自契约；不要自造字符串。
- 四态、actions 的 pending/error/effects 按 `features/pages` 实现；`view_states.enabled: false` 表示该状态没有 UI。
- 生成页可由 `/pages/<page>` 挂载；`PageShell` 消费 `pageMeta` 的 `confirm` 与 `open_page`/`close_page`/`navigate`/`toast` effects。
- 页面场景由 Playwright runner 执行；元素定位使用 `ui.slots[].id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-protocols` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools` 通过
- [ ] 每个 flow operation 至少出现在一条 pipelines path；每个 operation 的 steps 非空
- [ ] 每个带 `calls` 的页面动作都被 flow operation 认领，operation 集合完全一致
- [ ] 每个页面 `ui.slots.body` 非空，widget ID 全页唯一，字段/source/状态/动作都被绑定
- [ ] 新增/修改的 query 有 tables 场景；协议层引用 tables；页面层引用 protocols
- [ ] 正向与反向维度均有覆盖；negative 有明确错误码
- [ ] `make gen-flow-closure-check` 通过；新增 operation 的调用闭包已更新
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
