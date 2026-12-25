# 能力契约（biz）

> 本组回答四件事：模块能提供哪些**可调用单元**（services）、实体状态如何随时间变化（lifecycles）、
> 哪些**异步事实与任务**存在（queues / crons）、这些能力如何通过协议暴露（protocols）。
> 业务规则在 `view/flows`，持久化形状在 `data`，入口限流与审计在 `plug/access.yaml`。

**本文件只写**组级心智模型、放错层的判据、以及无法机器校验的组级约束。

字段形状归 `contracts/_meta/biz.*.yaml`，全局元规则归 `contracts/README.md`，操作步骤归 `docs/playbooks/contract-change.md`，实例清单与 enforcement 归 `contracts/index.yaml`，进度归 `docs/guides/architecture.md` §0。

**标记约定**：`[强制: <rule-id>]` 表示由 `contract-check` 或生成器强制；`[评审]` 表示无机器校验、靠 review。

**准入测试**：新增一个实例文件时，这段内容需要改吗？会变（文件清单、实例状态、某类型的字段）→ 不写进本文件；只有新增契约类型或调整分层才变 → 属于本文件。

---

## 1. 定位与边界

业务契约的依赖只有一条单向链（`plug` 是横切约束，只被引用，不反向依赖）：

```
view ──> biz ──> data
```

- **对上游**：`view` 通过 service ID 使用能力（`biz`），通过 `available_when` 引用状态机动作；页面不描述实现。
- **对下游**：service 的 `kind: query` step 落到 `data.queries`；写表由 query 反推，service 不单独声明。
- **不属于本组**：业务规则 → `view/flows`；表 / 索引 / 查询形状 → `data`；入口限流 / 审计 → `plug/access.yaml`（入口权限 → `biz.routes.http` 的 route_policy.permissions 与 `plug.rbac.requirements`）；HTTP 信封 / 状态码 / header → `plug/protocol/http/*.yaml`。

---

## 2. 目录与单元

| 目录 | 回答的问题 | 实例粒度 | 不是 |
|---|---|---|---|
| `services/<module>.yaml` | 本模块能提供哪些可调用单元、如何编排 | 一文件 = 一个 Go interface（`<Owner><File>Service`，owner 与 file 同名时折叠） | 不是 controller，也不是 endpoint 清单 |
| `lifecycles/<dimension>.yaml` | 一个状态机如何创建、流转、销毁 | 一文件 = 一个状态机，可覆盖多个 `{entity, field}` | 不是 UI 状态 |
| `queues.yaml` | 有哪些消息队列：事件广播与命令投递、谁发布、谁消费 | 一文件 = 全部 queue | 不是页面内 topic |
| `crons.yaml` | 有哪些周期任务 | 一文件 = 全部 cron | 不是同步 service |
| `protocols/http/<module>.yaml` | 本模块通过入站 HTTP 暴露的能力 | 一文件 = 一个模块的一种 HTTP 暴露 | 不是业务契约 |
| `protocols/external/<file>.yaml` | 外部微服务 RPC / 三方云服务 API 的调用协议与对接方式 | 一文件 = 一个外部协议提供商或服务集 | 不是本项目实现的入口，不进 `biz.routes` 与 client/module 协议清单 |
| `routes.yaml` | 按 protocol 汇聚全部入口路由策略；当前 `http` 含 client/version/业务路径、认证、权限与 deprecated | 一文件 = 全部 protocol 路由 | 不写请求/响应形状 |

文件级 ID：`biz.services.<file>` / `biz.lifecycles.<file>` / `biz.queues` / `biz.crons` / `biz.routes` / `biz.protocols.http.<file>` / `biz.protocols.external.<file>`。

异步项 ID：`biz.queues.queues.<queue>`、`biz.queues.queues.<queue>.consumers.<id>`、`biz.crons.crons.<id>`。
当前只有 `http` 定义了契约类型；`socket` / `websocket` / `rpc` / `graphql` 目录为占位，尚无 `_meta` 模板与文件 ID。

