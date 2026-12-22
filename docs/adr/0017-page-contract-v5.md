# ADR 0017：页面契约 v5——页面对象、字段级绑定、动作步骤与页面内事件

- 状态：已采纳（Phase 1 已落地：page 对象、顶层 sources、五槽位、字段 bind、actions.steps、page.refs 由 gen-graph 写回；Phase 2 已落地宿主↔弹窗 topics；Phase 3 已落地 dialog returns、递归 widget 嵌套与 widget_states 最小面；局部状态子树与 flow step 的 when/goto 仍暂缓）
- 日期：2026-12-03
- 修订：ADR 0016（`ui.slots` / `ui.sources`）、ADR 0013（actions/effects）、ADR 0008（render function）
- 关联：`contracts/_meta/feature.pages.yaml`、`contracts/_meta/feature.flows.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/scenario.pages.yaml`、`contracts/features/pages/*.yaml`、`scripts/cmd/internal/check/pages.go`、`scripts/cmd/gen_pages`、`apps/web/admin/src/shared/PageShell.vue`

> 2026-12-16 后续变更：本文示例中的权限点 `account_write` 已按 [ADR 0044](0044-rbac-dynamic-roles-permission-entry-points.md) 拆为 `account_create` / `account_update`；权限要求统一在 `platform.rbac.entry_points` 声明。

## 背景

页面契约 v4 的形状是：顶层 `page` 字符串 + `presentation`，`ui.sources`，`ui.slots`（header/toolbar/body/aside/footer 的扁平 widget 列表），`actions`（calls/effects/on_error/label/confirm/pending），以及可选的 `analytics`。它解决了 v3 的 `ui.widgets + regions` 双写问题，但仍有四个真实缺口：

1. **页面没有入参/出参契约。** `route.params.*` 只在参数映射里出现，页面本身不声明它需要哪些参数；`navigate` 也没有 params，`account_create` 创建成功后无法把新账号 ID 传给 `account_detail`。
2. **字段只有“显示名”，没有“来源路径”。** `ui.fields` 与 widget 的 `props.fields` 只说显示哪些字段，没有声明字段来自哪个 source 的哪个响应路径、以读还是写方式绑定；敏感级别只能靠字段名猜。
3. **动作没有步骤与分支。** `actions.calls` 是无序调用列表，`effects` 是成功后的固定序列；无法表达“先校验、再调用、失败回到表单、成功后跳转”的控制流，也无法表达“这一步产生什么数据、下一步消费什么数据”。
4. **动作承担了 UI。** `label/confirm/danger/pending/on_error.ui/toast` 都是界面决策，却写在 `actions` 里；`PageShell` 直接消费 `pageMeta.confirm/pending/onError`，导致“动作契约”和“界面契约”耦合。

同时，这次指示中的两点与已采纳决策直接冲突，必须先说明：

- **`sources` 外提**是对 ADR 0016 §3（`sources` 移入 `ui`）的反转。
- **widget 嵌套/局部 states** 是对 ADR 0016、ADR 0013 §2、ADR 0008（“widget 不支持嵌套；条件布局需要生成路径后才能重新引入”）的反转；`contracts/_meta/_widgets.yaml` 第 6 行也明确写了“不支持嵌套 widget”，checker 对 widget 条目里的 `slots` 直接报错。
- **`contractspec.Field` 没有递归字段引用**（`scripts/cmd/internal/contractspec/spec.go:243-277`），任意深度的 widget 树不能只靠页面 YAML 解决，必须先给元层加递归能力。
- **运行时只有一个页面级状态**（`PageShell.vue:52,62-69,314`），没有 per-widget 状态存储，也没有前端 topic 总线；把 `confirm/pending/error` 移进 `ui`、引入 `topics` 都必须同步改 `PageShell` 与 `gen_pages`，否则契约会变成不可执行的声明。

因此，本 ADR 的结论不是“六条全部照做”，而是：**接受有硬约束价值的部分，暂缓需要新运行时/新元层的部分，并把反转记录成一次明确决策。**

## 决策总览

