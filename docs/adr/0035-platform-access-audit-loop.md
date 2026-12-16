# 0035 platform.access 第二轮：分端审计、覆盖基线、字段来源与审计落库闭环

> 2026-12-16 修订：[ADR 0041](0041-platform-logs-aspect-fields.md) 把 `platform.logs` 改为按实现层分组的字段切面，删除 `never_log`、`required_for` 与 `log-field-refs`；本文关于 `never_log` 与日志字段作用域的表述仅作历史记录。

- 状态：Accepted（2026-12-15 已实施）
- 后续：[0036](0036-platform-access-review-and-hardening.md) 深度复核了本文的“终态审计”与字段来源实现，补充规则并修正了若干过强表述；[0037](0037-platform-access-error-exit-and-limit-window.md) 进一步补错误出口 `on_error`、prepare 显式输入与 operation 级限流；[0038](0038-platform-access-api-level-audit.md) 将审计迁至 API/middleware 级并删除 service 审计步骤，本文 service 级审计描述已由 0038 取代；[0039](0039-platform-access-audit-split.md) 删除 `audits[].fields`、`frontend.protocol`/`interval_seconds`/`batch_size` 与 `limits.kind` 的 `token`/`session`，并拆分前后端审计落表。
- 日期：2026-12-15
- 关联：`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/access.go`、`contracts/data/tables/audit_log.yaml`、`contracts/data/entities/audit_log.yaml`、`contracts/data/queries/audit.yaml`、`contracts/capabilities/services/audit.yaml`、`contracts/capabilities/protocols/http/audit.yaml`、`contracts/capabilities/services/*.yaml`、`contracts/capabilities/queues.yaml`、`contracts/platform/logs.yaml`、`contracts/platform/rbac.yaml`、`contracts/platform/registry.yaml`、`contracts/project.yaml`、`contracts/capabilities/http_route.yaml`

本 ADR 接续 [0034](0034-platform-access-redesign.md)，执行其 P0 清单中的 **1（audit_log 表 / writer / records 字段来源映射）** 与 **3（旧 23 个事件审计覆盖基线 + 覆盖规则）**，并按最新要求调整 `audits` 与 `limits` 的结构。0034 中与本文冲突的字段说明以本文为准。

> 2026-12-16 后续变更：[ADR 0044](0044-rbac-dynamic-roles-permission-entry-points.md) 将权限入口点迁到 `platform.rbac.entry_points` 并重命名权限点（`audit_write` → `audit_create`）；本文的旧权限 ID 仅作历史记录。

## 决策

### 1. `audits` 分前后端，`step` → `service`

```yaml
audits:
  backend:
    - id: ...
      event: cap.queues.queues.audit_event      # queue 或 cron
      service: cap.services.x.services.y  # 触发事件的服务项
      table: audit_log
      fields: { <record 字段>: <来源> }
  frontend:
    - id: ...
      event: feature.topics.broadcasts.<topic>
      protocol: cap.protocols.http.audit.paths.admin.v1.audit/report.post
      table: audit_log
      fields: { <record 字段>: <来源> }
```

- **backend**：`event` 只接受 `cap.queues.*` / `cap.crons.*`；`service` 必须存在，且该 service 的 steps 中至少有一个 kind 与载体字段同时匹配的步骤（queue → `kind=queue` 且 `queue=event`；cron → `kind=cron_start|cron_stop` 且 `cron=event`）。由 `checkAccessBackendAudit` 校验。
- **frontend**：`event` 只接受 `feature.topics.broadcasts.*`；`protocol` 必须是已声明的 **POST** protocol operation ID；由 `checkAccessFrontendAudit` 校验。语义为：前端按 topic 统计本地审计计数（写入记录 `count`），按固定规律（固定周期/批量）通过 `protocol` 上报后端；本轮不把周期/批量参数化到字段中。
- 两端的 `id` 在全局唯一（均被 `storage.tables[].used_by` 引用）；`table` 必须命中 `storage.tables`。
- `event_naming` 仍不在契约中；审计上报/事件 ID 的模式为 checker 硬编码常量。

### 2. `fields`：记录字段 → 来源映射

- 每个 audit 必须用 `fields` 映射覆盖 `storage.records.required` 的全部字段；可映射 `required`/`optional`，禁止映射 `forbidden`。
- 来源只允许三类：
  - `event.<path>`：解析到事件载体 payload（queue/topic）及嵌套 service schema（如 `event.record.event_id`）；
  - `ctx.<key>`：键在 checker 硬编码白名单（`actor_id/request_id/result/occurred_at/target_id/before/after/ip/device_id/count`）；
  - `literal.<value>`：非空字面量。
