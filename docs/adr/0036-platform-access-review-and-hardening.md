# 0036 platform.access 第三轮：深度复核、审计失败隔离与前端上报收紧

> 2026-12-16 修订：[ADR 0041](0041-platform-logs-aspect-fields.md) 把 `platform.logs` 改为按实现层分组的字段切面，删除 `required_for: [audit]` 与 `platform.access` 对日志字段形状的校验；本文关于日志字段与 `log-field-refs` 的表述仅作历史记录。

- 状态：Accepted（2026-12-15 已实施）
- 后续：[0037](0037-platform-access-error-exit-and-limit-window.md) 已处理本文遗留的错误出口审计（`on_error`）、`prepare_audit` 显式输入、operation 级 `limits.protocols` 与 `window_seconds`；[0038](0038-platform-access-api-level-audit.md) 随后将审计整体迁至 API/middleware 级并删除 service 审计步骤，冲突以 0038 为准；[0039](0039-platform-access-audit-split.md) 又删除 `audits[].fields` 与 `frontend.interval_seconds`/`batch_size`，将 `frontend.protocol` 改为 `actions`，并拆分前后端审计落表。
- 日期：2026-12-15
- 关联：[0035](0035-platform-access-audit-loop.md)、`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/access.go`、`contracts/platform/logs.yaml`、`contracts/_meta/platform.logs.yaml`、`contracts/platform/quality.yaml`、`scripts/cmd/internal/check/observability.go`、`contracts/capabilities/services/audit.yaml`、`contracts/capabilities/protocols/http/audit.yaml`、`contracts/data/tables/audit_log.yaml`、`contracts/data/queries/audit.yaml`、`contracts/scenarios/protocols/http/audit.yaml`

本 ADR 执行上一轮列出的 **1（深度复核）、2（审计失败隔离、日志字段、指标与负向验收）、4（收紧前端上报）**。当前工作区中 `platform.monitoring` 已被移除并延期（仅保留 `contracts/platform/monitoring/.gitkeep`，见 ADR 0032 注释），因此本轮**不恢复 monitoring 契约，也不新增指标契约**；审计失败指标作为待办保留（见“仍未解决”）。

## 1. 深度复核结论与修正

### 1.1 终态审计路径：从人工约定升级为机器规则

- 复核确认：24 个被 `audits.backend` 覆盖的 service（旧 23 + token.issue）末尾均有 `prepare_audit → emit_audit → $end`，旧 `$end` 共 42 处全部重定向（含 2 处 when 分支）；`contract-check`、service-graph 测试通过，原有 returns.value / error 闭包 / goto 可达性未被破坏。
- **缺口**：原先没有规则保证终态一定经过载体步骤，未来新增 `$end` 分支可绕过审计。
- **修正**：新增 `audit-terminal-paths`：
  - 被 `audits.backend` 覆盖的 service 必须存在 `$end` 终态步骤；
  - 所有自身 `goto: $end` 或 `when[].goto: $end` 的终态步骤，必须是匹配其审计事件的载体步骤（queue → kind=queue+queue=event；cron → kind=cron_start|cron_stop+cron=event）。
  - 实现：`Checker.checkAccessTerminalPaths`；新增负向测试（早退 `early` 步骤 / 无终态）。
- **保留语义（复核后修正表述）**：只有**非错误 `$end` 终态**由本规则约束；带 `errors` 的步骤出错时是独立出口，不会经过 `prepare_audit`（见 1.4 复核 P0-3）。`AuditEvent.result` 仍为自由 string，契约不枚举 result 值，也未强制 `prepare_audit` 的实际取值。

### 1.2 覆盖率豁免收窄（修复可绕过漏洞）

- 复核发现：原 `checkAccessCoverage` 对所有被 `audits.frontend[].protocol` 引用的 POST operation 直接豁免；只要把某个未审计写 operation 伪造成 frontend protocol 即可绕过覆盖基线。
- **修正**：仅当 operation 的 service 是 `cap.services.audit.services.Report` 时才豁免；普通写 operation 即使被写成 frontend protocol 仍会被 `access-coverage` 报错。新增绕过负向测试。
- `access-audit` 同时继续要求 frontend.protocol 是 POST operation。

### 1.3 其他复核发现（未完全修复，记为已知缺口）

