# ADR 0005：feature 契约的分层、唯一权威与三层验收

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：已采纳；2026-12-01 决策 1 由 ADR 0013 修订（presentation/layout 两轴、移除 page 根与条件布局），2026-12-03 由 ADR 0016/0017 再次修订（删除 layout，改用 ui 五槽位 + actions.steps）；2026-12-02 决策 2 的 `kinds[].rules` 部分由 ADR 0014 修订（改为 `operations[].steps[].rules` 显式组装），`input/output` 与规则结构由 ADR 0015 修订
- 日期：2026-11-27
- 取代：`docs/adr/0002-feature-contract-closure.md` 中 journey / kind.ui / flat layout / 双场景的部分
- 关联：`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`contracts/_meta/feature.flows.yaml`、`contracts/_meta/scenario.tables.yaml`、`contracts/_meta/scenario.protocols.http.yaml`、`contracts/_meta/scenario.pages.yaml`、`contracts/features/**`

## 背景

旧的 features 层不是“模板拼得不好”，而是缺少唯一权威关系：

1. `pages.layout` 把结构、字段、动作绑定、区域位置混在一个扁平列表里；没有 widget 词汇，页面可以凭空发明元素与视觉属性。
2. `flows.journey` 只有一个数组，把所有 kind 强行排成一条线，无法表达“A→B→C”和“A→D→B”两条独立用户路径；`kinds[].ui/api/rules` 与页面动作是两张手写表，靠 checker 双向补漏，仍会漂移。
3. `scenario.http` 与 `scenario.pages` 各自复制请求、响应与数据库断言；没有 query 层证据，页面测试也不引用协议测试。失败时无法判断是 query、协议还是页面的问题。
4. 规则只有 `kind` 维度，没有“前端执行/后端实现”的分层，页面与 service 对同一条规则的职责不清。

## 决策 1：页面 = widget 树 + 动作 + 排版

- 新增 `contracts/_meta/_widgets.yaml`：widget 类型、事件、变体、槽位、字段/数据能力的唯一注册表。`pages.ui.widgets[].widget` 只能引用注册项。
- `pages.ui`：`widgets`（唯一 `page` 根，其余都是顶层 widget，不支持嵌套）、`fields`、`filters`、`pagination`、`view_states`、`copy`、`empty_copy`。
- `pages.actions`：`flow`、`calls`、`rules`、`permission`、`available_when`、`effects`、`on_error`。动作绑定只由 widget 的 `events`、table 的 `props.row_actions`、form 的 `props.aux_actions` 产生。
- `pages.layout`：排版变体列表，只放置顶层 widget 到区域；非 default 变体必须有 `on`（state 或 action）。区域槽位、白名单与数量由 `_pages.yaml` 的页面类型约束（ADR 0011 三次修订）。
- 视觉、颜色、间距、动画只在 `_widgets.yaml` 的 variants 与 `_meta/_styles.yaml`（ADR 0006）；页面不得声明样式。

> 后续修订（2026-11-30）：页面类型改由 `page` 根节点的 `variant` 表达，类型与布局槽位登记在 `_pages.yaml`；`requires`/`forbids` 已移除；独立 `templates` 层已删除，页面仍由唯一 `page` 根 + widget 树 + `layout` 表达。
> 后续修订（2026-12-01）：`layout.regions[].span` 已移除；页面类型升级为槽位级组件约束（`_pages.yaml` 的 `slots[].required/max/accepts` 与页面级 `required_widgets`/`forbidden_widgets`/`max_widgets`），见 ADR 0011 三次修订。

**否决**：继续用扁平 `layout[].kind` 作为结构源；让页面自定义颜色/间距；把 action 绑定同时写在 layout 和 action 两处。

## 决策 2：flow 由页面动作反向认领，steps 拥有协议与规则

- 删除 `kinds[].ui`：页面动作的 `actions[].flow` 是 UI 入口的唯一源；flow-closure（已删除）曾反向展开。
- 删除 `kinds[].api`：kind 的协议集合由 `kinds[].steps[].protocols` 并集派生。
- 删除 `kinds[].rules`：kind 的规则集合由 `kinds[].steps[].rules` 并集派生。
- `journeys` 改为多条路径，每条 `path` 是一个可独立验收的闭环；每个 kind 至少出现在一条路径中。
- `kinds[].input/output` 声明业务入参与出参，checker 对服务参数/返回字段做硬校验。
- `rules[].layers` 至少一项：`backend` 必须有 `implemented_by` 且在 kind 闭包内；`frontend` 必须被页面动作引用。

**否决**：在 flow 里复制 service 的 query/table 链；让 flow 的 steps 成为 service 实现步骤的第二份描述。flow steps 是业务步骤，不是实现步骤。

## 决策 3：三层验收，逐层引用

```
scenario.pages -> scenario.protocols.http -> scenario.tables -> data.queries
```

- `scenario.tables`：从 query 出发，固定 `input`、`expect.returns`、`expect.db`；读 query 不得有数据变化。
- `scenario.protocols.http`：从 operation 出发，固定 `when`、`then.response/db`，用 `steps[].tables` 引用 tables 场景；不引用页面或 flow kind。
- `scenario.pages`：从页面动作出发，固定 `input/path_params/row`、`then.route/state/visible/hidden/data/db`，用 `steps[].protocols` 引用协议场景。
- 每层都必须有 `dimension: positive|negative`；negative 必须给出 `expect.error`/`then.error`，positive 禁止。
- 协议层与页面层保留自己的可执行 DB 断言；引用下层场景提供链路证据，不复制数据。

**否决**：只在页面层断言数据库；让 tables 场景反向引用页面；用“覆盖清单”代替真实引用。

## 决策 4：生成与校验

- `contract-check` 强制执行：widget 注册、树形包裹、动作/字段/数据/状态绑定、排版穷尽、flow I/O、steps 分层、三层场景引用与维度。
- `gen-graph` 继续写回规则 `implemented_by`；`flow-closure`（已删除）曾从 pages/flows/steps 展开 kind 的 triggers/apis/services/rules。
- `gen-scenarios` 输出 `tables.yaml`、`protocols/http/manifest.yaml`、`pages.yaml` 与各自 coverage。
- `gen-scenarios-strict` 是三层合并闸门；`-strict-tables` / `-strict-protocols` / `-strict-pages` 可分层执行，避免把 table 覆盖与协议/页面覆盖混为一个数字。table 层要求每个 query 有 positive、每个非 err 返回被断言、每个错误有 negative。

## 后果

- 新增页面时必须先选 widget、再声明动作、最后排版；AI 不能凭空发明元素。
- 新增业务操作时必须同时给出 flow kind 的 input/output/steps 与页面动作的 flow 绑定；checker 阻止“有按钮但 flow 没描述”。
- 新增验收必须先有 tables 场景，再有 protocol 场景引用它，最后页面场景引用 protocol 场景；链路断开会被 checker 报错。
- 当前缺口（明确记录，不伪装）：
  - `scenario.tables` 已覆盖全部 66 个 query 的 positive 与全部 query 错误的 negative；其中读/附件/字典/单位用例是结构性用例，独立 table runner 未实现，不能声称“已执行通过”。
  - `make gen-scenarios-strict-tables` / `-strict-protocols` 已通过；`-strict-pages` 仍有 23 个页面动作没有场景（attachment / dictionary / current_account 等），全层 `-strict` 因此未通过。这是结构覆盖，不代表场景已真实执行。
  - 协议层新增的 attachment/dictionary/unit 用例标记 `pending: true`；`acceptance_http` 默认跳过，避免结构性场景被当成真实回归。
  - 页面层 login/current_account/account_security 的 8 个场景标记 `pending: true`，并已补 `then.db`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
  - pending 协议场景已按 operation schema 生成请求体、path/query 参数与 actor 权限，并为 12 个写操作补 DB 断言；12 个只读接口不断言 DB。negative 前置数据已按 not-found / taken / parent / has-children / status / target 分类收敛，auth 行为分支与真实执行仍未逐条验证。
  - table 结构性写用例（update/move/bulk/status/soft-delete）已补 DB 断言；只读用例的 `expect.db` 保持为空，属于设计约定。
  - `login AUTH_TOKEN_INVALID`、`attachment object_key_taken`、`complete ATTACHMENT_INVALID` 已带 `faults`，runner 发送 `X-Acceptance-Faults`；API 仅在 `ACCEPTANCE_FAULTS=1` 时读取。auth/attachment 模块尚未实现，故障消费点待接线。
  - 页面 negative 场景要求 error 元素带 `data-error-code`，Playwright 精确比对 `then.error`。
  - `make test-acceptance-seed` 在 CI 的 `acceptance-seed` job 中用真实 PostgreSQL 校验协议与 table 场景的 `given.db`。
  - `then.events` 仍是 unverified warning，等待 outbox/事件 sink。