- 必填记录字段若用 `event.*`，最终字段必须 required 且非 nullable；`ctx`/`literal` 由审计写入方保证。
- 后端 24 条审计统一映射 `event.record.<field>`（`cap.services.audit.schemas.AuditEvent` 13 个属性）；前端 1 条使用 `literal` + `ctx` + `event.id`（topic payload 的 `id`）。

### 3. 覆盖基线：旧 23 个写操作全部恢复 + `access-coverage`

- `audits.backend` 恢复旧 23 个审计事件对应的 23 个写操作服务：account create/update/delete/activate/suspend、auth login/bind_password/bind_phone/bind_email、verification send/verify、token logout/refresh、dictionary create/update/import/move/set_status/delete、attachment create_upload/complete_upload/delete/fail_upload；另保留 `token_issue` 一条后端审计。
- 新增 `access-coverage` 规则：**每个非 GET 且不是审计上报 protocol operation 的 HTTP operation，其 service 必须被至少一条 `audits.backend[].service` 精确覆盖**。旧 23 条写操作因此形成不倒退基线，新增写 operation 会自动被要求补审计。
- 审计上报自身 `cap.protocols.http.audit.paths.admin.v1.audit/report.post` 由 `audits.frontend[].protocol` 引用并豁免覆盖（避免递归自审计）。

### 4. 审计落库闭环：audit_log 表 / query / writer / 上报 protocol

- 新增 `data.tables.audit_log`（owner stats，extends base）：`event_id/actor_id/action/target_type/target_id/result/request_id/occurred_at` 非空，`before/after/ip/device_id/count` 可空；表只追加，`constraints: []`、`indexes: []`（当前无读查询）。
- 新增 `data.entities.audit_log`（entity-table-covered 要求每张物理表有 entity；只读映射，不暴露读取 API）。
- 新增 `data.queries.audit.queries.insert_audit_log`：唯一写查询，create audit_log，参数 `ctx+id+13` 字段，`index_ref` 用 pk，`returns affected_rows+err`。
- 新增 `cap.services.audit`：
  - `record`（internal）：被 `cap.queues.queues.audit_event.consumers.record` 消费，`new_id` 逻辑步 + `insert_audit_log` query 步；
  - `report`（public）：被 HTTP 审计上报调用，同样 `new_id` + `insert_audit_log`。
  - `AuditEvent` schema 含 13 个记录属性；`AuditEvent` 为 `cap.queues.queues.audit_event` payload 唯一字段 `record` 的类型，也是审计上报 body 类型。
- 新增 `cap.protocols.http.audit`：`admin.v1.audit/report.post`，Bearer + `platform.rbac.permissions.audit_write`，请求体 `AuditEvent` → `params.input`，响应 204 `no_content`。`rbac` 增加 `audit_write`；`registry` stats 模块/client、`project.yaml` admin includes、`http_route` 同步。
- 新增队列 `cap.queues.queues.audit_event`（command，payload `record: AuditEvent`，consumer `record`）；24 个服务（旧 23 + token.issue）在 steps 末尾追加 `prepare_audit`（logic，产出 `AuditEvent`）与 `emit_audit`（queue，投递 `audit_event`），原有所有 `$end` 重定向到 `prepare_audit`，使所有终态路径都经过审计步骤（`AuditEvent.result` 承载 success/failure）；24 个 `emitted_by` 由 gen-graph 写回。
- `audit_log.ip` 标 `sensitivity: pii`，`platform.logs.never_log` 增加 `ip`（`device_id` 原已存在），满足 log-field-refs。
- 新增 `contracts/scenarios/tables/audit.yaml` 与 `contracts/scenarios/protocols/http/audit.yaml`，满足严格场景门禁。

### 5. `limits`：`id` + `protocols` 数组

```yaml
limits:
  - { id: http_global, protocols: [...], kind: global, count: 600 }
```

- 新增 `id`（snake_case 全局唯一）；`protocol` 改名 `protocols` 并改为非空数组；数组内协议共享同一 `kind`/`count` 与计数规则。
- 同一 `(protocol, kind)` 仍跨所有 limits 项唯一（避免协议出现两个冲突规则）；`kind`/`count` 约束不变。
- 新结构下拆为 4 项：`http_global`（6 个 HTTP 协议，含 audit）、`http_account_shared`（account/attachment/audit/dictionary/unit）、`auth_ip`、`auth_account`；audit 上报入口也被全局/账号限流覆盖。
- `access-audit` / `access-audit-fields` / `access-coverage` 为新增规则，连同 `access-audit-storage` / `audit-policy` / `access-limit` / `access-rate-limit-policy` 共 7 条；`rule_ids_gen.go`、`rule-tests.md` 重新生成。