- `prepare_audit` 仍是 `input: [ ]` 的 logic 步，24 个服务的 `AuditEvent` 字段（target_id/result/actor_id 等）无法从契约数据流静态推导；实现需自行读取服务上下文。建议后续扩展 audit 专用 step kind 或为 prepare_audit 增加字段来源/输入声明。
- 失败分支（如 auth.login reject/deny_*）虽然源码 goto 改到 prepare_audit，但 step.errors 是独立出口：错误发生时审计不会执行；不能宣称“失败也审计”。同时 `result`/target 没有枚举与必填约束；`prepare_audit` 无输入可能拿不到 target_id。建议定义 result 枚举并设计错误出口审计。
- `audit-terminal-paths` 只保证终态步骤匹配“任一” backend 审计事件；同一 service 多条不同事件时无法逐个事件证明每条路径。当前 24 个服务均为每服务一个事件，规则足够。

### 1.4 复核后追加修正（定稿补充）

深度复核用临时副本实测出以下可绕过项，已在本轮代码中补齐：

- **字段来源（复核 P0-2）**：backend queue 审计的所有 fields 必须精确为 `event.record.<同名字段>`（不能用 literal/ctx 绕过 required，也不能把 `occurred_at` 指向 `event.record.request_id`）；新增 `audit_log` 列类型对账——event.record/ctx/input 来源解析后的类型必须与 `data.tables.audit_log` 对应列类型一致；`actor_id`（frontend）强制 `ctx.actor_id`。`resolveAccessEventSource` 修复了嵌套 prop 类型未返回的问题。
- **backend event 必须是审计 sink（复核 P0-5）**：queue 事件的 payload 必须携带 `record: cap.services.audit.schemas.AuditEvent`，把 `event` 改绑到 `notify_deleted` 等普通业务 queue 会被 `access-audit` 拒绝。
- **storage 与物理表对账（复核 P1-4）**：`storage.tables[].table` 必须在 `data.tables` 存在；`records.required` 必须是该表的非空列，`records.optional` 必须是可空列，`records.forbidden` 不得是列名。新增 `TestAccessStorageColumnConsistency` 等负向测试。
- **审计失败隔离加固（复核 P1-1）**：`audit-failure-isolation` 现在也拒绝 `prepare_audit`/`emit_audit` 链路上的 errors；同步调用检测增加 `kind=service` 调用图的传递闭包（A→B→audit 也会报错）。
- **limits 协议覆盖底线（复核 P1-3）**：每个已声明协议必须至少出现在一条 `limits[].protocols` 中；缺失报 `access-limit`。
- **前端 fields 与实现对齐（复核 P1-5）**：frontend 的 `fields` 改为 `input.<AuditReportInput 字段>`（`actor_id: ctx.actor_id` 除外），checker 解析 `AuditReportInput` schema 并校验 required/nullable 与列类型；access 声明的来源与 `report` 实际读取的 `params.input.*` 一致。
- **覆盖率豁免**：只在 operation 的 service 是 `cap.services.audit.services.Report` 时豁免（复核 P0-1 的绕过已封堵）。

复核后**未修复**的两个结构性 P0：

- **错误出口（复核 P0-3）**：`service_chain.go:202` 的语义是“错误路径独立出口”；24 个受审 service 的 129 个带 `errors` 的步骤（231 个错误码）出错时直接返回，不经过 `prepare_audit`。`audit-terminal-paths` 只能保证 **非错误 `goto`/`when` 到 `$end` 的终态**经过审计步骤；`reject`/`deny_*` 等带 errors 且 goto prepare_audit 的步骤在错误返回时也不会审计。因此“所有终态（含失败分支）都审计”在契约层不成立；需要错误出口审计机制/显式 error→prepare 设计。规则文案/本文均已改为“非错误终态”。
- **`prepare_audit` 无输入（复核 P0-4）**：24 个服务都是 `input: []`，成功/失败分支汇聚同一 logic 步，`AuditEvent` 的 `result/target_id/actor_id/occurred_at` 无法从契约数据流推导；实现只能读未声明的上下文。建议后续拆成功/失败 prepare 或增加显式 input/audit step kind。

## 2. 审计失败隔离、日志字段与负向验收

### 2.1 `audit-failure-isolation` 规则

新增 checker 规则（`scripts/cmd/internal/check/access.go`）：

1. 任何 service 的 `kind=service` 步骤不得同步调用 `cap.services.audit.*`（审计写入只能异步队列 / 独立 HTTP report）。
2. 所有 `audits.backend` 的载体/触发步骤必须 `errors: []`（审计事件投递失败不得进入业务错误闭包）。
3. 所有 service 的步骤 errors 不得包含 `AUDIT` 错误码（审计失败不再有业务错误码）。
4. `cap.services.audit.*` 各步骤 `errors: []`（writer/report 失败只记日志，不映射业务错误）。
5. `platform.logs.fields` 必须登记 `audit_event`、`audit_action`、`audit_error`，且 `pii: false`、`required_for: [ audit ]`。
6. `platform.quality.must_test` 必须声明 `audit_failure_isolated` 负向验收。

