# ADR 0014：flow 的 operation 命名、step 规则组装与 step 数据流

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。
>
> 2026-12-10 修订：`pipelines[].path` 改为 `{operation|pipeline}` 组合项，支持递归组合本流程/跨流程的整条 pipeline 与单个 operation；展开后按 operation 序列校验唯一性与覆盖率。

- 状态：已采纳；规则结构、step 字段与错误归属由 ADR 0015 修订
- 日期：2026-12-02
- 关联：`contracts/_meta/feature.flows.yaml`、`contracts/_meta/feature.pages.yaml`、`contracts/_meta/scenario.pages.yaml`、`contracts/features/**`、`docs/adr/0005-feature-contract-layers.md`

## 背景

ADR 0005 决策 2 删除了 `kinds[].rules`，改为从 steps 并集派生。实际使用暴露了四个问题：

1. **命名重载**：`kind` 同时表示 flow 业务单元、规则分类、service step 类型与 schema 节点类型；`journeys[].path` 又与 URL `path` 混用。
2. **规则只做了单向派生**：checker 只要求每条规则至少有一个实现在某个 operation 闭包内，无法发现“闭包内 service 实现了规则，但 operation 没有声明”的反向缺口。当前已存在两例：`verify_code` 未声明 `verification_target_normalization`，`bind_password` 未声明 `verification_auth_change`。
3. **step 没有数据流**：flow step 只有 protocols/rules，没有 input/output；operation.input/output 是对整个 service 闭包的扁平名字匹配，无法证明参数和返回值真的连成链。
4. **`policy_targets` 是第二层命名**：只有 checker 消费它，生成器不读 decision；逻辑目标名与真实实体字段之间多了一次映射。

## 决策

### 1. 命名

- 2026-12-02 后续修订：`business` 重命名为 `pipelines`（按正确英文拼写）；`journeys` → `pipelines`；`journeys[].path` 保持不变，元素是 operation 序列。
- `kinds` → `operations`；全限定 ID 为 `feature.flows.<flow>.operations.<operation>`。
- `pages.actions[].kind` 与 `scenario.pages.steps[].kind` → `operation`。
- `contractid.FlowKindID` / `SplitFlowKind` → `FlowOperationID` / `SplitFlowOperation`。

### 2. step 显式组装规则

- 每个 operation 的每个 step 必须有非空 `rules`；`rules` 是 `{ rule, implemented_by }` 的有序列表，列表顺序即该 step 内的执行顺序。
- `rules[].rule` 只能引用本 flow 的 rules；`rules[].implemented_by` 由 `gen-graph` 按 operation 闭包写回：backend step 写闭包 service，frontend step 为空。
- 每个 step 的 rules 必须被该 step 的实现载体覆盖：`layer=frontend` 是页面本地函数，`layer=backend` 是 operation 的 service 闭包。
- 所有 step 的 rules 并集必须等于 operation 后端闭包规则与页面 frontend 规则的并集，双向检查。
- 页面动作 rules/available_when.rules 必须属于该并集；闭包内 service 实现的规则必须出现在某个 step.rules 中。
- backend `implemented_by` 是 operation 闭包内声明该规则的一个 service ID，可省略，由 `gen-graph` 写回；frontend rule 禁止 `implemented_by`，本地函数名由 operation 名 + step 名派生。
- 不新增显式 `order` 字段：step 列表顺序与 step 内 rules 列表顺序已经表达执行顺序。

### 3. step 数据流

- 每个 step 必须声明 `input` 与 `output`（可为空）。
- `step.input.value` 只能是 `operation.input.<path>` 或前序 `step.<id>.<path>`；每个 step output 必须被后续 step input 或 `operation.output.value` 消费；每个 operation.input 必须被至少一个 step input 消费。
- `operation.output` 除 `err` 外必须有 `value`；`err` 只能出现一次、type 必须 `error`、无 value。
- 带 protocol 的 step：input 必须覆盖目标 service 必填参数；service 的 `input` 对象参数由同名 step input 组装，required 属性必须齐全；output 必须是目标 returns 子集，type 同族兼容，required 一致；每步至多一个 protocol。
- `layer=frontend` 的 step id 用 camelCase 本地函数名，必须非空 rules，不得带 protocol；`layer=backend` 用 snake_case。本地逻辑 + 远程访问拆为两个 step。

### 4. policy decision 直接表达目标

- 删除顶层 `policy_targets` 与 `decision.target`。
- `effect=call` 用 `service`；`record/create/revoke/forbid` 用 `entity`；`set/normalize` 用 `field`，可用 `also` 列出同一逻辑字段对应的其他实体字段。
- 删除 `policy-target` 规则；`policy-decision` 直接校验 service/entity/field 是否存在，并拒绝 effect 不该带的字段。

### 5. 规则目标闭包

- `policy.decision` 的 `call` service、`entity`、`field` 所属实体，以及 `constraint.entity`，必须属于引用该规则的 operation 的 service/实体闭包；规则目标不再只校验“存在”。
- `flow-rule-target` 是新的硬规则 ID。

## 后果

- 两条现有规则缺口被 checker 强制暴露并修复；16 个原本没有业务规则的 query/operation 补上了可执行的 invariant。
- flow 契约从“协议清单”变成“operation 的 step 数据流图 + 每步规则载体”；新增 operation 必须同时给出 input/output/每步 rules。
- `gen-graph` 新增写回 `operations[].steps[].rules[].implemented_by` 的行级 writer。
- `flow-closure`（已删除）曾输出 `pipelines`/`operations`，规则按 step 并集输出。
- 文档与测试同步更新；历史 ADR 0002/0005 不重写，仅在 0005 状态行标注本次修订。

## 否决

- 保留 operation 级 rules：step 才是执行载体，operation 级列表会与 step 形成两份顺序和两份归属。
- 允许空 rules：简单 query 也必须映射到至少一条可执行规则，否则契约无法表达该操作的行为边界。
- 保留只从 steps 派生规则：无法检查反向缺口。
- 保留 `policy_targets`：多一层命名，且没有生成器消费。
- 新增显式 `order` 字段：列表顺序已是序号，再加数字会产生第二个真相源。
- 允许 frontend step 带 protocol：同一 operation 会同时落在前端和后端 step，闭包与规则归属重复。
