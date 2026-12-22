# ADR 0002：feature 契约的闭环、页面元素与双类场景

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：已被 `docs/adr/0005-feature-contract-layers.md` 取代（journey/kind.ui/flat layout/双场景部分）
- 日期：2026-11-26
- 关联：`contracts/_meta/feature.flows.yaml`、`contracts/_meta/feature.pages.yaml`、`contracts/_meta/scenario.http.yaml`、`contracts/_meta/scenario.pages.yaml`、`contracts/features/**`、`docs/adr/0003-acceptance-runners.md`

## 背景

原 `features` 契约存在三个结构性缺陷：

1. `flows` 以 `scope: ui|api` 和扁平 `steps` 组织。一个文件混放多个业务操作，步骤只表达“点哪个页面动作”，既不保证业务闭环，也不绑定 HTTP operation；规则虽然内嵌，但没有“哪个业务操作拥有这条规则”的硬关系。
2. `pages` 只有数据源、四态、动作和字段清单。动作不绑定 operation，字段不绑定位置与表单，页面无法从契约确定“元素在哪里、点击触发什么、哪些字段属于哪个表单”。`transition_ui` 还是不可执行的散文。
3. `scenarios` 只有 `http` 一类，一个场景只覆盖一个 operation，无法表达“创建 → 激活 → 删除”这样的流程；页面侧没有验收契约，Playwright 只能靠实现者自由发挥。

结果不是“模板随意拼接”，而是契约缺少三个硬关系：**业务 kind ↔ UI 动作 ↔ HTTP operation**、**页面字段/动作 ↔ 布局元素**、**场景步骤 ↔ flow kind**。

## 决策 1：flow 由 kind 组成，journey 给出闭环顺序

`feature.flows` 改为：

```yaml
journey: [ create, update, activate, suspend, delete ]
kinds:
  - id: activate
    summary: "激活账号"
    ui:
      - { page: feature.pages.account_detail, action: activate }
      - { page: feature.pages.account_list, action: activate }
    api: [ cap.protocols.http.account.activate ]
    rules: [ feature.flows.account.rules.activate_requires_pending_or_suspended ]
```

- 一个 kind = 一个用户可执行、可验收的业务操作；`journey` 必须恰好覆盖全部 kind 一次，表达模板的业务闭环顺序，不表达分支（分支属于 `cap.lifecycles`）。
- 每个 kind 必须有非空 `api`；`ui` 可选，但一个 kind 可以列出多个页面入口。UI 入口的 `calls[].operation` 集合必须与 `api` 完全一致。
- 页面动作只能归属一个 kind；所有带 `calls` 的页面动作必须被某个 kind 认领；所有 `used_by` 含页面的 HTTP operation 必须至少出现在一个 kind 的 `api` 中。这三条闭合检查消除了“页面有按钮但流程没描述”和“operation 没人触发”的漂移。
- 每条规则必须被至少一个 kind 引用；`implemented_by` 仍由 `gen-graph` 从 service steps 反向写回，不在 flow 手写实现细节。
- 删除 `scope`、`entry`、`steps`、`next`、`on_success`。入口由第一个 UI kind 的页面路由决定；页面跳转属于 `actions.on_success`。

**否决**：一个 kind 一个文件。kind 是 flow 内的业务单元，不是文件边界；拆文件会让闭环校验和规则归属失去全局视角。

## 决策 2：页面契约必须声明数据源协议、动作调用与元素布局

`feature.pages` 的新增/收紧：

