# 功能契约（features）

> 功能 = 页面结构 + 页面交互 + 业务流程 + 三层验收证据。描述“页面上有什么、能做什么、底层走哪个协议、每一步如何从用户操作验证到数据库”。
> 生命周期属于 capabilities，见 `capabilities/README.md`；**不描述像素、颜色与组件实现**。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `routes.yaml` | 路由、菜单、布局、页面级权限 | Vue Router 配置、菜单数据 |
| `pages/<page>.yaml` | `presentation`（挂载形态）、`layout`（版式）、`sources`（读侧来源）、`ui`（顶层 widget/字段/状态）、`actions`（交互与协议）、`regions`（区域放置） | 页面骨架、query 类型、表单校验、testid |
| `flows/<flow>.yaml` | 多条 `pipelines` 路径、业务 `operations`、operation 的 `params/returns/steps`、内嵌软规则 | 动作编排、错误清单、调用闭包 |

**规则不单独成目录**：规则内嵌在 `flows/*.yaml` 的 `rules:`，是 `id + summary + used_by` 的软约束索引；`summary` 是面向人和 AI 的业务语义，不参与结构校验。硬约束由 `steps[].errors`、`cap.services` steps 与 scenario 承载。`cap.services` 通过 service step 的 `rules` 引用 `feature.flows.<flow>.rules.<rule>`；规则与 operation 的 `used_by` 由 `gen-graph` 写回。

## 2. 唯一权威关系

```
pages.actions[].operation ─────────> flows.operations
pages.actions[].calls[].operation ─> cap.protocols.http
pages.actions[].calls[].capability ─> cap.services
pages.ui.widgets[].triggers ───────> pages.actions
pages.regions ─────────────────────> pages.ui 顶层 widget
flows.operations[].steps[].rules[].rule ───> flows.rules
flows.operations[].steps[].rules[].implemented_by ─> [cap.services.<file>.services.<service>.steps.<step>, ...]（backend step，全部直接实现步，gen-graph 写回）
flows.operations[].steps[].rules[].implemented_by ─> [self]（frontend step，本地函数名由 operation + step 派生）
flows.operations[].steps[].protocols ───> cap.protocols.http
flows.operations[].implemented_by ────> feature.pages（gen-graph 写回）
flows.rules[].used_by ──────────────> flows.operations（gen-graph 写回）
platform.errors.errors[].used_by ───> flows.operations[].steps（gen-graph 写回）
scenario.tables[].query ───────────> data.queries
scenario.protocols.http[].steps[].operation ─> cap.protocols.http
scenario.protocols.http[].steps[].tables ────> scenario.tables
scenario.pages[].steps[].page/action ────────> pages
scenario.pages[].steps[].protocols ──────────> scenario.protocols.http
```

- **页面动作是 UI 触发的唯一源**：flow 不手写 UI 入口；flow-closure 从 `pages.actions[].operation` 反向展开，避免两张表互相漂移。
- **operation 的协议集合由 steps 派生**：`steps[].protocols` 的并集就是 operation 的协议集合。
- **规则随 step 显式组装**：每个 step 必须有非空 rules；所有 step 的 rules 并集必须等于 operation 后端闭包规则与页面 frontend 规则的并集，双向检查。
- **step 是数据流节点**：每个 step 的 input/output 必须成链，operation.returns 只能引用 step output；不允许悬空参数或返回值。
- **错误有唯一归属**：每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空：backend source 是闭包内的 service step ID 列表，必须列出全部 producer step；只有没有 step producer 时才写 protocol。frontend source 是 `feature.flows.<flow>.rules.<rule>` ref 或 `self`，且错误必须属于 operation 闭包；operation 内错误并集必须等于 service 错误闭包。
- **只有 `scenarios/**` 允许引用 `data.*`**；pages/flows 不得引用表、查询或存储。

## 3. page：presentation / layout / ui / actions / regions

```yaml
id: feature.pages.login
page: login
presentation: route
route: feature.routes.routes.login
layout: auth

ui:
  widgets:
    - id: password_form
      widget: form
      props: { fields: [ auth_type, identifier, password ] }
      triggers:
        - { on: submit, action: submit }
      states: [ idle, loading ]
    - { id: login_error, widget: alert, variant: error, states: [ error ] }
    - { id: login_forbidden, widget: alert, variant: forbidden, states: [ forbidden ] }
  fields:
    - { name: identifier, widget: string, required: true, maxLength: 254, label: "账号标识" }
  view_states:
    idle: {}
    loading: {}
    error: {}
    forbidden: {}

actions:
  submit:
    operation: feature.flows.auth.operations.login
    calls:
      - capability: cap.services.auth.login
        operation: cap.protocols.http.auth.paths./login.post
        params:
          identifier: { from: form.identifier, type: _types.basics.string, required: true }
    effects:
      - { effect: navigate, route: feature.routes.routes.account_list }
    on_error:
      - { error: platform.errors.auth.errors.AUTH_INVALID_CREDENTIALS, ui: "inline" }

regions:
  body:
    - { widget: password_form }
    - { widget: login_error }
    - { widget: login_forbidden }
```