负向测试覆盖：同步调用 audit service、触发步骤 errors、含 AUDIT 的错误码、audit service 步骤 errors、缺日志字段、日志字段 pii=true、缺 quality 必测项。

### 2.2 日志字段与质量验收

- `contracts/platform/logs.yaml` 增加 `required_for: [ audit ]` 的 `audit_event` / `audit_action` / `audit_error` 三个 `pii: false` 字段；规则文本补充“审计写入失败必须记录 error 级日志，至少带这三字段；失败只记日志，不得影响业务结果或返回审计错误码”。
- `scripts/cmd/internal/check/observability.go` 与 `_meta/platform.logs.yaml` 的 `required_for` 白名单增加 `audit`。
- `contracts/platform/quality.yaml` 的 `must_test` 增加 `audit_failure_isolated`（status: planned；where: `apps/api/internal/modules/audit/*_test.go`），说明注入审计写失败后业务仍成功/事务提交、只记 error 日志、不返回审计错误码。
- 指标：因 `platform.monitoring` 已延期删除，本轮**无法新增** `audit_write_failures_total` 等指标/告警；不恢复已删除的 monitoring 契约。待 monitoring 恢复后需补：`audit_write_failures_total{audit_id,reason}`、告警与负向场景。

## 3. 收紧前端审计上报

- **actor 来自 Bearer 上下文**：
  - 新增 `cap.services.audit.schemas.AuditReportInput`（**不含 actor_id**）：event_id/action/target_type/target_id/result/request_id/occurred_at 必填，before/after/ip/device_id/count 可空；
  - HTTP report body 类型改为 `AuditReportInput` → `params.input`；
  - `report` 服务 params 增加认证注入参数 `account_id`（`_types.customs.id`，http-service-params 白名单）与 `input`；
  - 新增 logic 步 `prepare_record`：输入 `account_id` + `input`，输出 `record: AuditEvent`，用 Bearer 注入的 account_id 覆盖 actor_id；
  - 查询创建审计行时 `actor_id` 取 `prepare_record.output.record.actor_id`，其余字段取 `params.input.*`；scenario 的请求体同步删掉 actor_id，期望审计行 actor_id 仍为 "1001"。
- **固定周期/批量字段**：
  - `audits.frontend[]` 新增必填正整数 `interval_seconds` 与 `batch_size`（`_meta` min:1 + checker 正数校验）；
  - 当前数据 `account_delete_broadcast` 为 `interval_seconds: 60`、`batch_size: 100`；fixed cadence 现在由契约字段表达（仍无调度实现）。
- **去重唯一键**：
  - `data.tables.audit_log` 新增 unique index `uq_audit_log_event_request` on `[event_id, request_id]`，comment 说明“同一事件+同一请求幂等；队列重试与前端上报批次去重”；
  - `insert_audit_log` 的 `index_ref` 增加该索引（`[event_id, request_id]`），`used_by` 由 gen-graph 写回；
  - 注意：`errors: []`、insert query `errors: []`，唯一冲突的处理语义（ON CONFLICT DO NOTHING / 当作幂等吞掉）未表达，仍是实现待办；`request_id` 目前由请求体提供（前端可伪造）；`event_id + request_id` 的碰撞风险需实现按批生成唯一 request_id。

## 4. 仍未解决（后续）

1. **指标**：monitoring 延期，无审计失败指标/告警；quality 负向验收为 planned，无真实 runtime 测试。
2. **限流（上一轮选项 3）**：`window_seconds` 与 operation 粒度已由 [0037](0037-platform-access-error-exit-and-limit-window.md) 处理；429 响应仍未做。
3. `prepare_audit` 无输入/失败路径 result 语义未枚举；coverage 仍只覆盖非 GET HTTP。
4. 去重唯一键的冲突语义、前端其他字段（request_id/occurred_at/target_id 等）仍由请求体自报；actor_id 已由 Bearer 注入。
5. `audit_log` append-only 无 DB 级约束（仅无 update/delete query + do_not）；无索引读路径/清理任务/保留期机器对账。

## 5. 校验

- `make gen`、`make gen-check`、`make gen-rule-tests-check`、`make contract-check`、`make check-rule-ids`、`make check-docs`、`make audit-types`、`make lint-tools`、`make lint-api` 通过；
- `scripts/cmd` 与 `apps/api` 的 `go test ./...` 通过；前端 typecheck / unit test 通过（生成物已重生成）；
- 旧 ADR 中关于 monitoring 的引用按用户工作区现状保持延期说明，本轮未恢复 monitoring。