- `biz.services` / `biz.lifecycles` 文件头必须写 `owner_module`；两个异步单文件契约不写 `owner_module`；`biz.protocols.http.*` 同时写 `owner_module` 与 `owner_client`，`owner_client` 是文件唯一归属。`biz.protocols.external.*` 是出站协议，只写 `owner_module`，不写 `owner_client`、不进入 client/module 协议清单与 `biz.routes`。
- `services` / `lifecycles` / 入站 `protocols/http` 必须登记到 `plug.registry.modules.<module>` 的对应列表；`module-inventory` 双向校验，悬空或遗漏都会失败。入站 `biz.protocols.http.*` 还必须按 `owner_client` 登记到 `plug.registry.clients.<client>.protocols`，由 `client-inventory` 校验。`biz.protocols.external.*` 独立于 registry（`protocols/external` 扫描跳过），只作为 service step 的外部调用目标。
- `owner_module` 与 `owner_client` 都必须指向 `plug.registry` 中已登记的模块 / client；`owner-client` 规则阻止悬空。
项 ID：service 按 `name` 派生，lifecycle 动作按 `create` / `destroy` / `transitions.<name>` 派生，queue / cron 显式写 `id`。

**实例清单以 `contracts/index.yaml` 为准**：本文件不列举实例文件，也不因新增 service / 状态机而修改。

---

## 3. 关系

### 3.1 组内方向

```
view.pages ──biz──> services
view.pages ──available_when──> lifecycles
routes ──双向对账 client/version/业务路径+method──> protocols（认证方式/鉴权/弃用）
protocols ──service──> services
services ──kind: query──> data.queries
services ──kind: service──> services（public 可跨包，internal 仅同包，protocol 禁止被 service 调用）
services ──step.rules / step.errors──> view.rules / plug.errors
services ──lifecycles（action / gate）──> lifecycles
services ──kind: queue──> queues
lifecycles ──implemented_by（生成）──> services
queues / crons ──service──> services
```

| 边 | 写在哪 | 字段 |
|---|---|---|
| routes.http ↔ protocol | `biz.routes.http` 与全部 `biz.protocols.http.paths` 的 client/version/业务路径/method 精确一致 | `auth` / `deprecated` / `request.headers.Authorization`（route_policy.permissions 由 plug.rbac.requirements.protocols 双向对账；deprecated 与 operation 的有效弃用状态双向一致） |
| protocol → service | `protocols/http/**` 的 operation | `service` |
| service step → external protocol | `biz.protocols.external.<file>.operations.<id>` | `kind: protocol` + `protocol` |
| service → query | `services/**` 的 step | `kind: query` + `query` |
| service → service | `services/**` 的 step | `kind: service` + `service` |
| service → rule | `services/**` 的 step | `rules[]`（`list<string>`，`biz.services.<file>.rules.<id>`，仅当前 step 自身规则；`used_by` 生成） |
| service → error | `services/**` 的 step | `errors[].error` + `errors[].source`（任意 kind） |
| service → lifecycle | `services/**` 的 step | `lifecycles[]` 里的 lifecycle ID 字符串 |
| service → queues | `services/**` 的 step | `kind: queue` + 单值 `queue` |
| lifecycle → service | `lifecycles/**` 的 create/destroy/transitions/gates | `implemented_by`（生成） |
| queues / crons → service | `queues.yaml` consumers、`crons.yaml` | `service` |
| view → service | `view/**` | `biz` |
| view → lifecycle | `view/**` 的页面动作 | `available_when.transition(s)` |

### 3.2 禁止边

