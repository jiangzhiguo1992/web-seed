---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 widget 树 / 业务 kind / 三层验收）的完整流程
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
route: feature.routes.<route>

ui:
  widgets:
    - { id: page_root, widget: page, variant: <page kind> }
    - { id: <widget>, widget: <registered widget> }
    - { id: <data_widget>, widget: <registered widget>, props: { ... } }
  fields: [ ... ]
  filters: [ ... ]
  pagination: { ... }
  view_states: { loading: {...}, empty: {...}, error: {...}, forbidden: {...} }
  copy: { ... }

actions:
  <action>:
    flow: feature.flows.<feature>.<kind>   # 有 calls 时必填
    calls: [ ... ]
    rules: [ feature.flows.<feature>.<frontend rule> ]
    effects: [ { effect: navigate, route: feature.routes.<route> } ]
    on_error: [ ... ]

layout:
  - id: default
    regions:
      body: [ { widget: <top-level widget> } ]
```

- `page_root.variant` 必须是 `_meta/_pages.yaml` 的页面类型，且页面类型固定为 list/detail/form/dashboard/activity/auth/empty 七个，禁止追加；页面类型约束槽位、槽位级 widget 白名单、必填/禁用 widget 与总数上限，不替代 widget 树。
- 多轴 widget 用 `variant` 选主轴、`variants: { axis: value }` 选其余轴；轴由 `_widgets.variants[].axis` 声明，同一轴只能选一个值。
- `ui.widgets[].widget` 应来自 `_meta/_widgets.yaml`；未注册 widget 不在契约层报错，由生成/实现阶段处理。颜色、间距、动画只由 `_meta/_widgets.yaml` 的组件配方表达，页面不得声明样式。
- `ui.widgets[].props` 是该 widget 的特有属性；它是自由 map，由 `gen_pages`、组件 props 与 TypeScript 类型检查校验，不在契约层校验形状。通用事件与状态仍写在 `events`/`states`，不放进 `props`。
- 唯一根节点是 `widget: page`；其他 widget 都是顶层 widget，由 `layout.regions` 放置；widget 不支持嵌套。
- `events` 的 value 必须是本页 action；事件名由生成器/组件解释，`_widgets` 不再声明事件注册表。
- 每个字段必须被至少一个 widget 放置；每个 data key 必须被至少一个 table/detail/pagination/chart 消费。
- `view_states` 必须有 loading/error/forbidden + empty 或 idle；除 `when: "false"` 外每个状态必须被一个 widget 的 `states` 承载。
- `layout` 必须恰好一个 default；每个变体必须把每个顶层 widget 放置一次；非 default 变体必须有 `on`（state 或 action）；`gen_pages` 生成 default 与 `on` 条件布局：`on.state` 按 `props.state` 切换，`on.action` 在对应动作触发时切换；state 布局优先于 action 布局。
- 每个 action 的 `calls[].operation` 集合必须等于其 flow kind 的 `steps[].protocols` 集合。
- `effects` 的 route/widget/data 引用必须存在。
- `from` 只允许 `query` / `route.params` / `form` / `row` / `device` / `user` / `page` / `auth` 前缀。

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
  - id: feature.flows.<feature>.<rule>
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
- `cap.services` 仍在 step 的 `rules` 里引用 `feature.flows.<feature>.<rule>`。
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
        rules: [ feature.flows.<feature>.<backend rule> ]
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
        rules: [ feature.flows.<feature>.<rule> ]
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

`contract-check` 会校验：widget 注册/树形包裹/字段-动作-数据-状态绑定/排版穷尽、flow journeys/kind I/O/steps 分层/规则分层、三层场景引用/维度/表覆盖、features 数据边界。

## 4. 生成

```bash
make gen
make gen-rule-tests
make gen-check
```

新增/删除规则后运行 `make gen-rule-ids`。严格覆盖目标分层：`make gen-scenarios-strict-tables` / `-strict-protocols` / `-strict-pages`；`make gen-scenarios-strict` 是三层合并。

## 5. 实现

- 页面只能通过生成的 API client 调用 `calls[].capability`；禁止直接写 URL 或引用 `data.*`。
- 错误码、字段、枚举、权限必须来自契约；不要自造字符串。
- 四态、actions 的 pending/error/effects 按 `features/pages` 实现。
- 页面场景由 Playwright runner 执行；元素定位使用 `ui.widgets[].id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-protocols` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools`、`make test-rules` 通过
- [ ] 每个 flow kind 至少出现在一条 journey；每个 kind 的 steps 非空
- [ ] 每个带 `calls` 的页面动作都被 flow kind 认领，operation 集合完全一致
- [ ] 每个页面 layout 完整，顶层 widget 穷尽放置，字段/动作/数据/状态都被绑定
- [ ] 新增/修改的 query 有 tables 场景；协议层引用 tables；页面层引用 protocols
- [ ] 正向与反向维度均有覆盖；negative 有明确错误码
- [ ] `make gen-flow-closure-check` 通过；新增 kind 的调用闭包已更新
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
