# 0038 审计迁移至 API / middleware 级，新增 module/sub_module 与 limits 顺序调整

> 2026-12-16 修订：[ADR 0041](0041-platform-logs-aspect-fields.md) 后 `platform.access` 不再校验 `platform.logs` 的审计失败字段；审计失败三字段改由 `platform.logs.fields.services` 登记，`platform.quality.must_test.audit_failure_isolated` 校验仍保留。

- 状态：Accepted（2026-12-15 已实施）
- 后续：[0039](0039-platform-access-audit-split.md) 删除 `audits[].fields`、`frontend.protocol`/`interval_seconds`/`batch_size` 与 `limits.kind` 的 `token`/`session`，`frontend` 改绑页面 action step，并把 `audit_log` 拆为 `audit_backend_log`/`audit_frontend_log`。
- 日期：2026-12-15
- 关联：[0037](0037-platform-access-error-exit-and-limit-window.md)、[0035](0035-platform-access-audit-loop.md)、`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`contracts/platform/protocol/http/middleware.yaml`、`contracts/capabilities/services/{account,attachment,auth,dictionary,token,verification,audit}.yaml`、`contracts/capabilities/queues.yaml`、`contracts/data/tables/audit_log.yaml`、`contracts/data/queries/audit.yaml`、`scripts/cmd/internal/check/access.go`、`scripts/cmd/internal/graph/anchors.go`

本 ADR 取代 0037 的 service 级审计与 `on_error` 方案：审计改为 **API（HTTP operation）级**，由 HTTP `audits` 中间件统一产出成功/失败事件；`cap.services` 不再承担审计步骤与错误尾链。

## 1. 审计绑定：`service` → `protocol`

- `audits.backend[]` 的 `service` 删除，改为 `protocol`（具体 HTTP operation ID）；`audits.backend[].event` 保留为审计 sink 队列 `cap.queues.queues.audit_event`。
- backend 审计数量由 24 降为 23：删除没有 HTTP operation 的 `token_issue`（`auth.login` 已覆盖登录动作；内部 token issue 不再是独立用户审计事件）。
- 每个非 GET HTTP operation（frontend report 除外）必须被一个 backend protocol 精确覆盖；backend protocol 必须为非 GET、唯一、不得同时是 frontend protocol。
- `audits.frontend[]` 的 `protocol` 必须仍是 POST report operation（`cap.services.audit.services.report`），`event` 为 `feature.topics.broadcasts.*`。
- `access-coverage` 从 service 覆盖改为 protocol 覆盖；`access-audit-storage` 的 `used_by` 去掉 `token_issue`，加入 `account_delete_broadcast`。

## 2. fields：新增 `module` / `sub_module` 与新来源模型

`storage.records.required` 新增 `module`、`sub_module`（10 个必填字段）：
`event_id / actor_id / action / module / sub_module / target_type / target_id / result / request_id / occurred_at`。
`audit_log` 表、entity、insert query、`AuditEvent`、`AuditReportInput` 与两个 audit 场景均同步新增非空 string 列/属性。

后端 `fields` 改为 API 级来源（不再用 service 事件 payload）：

| 字段 | 来源 |
|---|---|
| `event_id` / `action` / `target_type` | `literal.*`（如 `literal.audit.account.create` / `literal.account.create` / `literal.account`） |
| `actor_id` | `ctx.actor_id`（无认证入口由中间件写 `anonymous`） |
| `result` | `ctx.result`（中间件按 2xx=success / 非 2xx=failure 写入） |
| `request_id` / `occurred_at` / `before` / `after` / `ip` / `device_id` / `count` | `ctx.*` |
| `module` | `protocol.module`（协议 `owner_module` 短名，如 `account` / `common`） |
| `sub_module` | `protocol.sub_module`（业务路径首段，如 `auth` / `dictionary`） |
| `target_id` | `request.path.<name>`、`request.body.<path>`、`ctx.actor_id` 或 `literal.*`（按 operation 选择） |

前端 `fields` 保持 `input.*`：`event_id/action/module/sub_module/target_type/target_id/result/request_id/occurred_at` 必须为 `input.<同名>`，`actor_id` 必须为 `ctx.actor_id`；可选字段 `before/after/ip/device_id/count` 亦为 `input.<同名>`。`AuditReportInput` 新增必填 `module`、`sub_module`。

`target_id` 选源规则（保证失败时也可取到非空快照）：
- 更新/删除/状态/激活等带 path id：`request.path.id`；
- 创建类：`request.body.number`（account）/ `request.body.code`（dictionary）/ `request.body.original_name`（attachment）；
- 登录：`request.body.identifier`；验证码 send/verify：`request.body.target`；
- 账号绑定：`ctx.actor_id`；
- refresh / logout / dictionary import：`literal.token_refresh` / `literal.token_logout` / `literal.dictionary_import`。

`access-audit-fields` 校验来源解析（`request.path|query|body` 按 protocol operation 的 request schema；`input.*` 按 `AuditReportInput` schema）、required/non-null、与 `audit_log` 列类型对账（`target_id` 允许 `_types.basics.*`/`_types.customs.*` 标量字符串化）。`ctx.<key>` 仍为硬编码白名单与类型表。

## 3. 移除 service 级审计与 on_error/literal

- 24 个业务 service 恢复为审计改造前版本：删除 `prepare_audit` / `emit_audit` / `prepare_audit_failure` / `emit_audit_failure` 与 `on_error`；原 `$end` 恢复。
- `cap.services` meta/rules 删除 `on_error`、`service-on-error`、`literal` input 支持；`services.go` / `service_chain.go` / `services_chain_test.go` 恢复；删除 `service_on_error_test.go`。
- access 删除 `audit-terminal-paths`、`audit-error-exit`、`audit-prepare-inputs`、`audit-failure-isolation` 规则与所有 service 审计检查；`access-audit-policy` 取代审计失败隔离：
  - 校验 `platform.protocol.http.middleware.chain` 含 `audits`，位于 `authentication` 之后、`authorization` 之前；
  - audits description 必须含 `platform.access.audits`、`cap.queues.queues.audit_event`、成功/失败、`anonymous`、`access_log`、`不影响`；
  - 保留 `platform.logs` 审计失败三字段与 `platform.quality.must_test.audit_failure_isolated` 校验。

## 4. audits 中间件与队列 emitter

- `platform.protocol.http.middleware.chain` 在 authentication 与 authorization 之间新增 `audits`：
  - 2xx 成功与非 2xx 失败均构造 `AuditEvent` 投递 `cap.queues.queues.audit_event`（成功 result=success，失败 result=failure）；
  - 认证失败的 401 不写审计（由 access_log 负责）；无认证入口 `actor_id` 写 `anonymous`；
  - 审计入队失败只记 error 日志，不影响响应，不返回审计错误码；`before/after` 可由 handler 通过 context 提供。
- `audit_event` 的 emitter 不再是 service step：`emitted_by` 生成值改为 `platform.protocol.http.middleware.audits`。
  - `cap.queues` meta 的 `emitted_by` 允许任意 `platform.protocol.http.*`（不限于 audits，也不限 audit_event）；
  - `checkQueuesDoc` 接受 `platform.protocol.http.*` emitter，不再硬编码 audits；
  - `gen-graph` 从 `platform.access.audits.backend[].event` 反推 audits middleware emitter 写回 `emitted_by`，并保留队列中已声明的其它 `platform.protocol.http.*` 条目。

## 5. limits 展示与字段顺序

- `limits.items` 字段顺序改为 `id → kind → count → window_seconds → protocols`（meta 与 access.yaml 一致）。
- `limits.protocols` 的 operation ID 不再使用双引号：含 `{id}` 的 YAML flow scalar 只能用引号才能解析，因此统一使用**单引号**（不出现双引号），其余 ID 保持 plain；解析后的字符串值不变。
- `audits` / `limits` items 维持单行 flow map；`audits.backend` 仅 23 行，`used_by` 同步。

## 6. 校验与残留

- `make contract-check`、`make gen`、`make gen-check`、`make gen-rule-tests-check`、`go test ./...`（scripts/cmd、apps/api）等见最终交付结果。
- 残留（后续）：
  1. 仓库没有 HTTP 中间件/审计发送器的运行时实现；`audits` 仅契约与 checker 语义；`audit_failure_isolated` 仍为 planned；
  2. 认证失败 401 不写 audit_log（由 access_log 记录）；如需覆盖须调整 middleware 顺序并定义 actor；
  3. `before/after` 目前仅由 ctx 可选提供，未强制；`target_id` 创建类使用业务快照字段（number/code/original_name）而非最终 ID；
  4. 429 响应/限流指标等 0036/0037 遗留项仍未处理。