## 本轮已解决（相对 0034 的缺口）

- P0-1 记录字段来源：`fields` 映射 + `access-audit-fields` 校验（required 全覆盖、来源解析、required 非空校验）。
- P0-2 覆盖基线：旧 23 个写操作恢复；`access-coverage` 对全部非 GET HTTP operation 做动态覆盖校验。
- P0-3 存储脱节：`audit_log` 表/实体/查询/writer/上报 protocol 闭环；SDK/DDL/模型/OpenAPI 同步生成。
- P1-10 writer 不明：现在明确为 `cap.queues.queues.audit_event` → `cap.services.audit.services.record` → `insert_audit_log`；HTTP 上报走 `cap.services.audit.services.report` 同一 query。
- 0034 的 P1-9（只成功路径）：已完成所有终态都经审计步骤（result 字段可表达失败），但仍无按结果分流的字段级强制。

## 仍未解决的约束（后续硬化）

1. **审计失败只记日志仍是散文**：writer 未接入日志/监控/质量负向验收；`platform.logs`/`monitoring`/`quality` 无审计失败字段/指标/场景；审计写入与业务事务隔离（`tx_mode:none` + 异步队列）仍靠实现约定，无规则证明失败不影响业务。
2. **限流窗口/路由粒度/429 仍未解决**：`count` 无时间窗口，算法只在 middleware 描述；limits 仍是协议文件级而非 operation 级；`COMMON_RATE_LIMITED` 429 无法在 HTTP operation 声明（http-errors 的 module 约束未放宽）。
3. **前端上报可伪造 actor_id**：`AuditEvent` 由请求体传入，report 服务直接用 `params.input.actor_id`；未强制从 Bearer 上下文取 actor，`audit_write` 权限持有者可写入任意 actor。建议上报 body 不含 actor/request_id/occurred_at，由后端上下文填充。
4. **前端“固定规律”未参数化**：仅要求 `protocol` 为 POST operation；没有周期/批量阈值字段、没有本地计数持久化与重试/去重契约。
5. **审计覆盖只覆盖 HTTP 写操作**：内部 service、cron、queue consumer 的敏感动作不在 `access-coverage` 基线；`token_issue` 是额外项，cron 仍无审计（无 `cron_start/cron_stop` step）。
6. **重复与重试去重**：`audit_event` `idempotent: true` + `max_attempts: 3`，但 `audit_log` 无唯一索引/幂等键；重复投递可能重复审计；`event_id` 非唯一（多条审计共用 `audit_event`）。
7. **append-only 与保留期**：`audit_log` 继承 base 的 `status/updated_at/deleted_at`，只靠 do_not 与“无 update/delete query”保证只追加；无索引、无 audit purge cron、retention_days 仍仅文本引用。
8. **脱敏只校验 required/forbidden 名单**：`fields` 不检查 event payload/实体敏感字段（`before/after` 仍可整实体），未复用 `sensitivity: pii|secret`；`audit_log.ip/device_id` 仅靠 never_log 覆盖。
9. **限流覆盖无底线、kind 语义不完整**：不强制每个协议至少一条 limits（当前手动 6/6）；`token/session/device` 无来源定义；多 kind 组合与响应头归属未定义；`rate_limit` 仍在 authentication/authorization 之后。
10. **审计读路径/可观测性**：`audit_read` 权限与 `auditor` 角色仍无读 query/protocol/page；无可观测指标/告警/场景。
11. **前端 protocol 覆盖豁免偏宽**：任何被 `audits.frontend[].protocol` 引用的 POST operation 都会豁免 coverage；应限定为审计上报专用 operation/service。

## 校验

- `make contract-check`、`make gen-check`、`make check-rule-ids`、`make check-docs`、`make audit-types`、`make lint-tools`、`make lint-api` 通过；
- `scripts/cmd` 与 `apps/api` 的 `go test ./...`、前端 typecheck 与 unit 测试、`make gen-scenarios-strict-tables` / `-strict-protocols` 通过；
- 生成物同步：`apps/api/{schema.sql,migrations/0001_baseline.sql,internal/generated/model/model_gen.go}`、`apps/web/packages/api-client/src/generated/{openapi.ts,operations.ts}`、`docs/contracts/generated/{http-routes,rule-tests}.md` 等。
