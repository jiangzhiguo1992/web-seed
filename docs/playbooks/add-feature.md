---
name: add-feature
description: 新增或修改用户功能（路由 / 页面 / 业务 kind / 验收场景）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/features/**` 的页面、flow、规则与验收场景。
> 不适用：只改实现、只改平台约定（分别见 `contract-change.md` 与对应组 README）。

## 0. 硬前提

1. **先读** `contracts/features/README.md`、`_meta/feature.pages.yaml`、`_meta/feature.flows.yaml`、`_meta/scenario.http.yaml`、`_meta/scenario.pages.yaml`、`contracts/features/routes.yaml`。
2. **一个业务主体一个 flow**：`features/flows/<feature>.yaml` 承载 journey、kinds 与规则；规则不再单独建 `features/rules/`。
3. **一个 PR 闭环**：契约 + 生成物 + 实现 + 测试；禁止先合契约后补实现。
4. **一次最多改 5 个契约文件**；超过先拆功能。

## 1. 定位功能

```bash
grep -n "<关键词>" contracts/features/flows/*.yaml contracts/features/pages/*.yaml contracts/features/routes.yaml
```

先回答：

- 业务 kind 是什么？它在 journey 的哪个位置？
- 每个 kind 由哪些页面动作触发？对应哪个 HTTP operation？
- 页面元素如何布局？哪些字段进表格/详情/表单？
- 哪些场景覆盖这些 kind 与规则？

## 2. 改契约

| 要改什么 | 改哪里 |
|---|---|
| 入口/菜单/布局 | `features/routes.yaml` |
| 页面数据源/元素布局/动作调用/字段/四态 | `features/pages/<page>.yaml` |
| 业务 kind 闭环/规则 | `features/flows/<feature>.yaml` |
| HTTP 验收 | `features/scenarios/http/<file>.yaml` |
| 页面验收 | `features/scenarios/pages/<file>.yaml` |

### 2.1 flow 结构

```yaml
id: feature.flows.<feature>
summary: "..."
owner_module: <module>
schema_version: 1
stability: draft
do_not: ["..."]
journey: [ <kind>, <kind>, ... ]   # 必须恰好覆盖 kinds 一次
kinds:
  - id: <kind>
    summary: "..."
    ui:                            # 可选；一个 kind 可有多个页面入口
      - { page: feature.pages.<page>, action: <page action> }
    api: [ cap.protocols.http.<...> ]   # 必填；有 ui 时必须等于全部 calls.operation
    rules: [ feature.flows.<feature>.<rule> ]   # 可选
rules:
  - id: feature.flows.<feature>.<rule>
    kind: constraint|invariant|policy
    verified_by: [ scenario.http.<file>.<name> ]   # policy/invariant 必填；或测试文件
    decision: [...]                                 # policy 必填
```

- `journey` 必须恰好覆盖全部 kind 一次；kind id 在本流程内唯一。
- 每个 kind 必须有非空 `api`；`ui` 可选。有 `ui` 时，`api` 必须等于全部 UI 动作 `calls[].operation` 的集合。
- 同一页面动作只能归属一个 kind；所有带 `calls` 的页面动作必须被某个 kind 认领；所有 `used_by` 含页面的 HTTP operation 必须至少出现在一个 kind 的 `api` 中。
- 每条规则必须被至少一个 kind 引用。
- `cap.services` 仍在 step 的 `rules` 里引用 `feature.flows.<feature>.<rule>`；`implemented_by` 由 `make gen-graph` 写回。
- `policy` / `invariant` 必须有 `verified_by`：指向一个 `scenario.http.*` / `scenario.pages.*` 的步骤 `rules`，或一个 `scripts/cmd/internal/check/*_test.go`（`policy` 必须作为 `policyExpectations` 的键，`invariant` 必须作为 `invariantAssertions` 的键；其他 checker 测试可用 `mustContainRule` / `[rule-id]`）。
- `policy.decision` 每项是 `when`（rulesdsl）+ `effect`；`deny` 必须有 `error`，`call` 的 `target` 必须是存在的 `cap.services.*`，`set`/`normalize`/`record`/`create`/`revoke`/`forbid` 必须有 `target`。
- 非 `call` 的 `decision.target` 必须先在 `policy_targets` 注册；注册项必须指向真实存在的 `data.entities.*` / 字段。

### 2.2 page 结构

- `data[].capability` + `data[].operation`：每个查询数据源必须绑定 HTTP operation；service 必须一致且本页在 `used_by` 中。
- `actions[].calls[]`：一次动作可顺序调用多个 service/HTTP；每项写 `capability` + `operation` + `params`。
- `layout[]`：元素 = `id` + `region` + `kind` + 绑定字段/动作/数据；`kind` 只允许 `field/form/table/detail/button/filters/pagination/copy`。
- 每个 `fields[]` 必须被至少一个元素放置；每个 action 必须被恰好一个 form/button/table 绑定；每个 data key 必须被至少一个 table/detail/pagination 消费。
- `form.*` 参数必须由绑定 form 的 `fields` 覆盖；`row.*` 参数必须来自 table 行动作或 `source: row` 的 form。
- table/detail 的列必须由对应 data 的 service 返回。
- 本页 `used_by` 中的每个 GET operation 必须被某个 `data.operation` 绑定，每个非 GET operation 必须被某个 action call 绑定。
- `on_error` 的错误码必须是该动作某次 call 的 operation 业务错误码；`invalidates` 只引用本页 `data` key。
- 四态 `loading/empty 或 idle/error/forbidden` 缺一不可；`view_states.*.action` 必须是本页动作。
- `from` 只允许 `query` / `route.params` / `form` / `row` / `device` / `user` / `page` / `auth` 前缀。
- 页面不定义像素位置与样式；位置只到 `region + 元素顺序`。

### 2.3 scenario 结构

HTTP 与页面场景都是步骤序列，共享 `flow/actor/given/steps`：

```yaml
scenarios:
  - name: <name>
    summary: "..."
    flow: feature.flows.<feature>
    actor: { anonymous: false, permissions: [ ... ] }
    given: { clock: "...", id_seq: [ ... ], db: { data.tables.<t>: [ ... ] } }
    steps:
      - id: <step>
        kind: <flow kind>
        operation: cap.protocols.http.<...>    # HTTP 场景
        # page: feature.pages.<page>           # 页面场景二选一
        # action: <page action>
        rules: [ feature.flows.<feature>.<rule> ]
        # when/input ...
        then: { ... , db: { added/changed/removed/unchanged: strict } }
```

- 每个步骤的 `kind` 必须属于 `flow`；HTTP 步骤的 operation 必须是该 kind 的 `api`；页面步骤的 page/action 必须是该 kind 的 UI 入口。
- 步骤 `rules` 必须属于该 kind。
- `given.db` + 全部步骤必须覆盖流程链上的表；每一步 `then.db` 只能写该步骤 service 的写表。
- 页面步骤的 `input` key 必须是本页字段；`then.route` / `then.state` / `visible` / `hidden` 必须来自本页契约。

## 3. 校验

```bash
make contract-check
make gen-graph
make contract-check
```

`contract-check` 会校验：flow journey/kind/api/ui 闭合、规则归属、页面布局/协议绑定、动作错误码、场景 kind/operation/page 绑定、持久化表覆盖、features 数据边界。

## 4. 生成

```bash
make gen
make gen-rule-tests
make gen-check
```

新增/删除规则后运行 `make gen-rule-ids`。

## 5. 实现

- 页面/路由仍由 `features/**` 描述，但前端代码生成属 P2；当前只校验契约，不生成 `apps/` 代码。
- 页面只能通过生成的 API client 调用 `calls[].capability`；禁止直接写 URL 或引用 `data.*`。
- 错误码、字段、枚举、权限必须来自契约；不要自造字符串。
- 四态与动作 pending/error/invalidates 按 `features/pages` 实现。
- 页面场景由 Playwright runner 执行；元素定位使用契约 `layout[].id`，实现侧映射为稳定 `data-testid`，禁止在契约里写 CSS 选择器。
- 实现完成后按 `acceptance-http` / `acceptance-pages` 运行：`make test-acceptance`（需 `ACCEPTANCE_*`）与 `make test-e2e`（需 `E2E_PAGES_READY=1` + `ACCEPTANCE_DATABASE_URL`）。

## 6. 完成定义（DoD）

- [ ] `make contract-check` 通过
- [ ] `make gen` 幂等，`make gen-check` 通过
- [ ] `make test-tools`、`make test-rules` 通过
- [ ] 每个 flow 的每条规则都被 kind 引用
- [ ] 每个带 `calls` 的页面动作都被 flow kind 认领
- [ ] 每个页面的 layout 完整，字段/动作/数据都被绑定
- [ ] 每个新增页面至少有 HTTP 或页面场景覆盖
- [ ] `make gen-flow-closure-check` 通过；新增 kind 的调用闭包已更新
- [ ] 能执行时，`make test-acceptance` / `make test-e2e` 通过；不能执行时已在 PR 说明原因
- [ ] `contracts/index.yaml` 已同步新增/删除文件
- [ ] 没有在 `features/pages` / `features/flows` 引用 `data.tables` / `data.queries` / `data.storage`