| 指示 | 结论 | 理由 |
|---|---|---|
| 1. 顶部页面对象 + 引用/初始化 | **部分采纳** | `page` 对象、`params/returns`、`on_init` 有价值；inbound/outbound 手写会形成第二真相，改为 `gen-graph` 生成；`inline/internal_load` 没有运行时，暂缓 |
| 2. `sources` 外提 + 字段级绑定 | **采纳** | 数据访问不属于 UI；`bind.read/write/to` 可以用现有 service schema 做确定性校验；记录为对 ADR 0016 的反转 |
| 3. 五个槽位 + 嵌套 + 局部 states | **部分采纳** | 五个槽位可做（`toolbar` 归入 `header` 的 toolbar 变体）；递归嵌套已按最小面落地（flex 容器 + `node_ref`），`widget_states + when + set_state` 最小面已落地，局部状态子树仍单独立项 |
| 4. `topics` | **采纳但收敛范围** | 先做页面内 + 宿主↔dialog/drawer；全局跨页总线需要订阅者生命周期与权限模型，暂缓 |
| 5. `actions.steps` + `goto/when` | **采纳，分阶段** | 步骤化/分支/数据绑定是真实缺口；但必须同步改 `gen_pages` 与 `PageShell`，不能只改元数据 |
| 6. 去掉 analytics | **采纳，独立清理** | 与页面契约解耦；先确认是只删页面字段，还是删整个 `platform.analytics.events` 能力 |

## 目标结构

以下是 Phase 1 的目标形状；`topics` 与嵌套 widget 是 Phase 2/3，见“分期”。

```yaml
id: feature.pages.account_list
summary: "账号列表页"
schema_version: 1
stability: draft
do_not: [ "..." ]

page:
  name: account_list                 # 必须等于文件 stem
  presentation: route                # route | dialog | drawer
  params: []                         # 入参签名；route 页必须与 route.path 的 :param 完全一致
  returns: []                        # 出参签名；仅非 route 页
  refs:                              # gen-graph 写回，write: forbidden
    inbound:
      - { from: feature.routes.routes.account_list, kind: route }
      - { from: feature.pages.account_detail, kind: navigate }
    outbound:
      - { to: feature.pages.account_create, kind: navigate }
      - { to: feature.pages.account_delete_confirm, kind: dialog }
  on_init: []                        # 挂载时执行的动作名；这些动作不要求 widget trigger

sources:
  list:
    capability: cap.services.account.services.List
    operation: cap.protocols.http.account.paths.admin.v1.account.get
    params:
      status: { from: query.status, enum: cap.lifecycles.account.states.values, optional: true }

ui:
  header:
    - { id: filters, widget: filters }
    - { id: create_btn, widget: button, variant: primary, props: { label: "新建账号" }, triggers: [ { on: click, action: create } ] }
  nav: [ ]
  body:
    - { id: account_table, widget: table, props: { source: list }, triggers: [ { on: row, action: activate } ] }
    - { id: loading_skeleton, widget: skeleton, variant: table, states: [ loading ] }
    - { id: empty_state, widget: empty_state, states: [ empty ] }
  aside: [ ]
  footer:
    - { id: pager, widget: pagination, props: { source: list } }
  fields:
    - id: number
      render: text
      bind:
        read: list.items[].number
        to: [ { widget: account_table, prop: fields } ]
    - id: nickname
      widget: string
      bind:
        read: list.items[].nickname
        write: form.nickname
        to: [ { widget: account_table, prop: fields }, { widget: create_form, prop: fields } ]
  view_states: { ... }

actions:
  activate:
    summary: "激活账号"
    operation: feature.flows.account.operations.activate
    permission: platform.rbac.permissions.account_write
    available_when: { transitions: [ cap.lifecycles.account.transitions.activate ] }
    steps:
      - id: call
        kind: call
        summary: "调用激活接口"
        capability: cap.services.account.services.Activate
        operation: cap.protocols.http.account.paths.admin.v1.account/{id}/activate.post
        input:
          - { id: id, value: row.id }
        output: [ ]
        errors:
          - { error: platform.errors.ACCOUNT_NOT_FOUND, source: [ cap.services.account.services.Activate.steps.load ] }
        emit: [ topics.activated ]
        goto: $end
```