- protocol 直接引用 `data.queries` / `view.flows`：对外入口只能是 service。
- `kind: query` 引用其他模块的 query；跨模块必须走 `kind: service`。`[强制: service-query-module]`
- service 调用图成环。`[强制: service-cycle]`
- `kind=protocol` 的 service 被 `kind=service`、queue/cron handler 或 `plug.inits` 调用；protocol operation 绑定非 `kind=protocol` 的 service；`kind=internal` 被跨文件 service 调用；queue/cron handler 或 `plug.inits` 调用非 `kind=public` 的 service。`[强制: service-kind]`
- 异步 handler 再被 HTTP 绑定。`[强制: async-service]`
- lifecycle 动作锚不到 service step，或 step 不回引该动作。`[强制: lifecycle-anchors]`
- 在 biz 声明业务规则或持久化形状；两层已分别归 `view/flows` 与 `data`。

### 3.3 跨组引用

| 能力层需要 | 来自 | 绑定方式 |
|---|---|---|
| 入口限流 / 审计（权限在 `biz.routes.http` 的 route_policy.permissions + `plug.rbac.requirements`） | `plug/access.yaml` | `audits.backend` 以 `protocol` 绑定具体 HTTP operation、由 `audits` HTTP 中间件统一成功/失败审计并投递 `auditEvent`，落 `data.storage.tables.postgres.webseed.audit_backend_log`；`audits.frontend` 以 topic 与具体到 step 的页面 action 绑定并落 `data.storage.tables.postgres.webseed.audit_frontend_log`；审计项显式声明 `table`（`data.storage.tables.<engine>.<database>.<table>` 全路径引用）与所引用的 `records.fields` 规则项 `record`；`limits[]` 用具体 HTTP operation ID 的 `protocols` 数组共享限流规则/计数/`window_seconds`；`auths.http[]`（`auths` 显式声明 `http` 字段，值必须匹配 `biz.protocols.http.` 前缀的具体 operation pattern）声明需用户认证的具体 HTTP operation 并与 `biz.routes.http` 的 `auth=Bearer` 双向对账；service 不承担审计/限流 |
| HTTP 信封、状态码、平台 header 与组件 | `plug/protocol/http/*.yaml` | 生成器注入；protocol 文件不写私有约定 |
| 错误码 | `plug/errors/*.yaml` | service step `errors`；protocol 只投影，不维护文案 |
| 实体字段校验 | `data/entities/*.yaml` | step `validations[]`；`used_by` 由 `gen-graph` 反推 |
| 客户端包含哪些 HTTP 文件 | `plug.registry.clients.<client>.protocols.http` | 按 `owner_client` 登记；client-inventory 双向对账 |

---

## 4. 类型级判据

### 4.1 services：先决定「要不要成为一步」

- 一个 service 只有一个实现入口，控制流由 `steps` + `goto` 显式表达；没有隐式顺序。`[强制: service-goto]`
- step 七类怎么选：

| 想做的事 | `kind` | 边界 |
|---|---|---|
| 读写数据 | `query` | 只能调用同 `owner_module` 的 query；跨模块走 `service` |
| 复用另一个可调用单元 | `service` | 不要内联调用；目标只能是 `kind=public` 或同一文件（同一包）的 `kind=internal`，`kind=protocol` 不可调用 |
| 外部三方协议交互 | `protocol` | `biz.protocols.external.*`（目录 `protocols/external/`）：定义外部微服务 RPC / 三方 API 的协议与对接方式，并在 service step 中通过 `kind: protocol` 引用 `operations.<id>`；如华为云短信 `biz.protocols.external.huawei_sms` |
| 发布消息队列 | `queue` | 单值 `queue`；不夹带其他副作用；`output` 必须为空 |
| 周期任务启动 | `cron_start` | 外部启动步骤；必须写 `cron` 引用，`input/output/errors` 必须为空；不得位于 handler service |
| 周期任务停止 | `cron_stop` | 外部停止步骤；必须写 `cron` 引用，`input/output/errors` 必须为空；不得位于 handler service |
| 判断、计算、组装 | `logic` | 不直接调 query/service，也不发消息 |
| 条件分支 | `when` | 不用 logic 模拟跳转 |