### 3.1 presentation 与 layout

- `_pages.yaml` 是两个正交注册表：`presentations` 决定**怎么挂载**（`route`/`dialog`/`drawer`），`layouts` 决定**怎么排版**（槽位、槽位级 widget 白名单、必填/禁用/数量上限）。
- `presentation` 必填，必须是 `presentations` 的 key；`route=required` 时 `route` 必填且路由回指本页；`route=forbidden` 时不得声明 `route`。`feature.routes.not_found.page` 是唯一允许 route 为空的路由页。
- 非路由页（dialog/drawer）必须被至少一个动作的 `open_page` 打开；`close_page` 只能出现在非路由页。
- `layout` 必填，必须是 `layouts` 的 key。版式注册表是开放的：新增版式只改 `_pages.yaml`，不在 checker 里硬编码。
- 页面容器由 `presentation.container` 决定（page/dialog/drawer）；容器不是页面实例，不得出现在 `ui.widgets`。

### 3.2 ui、sources 与 triggers

- `ui.widgets` 是唯一的界面结构源；没有 `page` 哨兵根节点，所有 widget 都是顶层实例，由 `regions` 放置；widget 不支持嵌套。
- `widget` 必须来自 `_widgets.yaml` 且 `placements` 含 `page`；未注册、不可页面放置或没有 gen_pages renderer 的 widget 直接报错。
- 多轴 widget 用 `variant` 选主轴、`variants: { axis: value }` 选其余轴；轴由 `_widgets.variants[].axis` 声明，同一轴只能选一个值。
- `props` 与 `triggers` 的 key 必须是该 widget 在 `_widgets.yaml` 声明的白名单；`props` 的值必须匹配声明的 kind，未声明的属性直接报错。
- `triggers` 是动作绑定的唯一通道：`{ on, action }`；`on` 必须由该 widget 的 `triggers` 声明。一个 action 必须被恰好一个 trigger 绑定。
- `sources` 是读侧绑定：每个 key 必须绑定 service + HTTP operation + params，并被至少一个 table/detail/timeline/chart/pagination 消费；本页 `used_by` 中的每个 GET operation 必须被一个 source 认领。
- `style` 是实例级样式覆盖：key 必须是该 widget 配方已声明的属性（`base` 或 `variants[].properties`），value 必须引用 `_styles` 或该属性声明的 keyword；`gen_pages` 生成 per-instance 样式。
- `fields` 写在 `ui.fields`；每个字段必须被至少一个 widget 放置。table/detail/timeline/chart/pagination 通过 `props.source` 绑定来源，form 通过 `props.fields` 放置字段；`required` 与 `optional` 不得同时为 true。
- `enum` 的 label 解析顺序固定：`data.enums.*.values[].description` → `value`；生命周期状态优先复用同域 `data.enums.<domain>_status` 的 description，否则回退 `value`。
- `ui.view_states` 必须包含 loading/error/forbidden + empty 或 idle；`enabled: false` 表示该状态当前没有对应 UI，`enabled: true`（默认）必须被至少一个 widget 的 `states` 承载。

### 3.3 actions

- 有 `calls` 的动作必须声明 `operation`；无 `calls` 的纯导航/纯 UI 动作不得声明 `operation`。
- `operation` 指向 `feature.flows.<flow>.operations.<operation>`；动作的 `calls[].operation` 集合必须等于该 operation 的 `steps[].protocols` 集合。
- `rules` 是该动作在前端执行或提示的业务规则；必须属于该 operation 的 frontend step；命名空间是 `feature.flows.<flow>.rules.<id>`。
- `effects` 是动作成功后的页面效果：`navigate`（route）、`open_page`（非路由页，可带 `refresh_on_close`）、`close_page`（非路由页）、`refresh`（本页 source key）、`toast`。
- `on_error` 的错误码必须是该动作某次 call 的 operation 业务错误码；`available_when` 的 lifecycle 与规则引用必须存在。

### 3.4 regions

- `regions` 的 key 必须是 `layout` 在 `_pages.yaml` 声明的槽位。
- 每个顶层 widget 必须恰好放置一次；每个槽位的 widget 必须在白名单内且不超过上限。
- 必填槽位、必填 widget、禁用 widget 与页面级总数上限由 `layout` 决定。

## 4. flow：pipelines + operations + rules + steps