## 分层规则

### 1. `page` 对象

- `page.name` 必须等于文件 stem；ID 仍由 targets 派生为 `feature.pages.<stem>`。
- `page.presentation` 仍是 `route|dialog|drawer`，容器映射不变。`inline`/`internal_load` 不作为 presentation 或 ref kind，直到 `gen_pages`/`PageShell` 有真实渲染路径。
- `page.params` 是入参签名：`{ id, type, required }`。route 页的 `params` 必须与 `feature.routes.routes[].path` 的 `:param` 集合完全一致；dialog/drawer 的 required params 必须被每个 `open_page` 调用覆盖。默认值不写在页面入参里；需要默认值时由调用方 step.input 的 `default` 提供，避免出现无运行时执行的声明。
- `page.returns` 是出参签名：`{ id, type, required }`，只允许非 route 页，可声明多个，`required: false` 表示调用方可以不接收。调用方在 `open_page` step 的 `output` 里接收它可以接收的返回值；`close_page.input` 提供必填返回值，`close_page.output` 声明实际返回字段后宿主动作继续，取消时停止。route 页的“返回”没有运行时语义，不建模。
- `page.refs` 是生成字段（`generated: true` + `write: forbidden`）。`inbound/outbound` 由 `gen-graph` 从 `feature.routes`、`actions.steps[].kind=navigate|open_page`、`topics` 的跨页订阅推导；手写内容一律报错。`kind` 封闭为 `route|navigate|dialog|drawer|topic`。
- `page.on_init` 是动作名列表，不是新的步骤树；它只是“挂载触发”的绑定。列在这里的动作不要求 widget trigger，但仍要满足 action 的全部其他规则。source 的初始加载仍由 `PageShell` 负责，`on_init` 只承载额外的 frontend/backend 操作。
- 不新增 `layout/style/cache/keep_alive/permission`：布局在 `feature.routes`，样式在 `_widgets/_styles`，权限在 route/action。

### 2. `sources` 与字段级绑定

`sources` 移到顶层，与 `ui` 平级；这记录为对 ADR 0016 §3 的反转。语义保持：

- 每个 key 绑定 `capability + operation + params`；
- 本页 `used_by` 里的每个 GET operation 必须被一个 source 认领；
- `refresh`/`refresh_on_close` 与 `scenario.pages.then.sources` 仍引用这些 key。

字段级绑定放在 `ui.fields[].bind`，不新建第二份 source 字段清单：

```yaml
fields:
  - id: nickname
    widget: string
    bind:
      read:
        - { source: list, field: nickname }
      write: form.nickname             # form.<field>
      mode: two_way
      to:
        - { widget: account_table, prop: fields }
        - { widget: create_form, prop: fields }
```

硬规则：

- `bind.read[].source` 必须是已声明的 source key，`field` 必须能在该 service 的返回 schema 中解析；`sensitivity=secret` 的字段只能出现在 `write`，不能出现在 `read`。
- `bind.write` 必须是 `form.<field>`，且该字段的控件必须可写；该字段必须被至少一个 action step 的 `input` 以 `form.<field>` 消费。
- `bind.to[].widget` 必须是本页 widget 实例；`prop` 封闭为 `fields`/`field`/`x`/`series`，由 checker 校验。
- 每个数据字段（非 `copy` 静态字段）必须恰好有一个 `bind`；每个 source 必须至少有一个 `read` 绑定；每个表单字段必须有一个 `write` 绑定。
- `props.fields` 保留为显示顺序，checker 校验集合与 `bind.to` 完全一致；`gen_pages` 按它渲染列/字段。
- `ui.filters[].id` 必须是 source params 中 `from: query.<name>` 的参数名，不靠隐式同名规则。

### 3. `ui` 的五个槽位

