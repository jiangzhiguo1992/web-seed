# ADR 0013：页面契约 v3——presentation/layout 两轴、widget 实例绑定与页面联动

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：已采纳
- 日期：2026-12-01
- 修订：ADR 0005 决策 1（页面结构）、ADR 0008（render function 的输入形状）、ADR 0011（`_pages.yaml` 与 widget 注册表）
- 关联：`contracts/_meta/_pages.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`contracts/_meta/feature.flows.yaml`、`contracts/_meta/scenario.pages.yaml`、`scripts/cmd/gen_pages`、`scripts/cmd/internal/check`
> 后续修订（2026-12-03）：`_pages.yaml` 已删除，`layout`/`regions` 由 `ui.slots` 取代，随后又由 ADR 0017 改为 `page` 对象 + `ui` 五槽位 + 顶层 `sources`；本文保留为历史决策记录。

## 背景

页面契约已经有多轮“加字段”式修订，但三个根本问题没有解决：

1. **`_pages.yaml` 的轴错了。** 原来的 7 个固定页面类型（list/detail/form/dashboard/activity/auth/empty）是布局原型，不是挂载形态。`_widgets.yaml` 注册了 `dialog`/`drawer`，但没有任何版式槽位接受它们，`open_dialog`/`close_dialog` 从未可用；固定集合也迫使新增版式必须改 checker。
2. **widget 实例没有硬约束。** `ui.widgets[].props` 是自由 map，`events` 是自由映射；checker 只检查引用存在，不检查属性名、属性类型、触发通道。`alert` + `events: { retry: ... }` 能通过校验，但 `gen_pages` 把 `alert` 渲染成静态 `div`，动作永远不可达。
3. **页面结构靠 `page` 根节点和条件布局拼接。** 根节点只承载 `variant` 标签；条件布局的 `on` 在真实页面中 0 使用，`gen_pages` 却维护了整套 state/action 切换逻辑；`data` 既不是 schema，又承担了 GET operation 认领、source 命名和参数映射。

结论：不再继续在旧结构上打补丁，而是把它拆成三个正交概念：**怎么挂载（presentation）**、**怎么排版（layout）**、**实例绑定什么（widget props/triggers/sources/effects）**。

## 决策

### 1. `_pages.yaml` = slots + presentations + layouts

- `slots`：全局槽位词汇（header/toolbar/body/aside/footer）。
- `presentations`：挂载形态与容器。`route` 的容器是 `page` 且必须有 route；`dialog`/`drawer` 的容器分别是 `dialog`/`drawer` 且禁止 route。容器是页面外壳，不是页面实例。
- `layouts`：开放版式集合。每个版式声明有序槽位、槽位级 widget 白名单（`required`/`max`/`accepts`）与版式级 `required_widgets`/`forbidden_widgets`/`max_widgets`。
- 删除固定 7 类型与 `pagedef.RequiredPageTypes`；新增版式只改 `_pages.yaml`。

### 2. 页面 = presentation + layout + 顶层 widget + regions

- `feature.pages` 顶层字段：`presentation`、`route`、`layout`、`style`、`sources`、`ui`、`actions`、`regions`。
- 删除 `page` 根 widget：`ui.widgets` 全部是顶层实例；`regions` 按版式槽位放置，每个实例恰好一次。
- `regions` 是唯一的放置源；`gen_pages` 按 `layouts[].slots` 顺序渲染。
- 删除条件布局 `on`：布局切换不在契约里表达；如未来需要，必须重新设计并同时提供生成/校验路径。

### 3. `_widgets.yaml` 声明实例白名单

- 每个 widget 条目新增 `props`（`kind` + `required`）与 `triggers`（触发通道）。
- `props.kind` 是封闭词汇：`string`/`bool`/`int`/`field`/`field_list`/`source`/`action`/`action_list`/`item_list`/`command_list`/`form_source`。
- `triggers` 是封闭通道：button/toggle `click`，form `submit`/`aux`，table `row`。
- 页面实例的 `props`/`triggers` 必须逐 key 命中；未声明直接报错。`props` 值必须匹配 kind；`action`/`action_list`/`command_list` 必须命中本页 action。
- 页面实例的 `style` 只能覆盖该 widget 配方已声明的属性（`base` 或 `variants[].properties`），value 只能引用 `_styles` 或属性 keyword；`page.style` 同理，作用在 `presentation.container`。
- `_widgets`/页面字段里的 `enum` 引用由 `gen_pages` 解析成确定性的 `value/label` options；`data.enums.*` 与 `cap.lifecycles.*.states.values` 是唯一来源。
- 页面 widget 条目新增 `props`/`triggers`；字段控件/展示条目（`field_control`/`field_render` + `applies_to`）保持原样，页面放置检查继续拒绝不含 `page` placement 的条目。

### 4. `feature.pages.sources` 取代 `data`

- `sources` 是读侧来源绑定：每个 key 绑定 `capability` + `operation` + `params`。
- 本页 `used_by` 中的每个 GET operation 必须被一个 source 认领；每个 source 必须被至少一个 table/detail/timeline/chart/pagination 消费。
- 删除 `data.cache` 与 `stale_time`/`refetch_on_focus`（0 消费者）。
- widget 用 `props.source` 绑定 source，不再用 `props.data`；`pagination` 用 `props.source` 计数。

### 5. actions 与 widgets 双向绑定

- `actions[].flow` 改名为 `actions[].kind`：它存的是 kind ID，不是 flow ID。
- 一个 action 必须被恰好一个 widget trigger 绑定；每个 `enabled: true` 的 `view_state` 必须被至少一个 widget 的 `states` 承载。
- `form.*` 参数必须由绑定 form 的 `fields` 覆盖；`row.*` 参数必须来自 table 的 `row` trigger。
- effects 收敛为五种：`navigate`、`open_page`（可带 `refresh_on_close`）、`close_page`、`refresh`（本页 source key）、`toast`。删除 `close_and_redirect`/`open_dialog`/`close_dialog`/`show`/`hide`（0 使用）。
- 非路由页必须被至少一个 `open_page` 打开；`close_page` 只能出现在非路由页。`account_delete_confirm` 是真实 dialog 样例：`account_detail.open_delete_confirm` 打开它，弹窗内 `confirm`/`cancel` 关闭它；`account_filter_drawer` 是 drawer 样例：`account_list.open_filters_drawer` 打开它，`apply`/`cancel` 关闭它。`/pages/account_detail` 与 `/pages/account_list` 的 Playwright 用例验证打开与关闭。

### 6. 规则命名空间改为 `feature.flows.<flow>.rules.<name>`

- `feature.flows` 文件 ID 仍是 `feature.flows.<flow>`；规则 ID 从 `feature.flows.<flow>.<name>` 改为 `feature.flows.<flow>.rules.<name>`。
- `cap.services`、`feature.pages`、`scenario.*` 的规则引用同步改；`implemented_by` 仍由 `gen-graph` 反向生成并精确比对。
- 场景步的 `then.data` 改为 `then.sources`，只允许引用本页 source key。

## 后果

- 所有 9 个页面实例已迁移到 v3；`not_found` 是唯一允许 route 为空的路由页。
- `gen_pages` 为每个 `feature.pages` 生成 render function、`pageMeta` 与 `page-registry.ts`；`regions` 决定版式渲染，`pageMeta` 暴露 actions/confirm/danger/pending/effects/onError/calls，`PageShell` 通过注入的 `PageApi` 执行 calls，并消费 `permission`/`confirm`/`onError` 与 `open_page`/`close_page`/`navigate`/`toast` effects。
- 生成的 form 控件通过 `field` 事件回写 `PageShell.localData`，`calls[].params.from=form.*` 从回写值解析；空值不会进入请求参数。
- `gen_api_client` 从 `cap.protocols.http` 生成 `operations.ts`（method/path/pathParams/queryParams/bodyKey 与 errorCodes 映射）；`gen_openapi_types` 从 OpenAPI 生成 `openapi.ts` 的 schema 与 operation 请求/响应类型；`createApiClient` 的 `call` 用 `OperationTypes` 做编译期校验，运行时按 operation ID 执行 fetch，并把数值 `biz_code` 映射回 `platform.errors.*`。
- `PageShell` 的 `navigate` 效果同步 `history.pushState` 到 `/pages/<page>`，`popstate` 回退恢复页面；页面切换时状态回到 `idle`。`page-registry.ts` 只导出 `pageLoaders`/`pageRoutes`，页面组件用动态 import 按页拆分；`shared/page-route.ts` 是 `/pages/<slug>` 的唯一解析/构造处。
- 新增 dialog/drawer 页必须先声明 `presentations`，再通过宿主页 `open_page` 打开；不再依赖 `open_dialog`。
- 规则 ID 重命名是一次性迁移；旧 ID 在契约、生成物、文档和测试中全部替换。
- 条件布局暂时没有替代方案：需要按状态切换结构的页面，应在 `gen_pages` 增加明确的生成路径后重新引入，不能只写在契约里。
- 删除 `PageRenderer`/`WidgetRenderer` 运行时解释路径后，页面结构只由生成的 render function 表达；契约与实现漂移会直接表现为 `make contract-check` 或 `make gen-check` 失败。

## 验证

- `make contract-check`：`page-presentation`/`page-layout`/`page-widget-registry`/`page-widget-props`/`page-widget-style`/`page-widget-binding`/`page-action-effects`/`page-protocol`。
- `make test-tools`：`internal/check` 的 v3 页面、widget、flow 规则测试；`gen_pages` 的 generation 测试。
- `make gen`：`apps/build/contracts/**`、`apps/web/admin/src/generated/*.generated.ts` 无 diff。
- `make gen-graph-check`：`implemented_by` 双向一致。