- 数据链是硬约束：`input` 只能引用 `params.*` 或前序 `step.*`；显式 `output` 必须被后续消费；分支汇聚要求前序生产者在所有路径上都已执行，或构成完备互斥切面。`[强制: service-input-format]` `[强制: service-input-order]` `[强制: service-chain]` `[强制: service-merge]`
- 无匹配分支的 `when` 走该步骤自身的 `goto` 作为默认分支；`kind=when` 必须有非空 `when`；每个分支为 `{inputs: list<string>, description, goto}`，`inputs` 是输入名列表（可同时判断多个输入值），`description` 是软约束业务描述。`[强制: service-when-shape]`
- 每个 step 都必须写 `rules`（可为空）；`validations`、`lifecycles`、`permissions`、`rules` 是任意 kind 都可携带的载体字段，只有 `rules` 必填。`permissions` 声明后必须与 `plug.rbac.requirements.services` 对应 step 完全一致。`[强制: service-step-fields]` `[强制: permission-requirement-sync]`
- `async` 可选；不写或 `open: false` 表示同步。`async.wait` 必填、默认 `true`，表示同步流程是否等待当前异步返回；`wait=false` 时 `async.goto` 必填，`wait=true` 时可省略（等待完成后按步骤自身 `steps.goto` 继续）。`async.goto` 只能与 `open: true` 同用，且指向本 service 更靠后的 step。`wait=false` 时该 step 的输出只能由 `async.goto` 完成分支可达的消费者读取，普通 `steps.goto`/when 分支和 `returns` 不得读取；`wait=true` 时等待完成后可按普通分支消费。事务分析同样按 `wait` 区分：`wait=false` 时 `steps.goto` 与 `async.goto` 是两条独立分支并分别校验事务闭合；`wait=true` 且省略 `async.goto` 时不产生独立的异步出口分支，声明 `async.goto` 时同时分析该显式分支。`[强制: service-async]`
  `async.wait` 示例（只列步骤片段，其他必填字段和规则定义按完整 service 补齐）：

  ```yaml
  steps:
    # wait=true（默认）：等待异步返回，async.goto 可省略，等待完成后继续走该步的 goto
    - id: awaitRefresh
      kind: logic
      summary: "发起并等待缓存刷新"
      input: []
      output: []
      errors: []
      rules: [ biz.services.account.rules.awaitRefresh ]
      async: { open: true, wait: true }
      goto: $end

    # wait=false：同步 goto 分支立即继续；async.goto 必填，异步输出只能在该完成分支消费
    - id: warmUp
      kind: logic
      summary: "发起异步预热"
      input: []
      output:
        - { id: result, type: _types.basics.string, nullable: false }
      errors: []
      rules: [ biz.services.account.rules.warmUp ]
      async: { open: true, wait: false, goto: afterWarmUp }
      goto: $end
    - id: afterWarmUp
      kind: logic
      summary: "消费预热结果"
      input:
        - { id: result, value: step.warmUp.output.result, description: "预热结果" }
      output: []
      errors: []
      rules: [ biz.services.account.rules.afterWarmUp ]
      goto: $end
  ```