- 槽位固定为 `header/nav/body/aside/footer`，`body` 非空；每个槽位是有序 widget 列表。
- `toolbar` 不再作为槽位：工具条是 `section` 的 `toolbar` 变体，放进 `header`；`nav`/`aside` 分别是左/右侧栏。`_widgets.yaml` 需要补 `section.nav` 配方（`_styles.yaml` 已有 sidebar 尺寸 token）。
- 五个槽位共享同一份 item 字段。实现用 `_meta/feature.pages.yaml` 的命名节点 `nodes.page_widget` + 每个槽位 `node_ref: page_widget` 复用，checker 与 `gen_pages` 共用同一结构；不需要 YAML anchor，也不会产生第二份字段清单。
- 每个 widget 条目保留 `id/summary/widget/variant/variants/props/triggers/states`。`summary` 是新增的必填说明；不新增 `style/class`（ADR 0016 §5 已删除实例级样式覆盖）。
- **递归嵌套已落地（最小面）**：`contractspec.Schema.nodes` + `Field.node_ref` 支持命名节点自引用，`feature.pages` 的 `page_widget` 节点递归引用自身；页面 `widgets` 只允许 `flex` 容器，深度上限来自 `feature.pages.limits.max_widget_depth`（当前 32），`gen_pages` 递归渲染，checker 展平后校验 props/triggers/states/字段绑定。任意 widget 都能嵌套仍不做，避免布局语义失控。
- **per-widget 局部状态已落地最小面**：`ui.widget_states` 定义 `{ initial, values }`，widget 用 `when: [{ state, value }]` 组合可见性，action step `set_state` 切换；全部 `when` 条件 AND，并与页面 `state` 同时生效。仍不支持“局部状态子树替换/叠加”，那会引入状态所有权与组合语义。

### 4. `topics`

`topics` 是**前端页面内事件**，不要与 `cap.queues`（后端消息队列、异步、跨进程）混用。

```yaml
topics:
  activated:
    summary: "账号已激活"
    payload:
      - { id: id, type: _types.customs.id, required: true, description: "账号 ID" }
    subscribe:
      - { action: reload }
```

硬规则：

- 每个 topic 至少一个 publisher 和一个 subscriber；发布点由 `actions.steps[].kind=emit` 反推，不单独维护 `publish` 列表。
- publisher step 的 `input` 必须覆盖 `payload` 的 required 字段，required 载荷必须写 `required: true`，且每项必须声明 `type`，类型同族兼容。
- `subscribe` 只能引用本页动作；订阅动作不要求 widget trigger，也不能同时被 trigger 或 `on_init` 绑定。
- 跨页订阅必须存在宿主↔dialog/drawer 的 `open_page` 关系，checker 双向校验，禁止全局广播；`page.refs` 会记录 `kind: topic` 的入边/出边。
- 不把 `topics` 当作后端消息的别名；需要持久化/跨进程的通知仍走 `cap.queues`。

### 5. `actions.steps`

`calls` 改为有序 `steps`；页面步骤是 **UI 编排**，不是 `feature.flows.operations.steps` 的复制。业务步骤仍在 flow operation，页面步骤负责“校验、调用、导航、发事件”。

```yaml
actions:
  save:
    summary: "保存账号"
    operation: feature.flows.account.operations.create
    permission: platform.rbac.permissions.account_write
    steps:
      - id: validate
        kind: frontend
        summary: "本地校验"
        input: [ { id: number, value: form.number } ]
        output: [ ]
        rules: [ feature.flows.account.rules.number_format ]
        errors: [ ]
        goto: call
      - id: call
        kind: call
        summary: "调用创建接口"
        capability: cap.services.account.services.Create
        operation: cap.protocols.http.account.paths.admin.v1.account.post
        input:
          - { id: number, value: form.number }
          - { id: nickname, value: form.nickname }
        output: [ { id: account, type: data.entities.account } ]
        errors:
          - { error: platform.errors.ACCOUNT_NUMBER_TAKEN, source: [ cap.services.account.services.Create.steps.check_unique ] }
        goto: emit
      - id: emit
        kind: emit
        summary: "广播账号已创建"
        topic: created
        input:
          - { id: id, value: "step.call.output.account.id", type: _types.customs.id, required: true }
        goto: done
      - id: done
        kind: navigate
        summary: "进入详情"
        route: feature.routes.routes.account_detail
        input:
          - { id: id, value: "step.call.output.account.id", type: _types.customs.id, required: true }
        goto: $end
```

