---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 presentation 与 layout / 业务 kind / 三层验收）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/features/**` 的页面、flow、规则与验收场景。
> 不适用：只改实现、只改平台约定（分别见 `contract-change.md` 与对应组 README）。

## 0. 硬前提

1. **先读** `contracts/features/README.md`、`_meta/_widgets.yaml`、`_meta/_pages.yaml`、`_meta/feature.pages.yaml`、`_meta/feature.flows.yaml`、`_meta/scenario.{tables,protocols.http,pages}.yaml`、`contracts/features/routes.yaml`。
2. **一个业务主体一个 flow**：`features/flows/<feature>.yaml` 承载 journeys、kinds、steps 与规则；规则不再单独建目录。
3. **一个 PR 闭环**：契约 + 生成物 + 实现 + 测试；禁止先合契约后补实现。
4. **一次最多改 5 个契约文件**；超过先拆功能。

## 1. 定位功能

```bash
grep -n "<关键词>" contracts/features/flows/*.yaml contracts/features/pages/*.yaml contracts/features/routes.yaml
```

先回答：

- 业务 kind 是什么？它出现在哪些 journey 路径中？
- 每个 kind 由哪些页面动作触发？动作调用哪些 protocol？
- 页面由哪些 widget 组成？字段、状态、动作绑定在哪里？
- 哪一层验收能证明这条链路：tables → protocols → pages？

## 2. 改契约

| 要改什么 | 改哪里 |
|---|---|
| 入口/菜单/布局 | `features/routes.yaml` |
| 页面 widget 树/字段/四态/动作/排版 | `features/pages/<page>.yaml` |
| 业务 kind 路径/输入输出/步骤/规则 | `features/flows/<feature>.yaml` |
| query 层验收 | `features/scenarios/tables/<file>.yaml` |
| protocol 层验收 | `features/scenarios/protocols/http/<file>.yaml` |
| 页面验收 | `features/scenarios/pages/<file>.yaml` |

### 2.1 page 结构

```yaml
id: feature.pages.<page>
page: <page>
presentation: route              # route | dialog | drawer；来自 _meta/_pages.yaml
route: feature.routes.<page>     # route presentation 必填；dialog/drawer 不得声明
layout: list                     # 来自 _meta/_pages.yaml 的 layouts

sources:
  list:
    capability: cap.services.<service>.<method>
    operation: cap.protocols.http.<file>.<operation>
    params: { ... }

ui:
  widgets:
    - id: <widget>
      widget: <registered widget>
      props: { ... }
      triggers:
        - { on: <channel>, action: <action> }
  fields: [ ... ]
  view_states: { ... }

actions:
  <action>:
    kind: feature.flows.<feature>.<kind>   # 有 calls 时必填
    calls:
      - capability: cap.services.<service>.<method>
        operation: cap.protocols.http.<file>.<operation>
    rules: [ feature.flows.rules.<feature>.<frontend rule> ]
    effects:
      - { effect: navigate, route: feature.routes.<page> }

regions:
  body: [ { widget: <top-level widget> } ]
```

- `presentation` 必须是 `_meta/_pages.yaml` 的 `presentations` key；`route=required` 时 `route` 必填且路由回指本页；`route=forbidden` 时不得声明 `route`。`feature.routes.not_found.page` 是唯一例外。
- `layout` 必须是 `_meta/_pages.yaml` 的 `layouts` key；版式是开放集合，新增版式只改 `_pages.yaml`，不在 checker 里硬编码。
- `ui.widgets[].widget` 必须来自 `_meta/_widgets.yaml` 且 `placements` 含 `page`；未注册、不可页面放置或没有 gen_pages renderer 的 widget 直接报错。
- `props` 与 `triggers` 的 key 必须是该 widget 在 `_widgets.yaml` 声明；`props` 值必须匹配声明的 kind；未声明直接报错。
- `triggers` 的 `on` 必须由该 widget 的 `triggers` 声明；一个 action 必须被恰好一个 trigger 绑定。
- `style` 的 key 必须是该 widget 配方已声明的属性；value 必须引用 `_styles` 或该属性声明的 keyword；`gen_pages` 生成 per-instance 样式。
- 没有 `page` 哨兵根节点；所有 widget 都是顶层实例，由 `regions` 放置；widget 不支持嵌套。
- `sources` 的每个 key 必须被至少一个 table/detail/timeline/chart/pagination 消费；本页 `used_by` 中的每个 GET operation 必须被一个 source 认领。
- 每个字段必须被至少一个 widget 放置；form 通过 `props.fields`，table/detail/timeline 通过 `props.fields` + `props.source`。
- `view_states` 必须有 loading/error/forbidden + empty 或 idle；每个 `enabled: true`（默认）状态必须被一个 widget 的 `states` 承载；`enabled: false` 表示当前页面没有对应 UI。
- 每个 action 的 `calls[].operation` 集合必须等于其 kind 的 `steps[].protocols` 集合。
- `effects` 只允许 `navigate` / `open_page` / `close_page` / `refresh` / `toast`；route/page/source 引用必须存在；`close_page` 只能出现在非路由页。
- 非路由页（dialog/drawer）必须被至少一个 `open_page` 打开。

### 2.2 flow 结构

```yaml
id: feature.flows.<feature>
journeys:
  - { id: main, summary: "...", path: [ <kind>, <kind> ] }
kinds:
  - id: <kind>
    summary: "..."
    input: [ { name: ..., type: ..., required: true, description: "..." } ]
    output: [ { name: ..., type: ..., description: "..." } ]
    steps:
      - { id: validate, summary: "...", layer: backend, rules: [ ... ] }
      - { id: call, summary: "...", layer: backend, protocols: [ cap.protocols.http.<...> ] }
rules:
  - id: feature.flows.rules.<feature>.<rule>
    kind: constraint|invariant|policy
    layers: [ frontend, backend ]
    summary: "..."
    verified_by: [ scenario.protocols.http.<file>.<name> ]   # policy/invariant 必填；或测试文件
    decision: [ ... ]
```

- 每个 kind 至少出现在一条 journey path 中；路径内不得重复 kind。
- kind 的协议集合由 `steps[].protocols` 并集派生；规则集合由 `steps[].rules` 并集派生；不要手写 `api`/`rules`/`ui`。
- `input` 必须命中 kind 服务闭包的参数或对象字段；有 UI 时，页面动作读取的 `form/row/route` 输入必须被声明。
- `output` 必须命中服务返回名/返回字段；失败输出可写 `{ name: err, type: error }`。
- `layers` 含 `backend` 的规则必须有非空 `implemented_by`（`make gen-graph` 写回），且在引用它的 kind 闭包内。
- `layers` 含 `frontend` 的规则必须被至少一个页面动作的 `rules` 或 `available_when.rules` 引用。
- `cap.services` 仍在 step 的 `rules` 里引用 `feature.flows.rules.<feature>.<rule>`。
- `policy` / `invariant` 必须有 `verified_by`：指向 `scenario.protocols.http.*` / `scenario.pages.*` 的步骤 `rules`，或 `scripts/cmd/internal/check/*_test.go`（policy 用 `policyExpectations`，invariant 用 `invariantAssertions`）。
- 非 `call` 的 `decision.target` 必须先在 `policy_targets` 注册。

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
        rules: [ feature.flows.rules.<feature>.<rule> ]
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
        kind: <kind>
        page: feature.pages.<page>
        action: <action>
        rules: [ feature.flows.rules.<feature>.<rule> ]
        protocols: [ scenario.protocols.http.<file>.<name> ]
        input: { ... }
        then:
          route: feature.routes.<route>
          db: { added: {...}, changed: {}, removed: {}, unchanged: strict }
```

- 协议场景从 operation 出发，不引用页面/flow kind；`steps[].tables` 必须覆盖该步写表。
- 页面场景的 `page.action` 必须绑定 `flow.kind`；动作有 `calls` 时 `protocols` 必填且覆盖全部 call operation，纯导航动作可省略。
- tables 的 positive 场景必须用 `expect.returns` 断言全部非 err 返回；negative 不得声明 returns。
- 页面尚未实现时，页面场景标 `pending: true`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
- 每层 `dimension=negative` 必须有 `expect.error`/`then.error`，positive 禁止。
- `given.db` + 全部步骤必须覆盖链路表；每步 `then.db` 只能写该步 service 的写表。

## 3. 校验

```bash
make gen-graph
make contract-check
```

`contract-check` 会校验：widget/props/trigger/style 注册表、presentation/layout/regions、字段-source-状态-动作绑定、flow journeys/kind I/O/steps 分层/规则分层、三层场景引用/维度/表覆盖、features 数据边界。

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
- 页面场景由 Playwright runner 执行；元素定位使用 `ui.widgets[].id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-protocols` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools`、`make test-rules` 通过
- [ ] 每个 flow kind 至少出现在一条 journey；每个 kind 的 steps 非空
- [ ] 每个带 `calls` 的页面动作都被 flow kind 认领，operation 集合完全一致
- [ ] 每个页面 regions 完整，顶层 widget 穷尽放置，字段/source/状态/动作都被绑定
- [ ] 新增/修改的 query 有 tables 场景；协议层引用 tables；页面层引用 protocols
- [ ] 正向与反向维度均有覆盖；negative 有明确错误码
- [ ] `make gen-flow-closure-check` 通过；新增 kind 的调用闭包已更新
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