- `logic` 声明 `errors` 时必须绑定非空 `rules`；纯变换可写空。`[强制: service-step-shape]`
- `services[].kind` 是三选一作用域：`protocol` 专供 protocol 绑定调用（当前即 HTTP operation 的目标，且与 HTTP 文件同 `owner_module`、未被异步任务引用）；`public` 可被除 protocol 外的调用方（service step、queue consumer、cron handler、`plug.inits`）调用；`internal` 只能被同一份 `biz.services.<file>` 内的 `kind=service` 调用。`[强制: service-kind]`
- `services[].id` 首字母按 `kind` 区分：`internal` 必须小写，`protocol`/`public` 必须大写。每个 `params[]` 必须同时声明 `description` 与 `validation`（参数校验逻辑的自然语言描述，不是表达式或伪代码；`protocol` service 的校验必须为非空、非占位的实际逻辑）。`[强制: service-kind]` `[强制: service-param-validation]`
- `kind: query` 的 `query` 是 `{ref, tx}`：`ref` 是 `data.queries.*` 引用，`tx` 必填且取 `read | write | read_shared | write_exclusive | close | none`。`read`/`read_shared` 开启只读事务（后者对读取数据加共享读锁），`write`/`write_exclusive` 开启读写事务（后者对读取/写入数据加排他写锁）；无活动事务时开启，活动事务遇到同类型 `tx` 继承而不重开，遇到不同类型即嵌套/切换错误；`close` 关闭活动事务，没有活动事务时关闭报错；`none` 不开启也不关闭事务（单条 query 原子执行，已有活动事务时继承并加入链）。只读事务内禁止直接或间接触发写 query。每层从空事务开始的完整调用链结束时必须已关闭事务；`mount.transactions` 由该分析生成并双向对账。`kind: query` 只能调用同 `owner_module` 的 query，写表只能写本文件 `owner_module` 的表。`[强制: service-transaction]` `[强制: service-mount]` `[强制: service-query-module]` `[强制: service-owner-write]`
- 每个文件顶部 `mount` 由 `gen-graph` 写回：`handlers`/`publics`/`internals` 精确等于本文件三种 `kind` 的 services，`crons`/`queues` 精确等于本文件步骤引用的 ID，`transactions` 精确等于分析得到的全部事务链（每条链按执行顺序列出从开启到关闭的全部 query step）。`[强制: service-mount]`
- 能力必须有消费者：`service.used_by` 不得为空。`[强制: service-used-by]`

### 4.2 lifecycles：一个状态机，不是一组零散状态

- 状态机属于能力层（`biz.lifecycles`），业务规则属于 `view/flows`；view 下不再建状态机。
- 一文件 = 一个状态机；`subjects[]` 可列出共享同一状态机的多个 `{entity, field}`，必须同枚举、同 `owner_module`；同一 `(entity, field)` 只能被一份契约声明。`[强制: lifecycle-subject]` `[强制: lifecycle-dimension]`
- `biz.services` 顶层 `rules` 与 `view.flows.rules` 分别承载后端与前端规则，命名空间分别为 `biz.services.<file>.rules.<id>` / `view.flows.<file>.rules.<id>`；各自 `used_by` 只包含本命名空间引用方。`biz.services.schemas` 不再声明 `validation`；`when` 分支用 `{inputs,description,goto}` 软约束描述；所有 step 的 `rules` 必填且非空（min_items=1），无论 kind。`[强制: service-rule-ref]` `[强制: service-rule-anchor]`
- `biz.lifecycles` 只能用 `enum` 表达状态枚举。`data.entities.fields` 中的 `data.enums.*` 可以是状态枚举，也可以是类型枚举；状态枚举字段的 type 指向该生命周期枚举。`states.values` 与 `subjects` 由 gen-graph 从 `data.enums` / `data.entities` 中 type 等于该枚举的字段生成并与源双向对账，`states.values` 必须精确等于枚举按 `values[].code` 升序的取值列表。`[强制: lifecycle-generated]`
- 所有状态必须从 `initial` 可达；`final` 必填（没有终态写 `[]`）；`destroy` 可从任意非终态销毁。`[强制: lifecycle-structure]` `[强制: lifecycle-exhaustive]`
- 幂等转换用 `from` 自环表达，不单独维护幂等列表。
- 跨维度前置写 `requires`（目标 lifecycle + subject + 状态集合 + 解释规则 + `on_violation`），subject 必须是被引用 lifecycle 的已声明 `(entity, field)`；列表内 AND，requires 图不得有环；实现该动作的 service 必须自行校验。`[强制: lifecycle-requires]`
- 声明了动作就必须有实现：`create/destroy/transitions[].implemented_by` 不得为空，由 `step.lifecycles` 反推写入。`states.values`、`subjects` 由 gen-graph 从 `data.enums`、`data.entities` 生成并双向对账；`requires[]` 为 `{lifecycle, description, subject, states, on_violation}`，`subject` 是目标 lifecycle `subjects[].id` 的 `list<string>`，不含 `rules`。`[强制: lifecycle-anchors]` `[强制: lifecycle-generated]` `[强制: lifecycle-requires]`
- 前置检查由必填的 `gates[]` 声明：`id` 后紧跟必填的 `description` 说明检查意图；`values` 是该检查允许的条件值，与 create/destroy/transitions 无关，step 可单独引用 gate 或与任意动作并存；`implemented_by` 由 `step.lifecycles` 中以 `.gates.` 结尾的引用反推；未被引用的 gate 不创建。`[强制: lifecycle-gates]` `[强制: lifecycle-anchors]`
- 每个 step 的 `errors` 必须覆盖 query、子 service、lifecycle requires、validation、queue 全部消费者的错误闭包、cron handler 的错误闭包与 external protocol operation 的 `plug_error` 带来的全部错误，`source` 指向直接来源；这些派生错误由 `gen-graph` 自动补齐，业务自生错误才写 `self`。`rules` 是 `list<string>`，只引用 `biz.services.<file>.rules.<id>` 中当前 step 自身的规则，不再带入子 service/lifecycle 的规则闭包；规则 `used_by` 由 gen-graph 双向对账。`[强制: service-errors]` `[强制: service-rule-ref]` `[强制: service-rule-anchor]`
- 调用 query 时，只要该 query 的任一 `kind!=read` 表项写入了受生命周期管理的列，调用步骤就必须在 `lifecycles` 中声明该列所属生命周期的正确载体：`create` 对应 `.create`，`delete` 对应 `.destroy`，`update` 至少对应一条 `.transitions.*` 或 `.gates.*`；混合写入多个生命周期时逐一满足。`[强制: service-query-lifecycle]`