- `data[].operation` 必填：每个查询数据源必须绑定一个 HTTP GET operation，且 service 一致、本页在 `used_by` 中。
- `actions[].calls[]` 取代单个 `capability`：一次页面动作可以顺序调用多个 service/HTTP；每项写 `capability` + `operation` + `params`。
- `layout[]` 必填：元素 = `id` + `region` + `kind` + 绑定字段/动作/数据。kind 只有 `field/form/table/detail/button/filters/pagination/copy`；`region` 只有 `header/toolbar/body/aside/footer`。
- 硬校验：
  - 每个 `fields[]` 必须被至少一个元素放置；每个 action 必须被恰好一个 form/button/table 元素绑定；每个 data key 必须被至少一个 table/detail/pagination 消费。
  - `form.*` 参数必须由绑定 form 的 `fields` 覆盖；`row.*` 参数必须来自 table 行动作或 `source: row` 的 form。
  - table/detail 的列必须由对应 data 的 service 返回。
  - 本页 `used_by` 中的每个 GET operation 必须被某个 `data.operation` 绑定，每个非 GET operation 必须被某个 action call 绑定。
  - `on_error` 的错误码必须是该动作某次 call 的 operation 业务错误码。
- 删除 `transition_ui`：动作可用性已经由 `actions.available_when.transition/transitions/state_not/rules` 结构化表达，散文规则不再进入契约。

位置只约束到 **region + 元素顺序**。像素坐标仍属于实现；间距与颜色属于 `_meta/_styles.yaml` 的基础值与配方（ADR 0006）。把它们中的不可验证部分写进契约会制造假精度。

## 决策 3：场景拆为 http / pages 两类，场景是步骤序列

- `scenario.http` 与 `scenario.pages` 共享场景信封：`flow` + `actor` + `given` + `steps[]`。
- HTTP 步骤：`kind` + `operation` + `rules` + `when` + `then{response,db,events}`；
  页面步骤：`kind` + `page` + `action` + `rules` + `input` + `then{route,state,visible,hidden,db,events}`。
- `kind` 必须属于 `flow`，且步骤的 operation / page-action 必须属于该 kind；`rules` 必须是该 kind 的规则。场景不再是“游离的接口调用”，而是 flow 的可执行切片。
- 每一步的 `then.db` 是该步骤造成的差异；`given.db` + 全部步骤必须覆盖该场景所有步骤 service 链涉及的表，`then.db` 只能写该步骤 service 的写表。
- `then.unchanged: strict` 保持；页面断言只引用布局元素 ID、view_state key 和路由 ID，不写 CSS 选择器。
- `verified_by` 现在可以指向 `scenario.http.*` 或 `scenario.pages.*`；规则页测也能验证业务规则。
- `gen-scenarios` 生成两份清单：`apps/build/contracts/scenarios/http.yaml` 与 `pages.yaml`；旧 `manifest.yaml` 删除。

## 边界（明确不硬约束）

- 视觉质量、文案语气、像素级布局：不进入契约；契约只保证元素存在、位置区域、字段/动作/协议绑定。
- service 内部编排：仍只在 `cap.services` 的 steps；flow 只引用 operation 与规则，不复制 query/table 链。
- 业务语义的任意散文：`policy`/`invariant` 必须可被 rulesdsl 执行或在 `verified_by` 指向行为断言；不可执行的规则不进入契约。
- 读取类 `data` 与跳转类 action 不要求出现在 kind 中；kind 只覆盖有 HTTP operation 的业务操作，但 `used_by` 含页面的 operation 必须被 kind 覆盖。

## 后果

- 新增业务操作时必须同时给出 kind、UI 入口、HTTP operation 与规则归属；checker 会阻止“只写步骤不闭环”。
- 新增页面时必须给出元素布局与协议绑定；只写四态的页面不再合法。
- 新增场景时必须选择 http 或 pages，并按步骤绑定 kind；单接口场景仍合法（steps 长度为 1）。
- 验收执行由 `acceptance_http` 与 Playwright runner 消费生成清单；两者都不手写第二份场景。真实执行依赖 API 实现注入头与前端页面 testid。
- 现有 flow/page/scenario 已按新形状迁移；`make contract-check`、`make gen`、`make gen-check` 全部通过后，才允许进入实现层。