```yaml
id: feature.flows.account

pipelines:
  - { id: lifecycle, summary: "主闭环", path: [ browse, create, view, update, activate, suspend, delete ] }

operations:
  - id: create
    summary: "创建账号"
    params:
      - { id: number, type: _types.customs.account_number, required: true, description: "账号编号" }
    returns:
      - { id: account, type: data.entities.account, value: step.create.account, description: "创建后的账号" }
      - { id: err, type: error, value: '*', description: "失败时返回错误" }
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
      - id: validate
        summary: "校验编号唯一性"
        kind: backend
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output: [ ]
        errors:
          - { error: platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN, source: [ cap.services.account.services.create.steps.check_unique, cap.services.account.services.create.steps.create_account ] }
        rules:
          - { rule: feature.flows.account.rules.number_unique, implemented_by: [ cap.services.account.services.create.steps.check_unique ] }
      - id: create
        summary: "写入账号"
        kind: backend
        protocols: cap.protocols.http.account.paths./admin.post
        input:
          - { id: number, value: params.number, description: "账号编号" }
        output:
          - { id: account, type: data.entities.account, description: "创建后的账号" }
        errors: [ ]
        rules:
          - { rule: feature.flows.account.rules.number_format, implemented_by: [ cap.services.account.services.create.steps.validate ] }
    implemented_by:
      - feature.pages.account_create

rules:
  - id: number_format
    summary: "账号编号格式"
    used_by: [ feature.flows.account.operations.create ]
```

- `pipelines` 是多条独立流水线；每条 `path` 是 operation 的有序序列，不表达分支。每个 operation 至少出现在一条路径中，路径内不得重复 operation。
- `operations[].params` 是业务入参，允许为空，必须命中 operation 服务闭包内的参数或对象字段；页面动作的每个 call param 与 read source param 都必须是 `params` 中声明的名字。
- `operations[].returns` 是业务出参，允许为空；除 `err` 外必须有 `value` 指向 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`；`err` 只能出现一次、type=error、`value: "*"`。
- `operations[].steps` 是业务执行步骤：`kind=frontend` 是页面本地函数（id 用 camelCase，必须非空 rules，不得带 protocol）；`kind=backend` 是 service（id 用 snake_case，每步至多一个 protocol）。
- 每个 step 必须声明 `input/output`（可为空）。`step.input.value` 只能是 `params.<path>` 或前序 `step.<id>.output.<output>.<path>`，支持 `[index]`；每个 step output 必须被后续 step input 或 `returns.value` 消费；每个 `params` 必须被至少一个 step input 消费。
- 带 protocol 的 step：input 必须覆盖目标 service 的必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 的子集，type 同族兼容。
- 每个 step 显式列出 `errors: [{ error, source: [ ... ] }]`，source 必填且非空列表：带 protocol 的 backend source 是本步 protocol/implemented_by 闭包内的 service step ID，有具体 step producer 时必须列全；只有没有 step producer 时才写 protocol。无 protocol 的 backend source 是本步声明的直接实现 step，不要求列出 implemented_by 的全部错误。frontend source 是本步 rule ID 或 `self`；operation 内所有 step.errors 的并集必须等于 operation 闭包内 service 错误闭包。
- `steps[].rules` 必须有非空；允许跨 flow 引用已声明的 rules。backend step 的每条 rule 的 `implemented_by` 是必填的非空列表，由 `gen-graph` 写回 operation 闭包内该规则的全部直接实现 step ID；无 protocol 的 backend step 该列表只作完整实现展示，errors 仍以本步声明的 source 为准。frontend step 的 `implemented_by` 固定为 `[ self ]`，本地函数名由 operation 名 + step 名派生。
- 页面动作 `rules` 必须属于该 operation 的 frontend step；`available_when.rules` 必须属于 operation 的 step.rules 并集。
- `rules[]` 只保留 `id/summary/used_by`：`summary` 是软约束摘要（不可执行）；`used_by` 是引用该规则的 operation 集合，由 `gen-graph` 写回。
- `operations[].implemented_by` 是通过 `steps[].protocols` 实现该 operation 的页面集合，由 `gen-graph` 写回为多行列表；每个 operation 至少有一个页面入口。
- `platform.errors.errors[].used_by` 是返回该错误的 flow step 集合，由 `gen-graph` 写回并双向校验。

## 5. 验收场景

三层验收场景的字段、约束与示例已移到 [`scenarios/README.md`](../scenarios/README.md)：

- `scenarios/tables/<file>.yaml`：query 入参 → 返回 → 表数据；
- `scenarios/protocols/http/<file>.yaml`：operation → 请求/响应 → 表数据；
- `scenarios/pages/<file>.yaml`：页面动作 → 页面元素/数据 → 持久数据。

页面与流程契约不得引用 `data.*`；持久化断言只属于 `scenarios/**`。

## 6. 不做的事

- 不定义组件实现、样式、间距、颜色、像素坐标；只定义 widget 类型、事件、变体与排版区域。
- 不复制 service 内部 query/table 链到 flow；flow 只引用 protocol、service 与规则，闭包由 checker 校验、由 flow-closure 展开（含 step 级 rules/errors/source）。
- 不在 pages/flows 引用 `data.tables` / `data.queries` / `data.storage`；只有 `scenarios/**` 例外。
- 不写不可执行的散文规则；policy/invariant 必须可执行或被行为断言覆盖。
- 不手写 UI 入口；页面动作的 `operation` 是唯一入口。规则随 step 显式组装，operation 的协议集合继续由 steps 派生。