### 4.3 queues / crons：两种触发源，不要混用

两个契约都是单文件，分别登记全部队列与 cron，不按模块拆分，也不写 `owner_module`。

| 触发源 | 文件 | 语义 | 消费者 | 选择判据 |
|---|---|---|---|---|
| `biz.queues` + `kind: event` | `queues.yaml` | 已发生的事实，广播 | `consumers[]`（至少一个） | 多个消费者，或消费者需要独立演进；无消费者的消息不得发布 |
| `biz.queues` + `kind: command` | `queues.yaml` | 内部命令，点对点 | `consumers[]`（恰好一个） | 需要延迟 / 重试 / 削峰，且只有一个消费者 |
| `crons` | `crons.yaml` | 周期任务 | 一个同步 service（只执行） | `start_by` 至少一项，指向 `plug.inits.backend.<id>` 或外部 `cron_start`；`stop_by` 可为空 |

- 投递由 service step 的 `kind: queue` 声明，目标字段是单值 `queue`；`queues[].emitted_by` 由 `gen-graph` 反推，并与 step 双向校验。周期任务由 `kind: cron_start` / `kind: cron_stop` step 的单值 `cron` 引用声明，`crons[].start_by` / `stop_by` 同样由 `gen-graph` 反推；`start_by` 至少一项，指向 `plug.inits` backend 方法或外部 `cron_start` 步骤；`stop_by` 可为空。每个队列至少一个消费者；queue step 的错误闭包必须包含全部消费者的错误闭包，cron_start/cron_stop step 的错误闭包必须包含 handler service 的错误闭包。`[强制: queue-structure]` `[强制: service-errors]`
- 每个队列的 `payload` 非空，首项必须是 `id`，该字段必须必填；每个 consumer 的业务参数必须接收同名同类型必填的 `id`，用于识别重复消息。`[强制: queue-payload-id]`
- `kind: event` 的每个 consumer 参数必须是 payload 的子集且 required/类型一致，payload 可多出字段；`kind: command` 的 payload 必须与唯一消费者的非 ctx 参数完全一致。`[强制: queue-structure]`
- 每个 consumer 必须声明 `max_concurrency`（该消费者跨全部实例的最大在途处理消息数，整数 ≥1）与 `execution_timeout`（单条 handler 最长执行时长）。可选 `lease_ttl` 是单条消息执行租约的 TTL，锁键含消息身份，用于阻止同一消息的重复执行者并行；正常结束释放，声明时必须严格大于 `execution_timeout`。`lease_ttl` 不是并发上限。队列级 `timeout` 是消息存活时长，`delay` 与 `timeout` 同时声明时 `delay < timeout`。`[强制: queue-concurrency]` `[强制: queue-timing]`
- 队列可选 `capacity`：省略即容量不设限；声明时必须有 `max_messages`（≥1）与 `on_full=wait|drop`。`wait` 表示等待空位；`drop` 表示立即丢弃本次入栈并同步失败。
- `queues[].ordering` 可省略，省略表示不保证顺序；声明时必须指向本队列 payload 中 `required=true` 的字段。同值消息串行有序，不同值可在 `max_concurrency` 内并发。`[强制: queue-ordering]`
- cron 必须声明 `timezone`（可加载的 IANA 时区，如 `UTC`）、`misfire`（`skip` / `run_once` / `catch_up`）、`overlap`、`max_concurrency` 与 `execution_timeout`。`overlap=forbid` 要求 `max_concurrency: 1` 且必须声明 `lease_ttl`；`overlap=allow` 要求 `max_concurrency>1`，最多并行到该上限。`lease_ttl` 只保护同一计划触发实例的重复执行，声明时必须严格大于 `execution_timeout`。`[强制: cron-concurrency]` `[强制: cron-schedule]`
- 周期任务由 `crons.yaml` 的 `service` 绑定 handler；handler 是执行内容，不得声明 `cron_start` / `cron_stop` 步骤。启停步骤位于其他 service，用 `cron` 引用该任务；`crons[].start_by` / `stop_by` 由 `gen-graph` 反推并与 step 双向对账。`[强制: cron-service]` `[强制: cron-marker]`
- queue consumer 与 cron handler 都是从 service 包外部发起的非 protocol 调用，目标必须是 `kind=public`，不能是 `protocol` 或 `internal`。`[强制: service-kind]`
- 异步 handler 必须存在，同一队列内不得重复绑定同一 service，同一 service 不得消费多个 command 队列，且不得再被 HTTP 绑定。`[强制: queue-service]` `[强制: cron-service]` `[强制: async-service]`
- 本层是项目自持的异步机制，不直接对接 protocols。

