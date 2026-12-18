# ADR 0015：flow 的 params/returns、step errors 与软规则索引

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：已采纳
- 日期：2026-12-02
- 修订：`docs/adr/0014-flow-operation-rules.md` 的规则结构与 step 字段；`docs/adr/0005-feature-contract-layers.md` 的 `input/output` 命名
- 关联：`contracts/_meta/feature.flows.yaml`、`contracts/_meta/platform.errors.yaml`、`contracts/features/flows/**`、`scripts/cmd/internal/check/flows.go`、`scripts/cmd/internal/graph/anchors.go`

## 背景

ADR 0014 把规则做成 `kind/constraint/invariant/policy` 的结构化 DSL，并配套 `rulesdsl` 与 `-tags rules` 行为测试。实际使用暴露了三个问题：

1. **DSL 是伪可执行**：`assert`/`decision.when` 只做语法解析，没有和 Go/Vue 实现建立执行关系；行为测试是手写注册表，不是生成或运行时校验。
2. **规则语义与 flow 结构耦合**：`layers`、`errors`、`entity/field/op/value`、`decision` 让规则成为第二份实现描述，和 `cap.services` steps、scenario 三层重复。
3. **错误没有归属**：`cap.services` 能递归算出错误闭包，但 flow 无法表达“哪个业务步骤返回哪个错误”，页面 `on_error` 也缺少 operation 级错误清单。

## 决策

### 1. operation 的 params/returns

- `operations[].input/output` 重命名为 `params/returns`，与 `cap.services` 对齐。
- 两者允许空列表，不再要求 `min_items: 1`。
- `step.input.value` / `returns.value` 采用 services 语法：`params.<path>` 或 `step.<id>.output.<output>.<path>`，支持 `[index]`。
- `returns.err` 固定 `value: "*"`，只能出现一次。

### 2. step 用 kind 区分执行侧

- `steps[].layer` 重命名为 `kind`，值仍是 `frontend/backend`。
- `frontend` step id 用 camelCase，禁止 protocol；`backend` step id 用 snake_case，每步至多一个 protocol。
- 字段顺序固定为 `id, summary, kind, input, output, errors, rules, protocols`。

### 3. step.errors 与 error.used_by

- 每个 step 显式声明 `errors: [{ error, source }]`：source 是 protocol、implemented_by service 或 `feature.flows.*.rules.*` ref。
- backend step 必须覆盖每个 carrier 的递归 service 错误闭包；frontend step 的错误必须属于 operation 闭包，source 必须是本步声明的本地函数。
- operation 内所有 step.errors 的并集必须等于 operation 闭包内 service 错误闭包。
- `platform.errors.errors[].used_by` 由 `gen-graph` 写回，列出返回该错误的 flow step，并与 step.errors 双向精确比对（0024 起改为 HTTP operation，见 ADR 0024）。

### 4. operation.implemented_by

- `operations[].implemented_by` 由 `gen-graph` 写回，等于通过 `steps[].protocols` 实现该 operation 的 `feature.pages` 集合。
- 每个 operation 至少有一个页面入口；`implemented_by` 为空时补页面或扩展现有页面。

### 5. step.rules 的实现载体

- backend step 的每条 rule：`implemented_by` 是 operation 闭包内声明该规则的一个 service，可省略，由 `gen-graph` 写回。
- frontend step 的每条 rule：禁止 `implemented_by`，本地函数名由 operation 名 + step 名派生。
- 页面动作 `rules` 必须属于 operation 的 frontend step；`available_when.rules` 只需属于 operation 的 step.rules 并集。

### 6. 规则退化为软约束索引

- `rules[]` 只保留 `id/summary/used_by`。
- 删除 `kind/layers/errors/entity/field/op/value/assert/decision/verified_by`。
- `summary` 是面向人和 AI 的业务语义摘要，不参与结构校验；不再使用 `rulesdsl`。
- `used_by` 由 `gen-graph` 写回，等于引用该规则的 operation 集合。
- 硬约束保留在：`cap.services` steps、`step.errors`、scenario 三层与 HTTP/query 契约。

## 后果

- 删除 `scripts/cmd/internal/rulesdsl`、`-tags rules` 行为测试与 `flow-rule-structure/value/dsl/verified/target`、`policy-decision` checker 规则。
- `gen-graph` 新增三类反向索引：flow rule.used_by、operation.implemented_by、error.used_by。
- `flow-closure`（已删除）的 Rule 输出曾改为 `id/summary/used_by`。
- `gen-rule-tests` 不再统计 flow rule 的 kind/verified；软规则不参与零覆盖门禁。
- `feature.pages` / `scenario.protocols.http` 的规则校验从 `layers` 改为 step kind。

## 否决

- 继续保留 DSL 并假装可执行：没有真实执行器，维护成本高于收益。
- operation 级扁平错误列表：丢失“哪一步返回”的确定性。
- 强制所有 operation 至少有一个页面：会让 attachment 这类 API-only 流程被迫发明 UI。