硬规则：

- `kind` 封闭为 `frontend|call|navigate|open_page|close_page|refresh|emit|set_state`。`call` 必须有 `capability + operation + input + output + errors`；`navigate` 必须有 `route + params`；`open_page` 必须有 `page + params`；`close_page` 只能出现在非 route 页；`emit` 必须有 topic；条件分支写在 step 的 `when` 字段，不是独立步骤。
- `steps[].id` 在 action 内唯一；`goto` 只能指向本 action 更靠后的 step 或 `$end`，保证无环；每个 step 必须从第一个 step 可达。
- `when` 分支：`{ input, expr, goto }`，`expr` 只能引用本 step 的 `input.<name>[.<field>]`、字面量和 `== != > >= < <= && || !`；引用的字段必须可按静态类型解析；list 不能比较。
- `input.value` 的封闭前缀：`form.*`、`route.params.*`、`row.*`、`query.*`、`device.*`、`user.*`、`page.*`、`auth.*`、`step.<id>.output.*`、`page.params.*`。引用必须存在且类型兼容。
- 有 `call` step 的 action 必须声明 `operation`，且全部 `call.operation` 的集合必须等于该 operation 的 `steps[].protocols` 集合；没有 `call` 的 action 不得声明 `operation`。
- `permission` 与 `available_when` 保留（访问/业务门禁，不是 UI）；`rules` 移到 step 级，不再在 action 顶层重复。
- 删除 action 上的 `label/confirm/danger/pending/effects/on_error/calls`：
  - 按钮文案 → widget `props.label`；
  - 二次确认 → UI 的 confirm widget + state，或 `open_page` 到 dialog；由 `topics`/`open_page` 触发，不在 action 里写 `confirm: true`；
  - pending/error → `view_states` + `topics`（`saving`/`failed`），由 UI 订阅；
  - 错误码 → step `errors`；错误呈现映射放到 `ui.errors`（`{ code, show: field|inline|alert|page, field? }`），不再放 `actions.on_error.ui`。
- `gen_pages` 的 `pageMeta` 必须相应改为 `{ sources, fields, actions: [{ name, steps, permission, availableWhen }], viewStates, topics, bindings }`；`PageShell` 改为按 step 执行，不能再消费 `confirm/pending/onError/effects/calls`。

### 6. `feature.flows` 的 `goto/when`（不采纳）

原计划给 flow step 增加可选 `when/goto`。后续实现审查后不采纳：

- flow step 是业务分解与数据流节点，不是运行时控制流；真正的分支由 service step 的 `when/goto`、lifecycle 状态和错误闭包承载。
- 在 flow 层再声明一套 `when/goto` 会形成两套控制流，且当前闭包/错误传播仍按线性 step 计算，无法保证一致性。
- 页面 `actions.steps` 需要 `when/goto`，因为它在浏览器内实际执行；flow 层没有对应的执行器，写进去就是不可执行声明。

因此 flow 保持线性 `steps`；需要分支时下沉到 service step。

### 7. `analytics`

> 2026-12-04：已按推荐删除整个 `platform.analytics.events` 能力；本节保留决策记录。

页面级 `analytics` 与 `platform.analytics.events` 是两件事：

- 如果只去掉页面字段，必须同时删掉 `platform.analytics.events` 里 `trigger: mount` 的页面事件，以及 `analytics-refs` 对 `page.analytics.page_view` 的校验；否则 checker 会出现孤儿引用。
- 如果整个能力都不需要（当前 `provider.default: noop`，没有真实后端消费者），应一次性删除 `contracts/platform/analytics/`、`contracts/_meta/platform.analytics.events.yaml`、`analytics.go`、索引/文档/测试；这是一次独立清理，不混在页面 v5 里。