### 4.4 protocols：只写协议差异

`protocols/external/` 是**出站**外部协议：`biz.protocols.external.<file>` 声明 `transport`（protocol 枚举/method/endpoint/content_type）、可选 `auth`（id/description/headers/credentials/rules 鉴权步骤）、`operations`（参考 HTTP 模板的 request: headers/path/query/body 与 response: 状态码→变体列表、错误码）与 `constraints`（编码、长度、频控、时效、回调等对接规则）；它不是本项目要实现的入站接口，不写 `owner_client`、不登记 `biz.routes`、不进 OpenAPI。每个 `operations[].errors[]` 必须写 `plug_error` 映射到存在的平台错误，service step 的 `errors` 自动继承所有这些平台错误并标注 source=operation ID。service step `kind: protocol` 必须引用 `biz.protocols.external.<file>.operations.<id>`（operation id 为 PascalCase）且该 operation 必须存在；协议 request 只描述 wire 字段，不声明到调用方 service params 的 `to` 映射，每个调用方在自己的 step.input 中按自身参数语义绑定；request.body.fields 的 wire name 按 lowerCamelCase 归一映射到 step.input（如 `templateId` → `templateID`）并覆盖全部 required 字段；auth.id 与 auth.credentials[].name 不设限，跟随协议规范；step output 名与类型必须来自 2xx response.*[].data.fields 且类型一致。当前实例 `contracts/biz/protocols/external/huawei_sms.yaml` 定义华为云短信 `POST /sms/batchSendSms/v1`（X-WSSE / PasswordDigest、表单字段、结果码与回调规则）。