## 否决/暂缓的方案

- **手写 `refs.inbound/outbound`**：与 routes/effects 形成第二真相；必须生成。
- **`inline`/`internal_load` 引用类型**：当前没有页面嵌入运行时；写进契约等于不可执行声明。
- **任意深度 widget 嵌套**：需要元层递归 + 递归生成器 + 嵌套布局/运行时；单独立项。
- **per-widget 局部状态机**：已落 `widget_states + when + set_state` 最小面；没有局部子树替换/叠加模型。
- **全局跨页 topic 总线**：没有订阅者生命周期、权限与重复页面处理；先做宿主↔dialog/drawer。
- **在 `sources` 里再建一份模型字段清单**：与 service schema 重复；字段级绑定只写 `read/write/to`，字段类型/敏感级别从 service/entity 解析。
- **在 action 里保留 label/confirm/pending/on_error.ui**：这些是 UI 决策；移到 `ui`/topics 后 actions 只表达业务与导航。

## 迁移分期

### Phase 0：确认与低风险扩展（可立即做）

- 写本 ADR 并确认命名（`page` vs `mount`）、analytics 删除范围、五槽位是否保留 `toolbar` 作为 header 变体。
- 给 flow step 增加可选 `when/goto`（向后兼容，现有 flow 不改）。
- 给页面 widget 增加可选 `summary`（无运行时影响）。
- 独立清理 analytics（如果确认删除整个能力）。

### Phase 1：页面 v5 主迁移（一个原子 PR）

- `feature.pages` 元数据改为 `page` 对象 + 顶层 `sources` + 五槽位 + `ui.fields[].bind` + `actions.steps`。
- 17 个页面实例全部迁移；`feature.routes` 的 route params 与 `page.params` 对齐。
- `pages.go` 重写页面索引/校验；`gen_pages` 改为按 bindings 生成字段列表与 action meta；`PageShell` 改为按 steps 执行；`page-types.ts`/`page-registry.ts` 同步。
- `scenario.pages` 的 `action/state/widget/sources` 引用保持，但 `then.error` 改为从 step.errors 解析；`gen_scenarios` 同步。
- 文档：`contracts/_meta/README.md`、`contracts/features/README.md`、`docs/playbooks/add-feature.md`、`docs/playbooks/contract-change.md`。

### Phase 2：页面内 topics

- `topics` 字段 + step `emit` + `view_states[].on` + 页面内/宿主-弹窗订阅。
- `PageShell` 增加 topic 分发与状态合并；`gen_pages` 输出 topic 元数据；场景增加 topic 断言。

### Phase 3：递归嵌套（已落地最小面）与局部状态（研究项）

- `contractspec.Field` 的递归引用 + 深度/环检测。
- `gen_pages` 递归渲染；`PageShell`/CSS 嵌套布局；widget 子树 props/triggers/states 校验。
- 只有出现明确页面（例如复杂 dashboard/内联面板）且 Phase 1/2 稳定后再做。

## 验证

Phase 1 的完成定义：

```bash
make contract-check
make gen
make gen-check
make test-tools
make test-web
make lint
make check-docs
make gen-rule-ids
make gen-scenarios-strict-pages
```

任何一项失败都不算完成；生成物、页面 meta、Playwright 场景与文档必须在同一个 PR 内闭环。

## 开放问题

1. 页面对象叫 `page`（内部 `name`）还是 `mount`（内部 `page`）？推荐 `page`，AI 读写最直接。
2. `analytics` 是只删页面字段，还是删整个 `platform.analytics.events`？推荐后者（当前是 noop，没有真实消费者）。
3. 五槽位是否保留 `toolbar` 作为 `header` 的 section 变体？推荐保留变体、删除槽位。
4. 嵌套 widget 与局部 states 是否现在就需要？推荐 Phase 3；如果现在需要，先把 `contractspec` 递归与 `gen_pages` 递归渲染拆成独立 ADR。
5. 跨页 topics 是否只允许宿主↔dialog/drawer？推荐是；全局总线暂不做。