- 每个 operation 必须绑定 `service`，且目标只能是 `kind=protocol`、未被异步任务引用的同步 service。`[强制: http-operation]` `[强制: service-kind]`
- 文件级 `mount.name` 是手写 PascalCase 业务名（只取业务名，不带统一 Api 后缀）；`mount` 的 `services` 与 `flows` 由 `gen-graph` 写回，`mount.services` 精确等于 paths 中全部 service，`mount.flows` 精确等于全部 `operation.used_by` 的并集（不设 `min_items`）并与 flow step.protocol 双向对账；`paths.*.*.*.used_by` 也由 gen-graph 生成。`paths` 是 `client → version → 业务路径 → method`，业务路径不带前导 `/`；`auth`、`deprecated` 与 route_policy.permissions 在 `biz.routes.http` 声明并与 `plug.rbac.requirements.protocols` 及 operation 有效弃用状态双向对账，protocol 文件的 `request.headers` 必须在 `auth=Bearer` 时声明 `Authorization`、`auth=None` 时不得声明，由脚本双向对账；HTTP 请求参数的 `to` 必须写绑定 service 的完整参数 ID `biz.services.<file>.services.<service>.params.<path...>`。`[强制: http-mount]` `[强制: http-consumer]` `[强制: http-service-params]` `[强制: http-version]` `[强制: routes-access]` `[强制: routes-auth-header]` `[强制: routes-deprecated]`
- 文件头 `owner_client` 是唯一 client 归属，`paths` 的 client key 必须且只能等于它；HTTP 文件必须登记在对应 client 的 `protocols.http` 中。`[强制: http-client]` `[强制: owner-client]`
- paths 中的 service 必须与 HTTP 文件同 `owner_module`；跨模块能力只能通过模块内 service 间接编排。`[强制: http-module]`
- 只写协议差异：请求 / 响应形状与 header；权限、审计、限流、事务不在这里；信封、平台 header、基线状态由 `plug/protocol/http/*.yaml` 定义、生成器注入。
- 错误只写 `plug.errors.*` 引用，按状态分组并由 checker 与 service 错误闭包双向对账：service 每个可达错误（backend 错误经 `wire_mappings` 映射）必须有对应非 2xx 变体；非 2xx code 可取 owner_module 或 base 共用码表。`[强制: http-errors]`
- 2xx 带响应体的 response 必须在 `data.from` 写完整引用 `biz.services.<file>.services.<service>.returns.<id>` 绑定 service 返回项；每个业务 return 必须恰好被一个 `data.from` 或响应头 `from` 绑定。2xx 响应头的 `from` 写同一完整 returns 引用表示动态头，此时必须同时声明 `type`；`value` 是固定值且与 `type` 二选一（`Content-Type` 等静态头用 `value`），`from` 不得与 `value` 同时声明。请求头仍可用 `to` 映射 `params.*`。operation 可写 `deprecated` 做单接口弃用，2xx 需声明 `Deprecation`/`Sunset`；operation 的有效弃用状态（文件 `stability: deprecated` 或 operation.deprecated=true）必须与 `biz.routes.http` 对应路由的 `deprecated`（省略默认 false）精确一致。`[强制: http-service-return]` `[强制: http-service-params]` `[强制: http-operation]` `[强制: routes-deprecated]`

---

## 5. 相关

- 字段语义与规则：`contracts/_meta/biz.*.yaml`；字段规范与命令入口：`contracts/_meta/README.md`；全局元规则与流程：`contracts/README.md`、`docs/playbooks/contract-change.md`
- 相邻组：`contracts/data/README.md`、`contracts/view/README.md`、`contracts/plug/README.md`
- 实例与 enforcement：`contracts/index.yaml`；术语：`docs/reference/glossary.md`
