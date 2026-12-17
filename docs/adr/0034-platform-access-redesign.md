# 0034 platform.access 重构：audits / limits / storage 双向绑定

> 2026-12-16 修订：[ADR 0042](0042-platform-env-logs-access-records-and-full-ids.md) 把 `storage.records` 按 `backend` / `frontend` 分组并各自定制 required/optional/forbidden；本文关于 `records.*` 单一清单的描述仅作历史记录。

- 状态：Accepted（2026-12-15 已实施）
- 后续：[0035](0035-platform-access-audit-loop.md) 已执行本文 P0 的 1/3，并调整 `audits` 分端与 `limits` 字段；与本文冲突处以 0035 为准。此后 [0038](0038-platform-access-api-level-audit.md) 将审计迁至 API/middleware 级；[0039](0039-platform-access-audit-split.md) 删除 `fields`、`frontend.protocol`/`interval_seconds`/`batch_size` 与 `limits.kind` 的 `token`/`session`，并把 `audit_log` 拆为 `audit_backend_log`/`audit_frontend_log`。
- 日期：2026-12-15
- 关联：`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/access.go`、`scripts/cmd/gen_http_routes/main.go`、`contracts/platform/protocol/http/middleware.yaml`、`contracts/platform/configs.yaml`、`contracts/platform/errors/_base.yaml`、`contracts/platform/i18n/_base.yaml`、`contracts/platform/protocol/http/response.yaml`

## 背景

旧 `platform.access` 把审计事件和限流档都绑定在 service item 上：

- `bindings[].target` 指向 `cap.services.*`，`event: audit.<resource>.<action>` 只是 access 自己定义的字符串，既不对应任何 queue / topic / cron 载体，也不对应真正触发它的步骤；
- `bindings[].rate_limit` 引用 `platform.configs.backend.security.rate_limit.*`，限流实际是 per-service 而不是协议入口级；
- `record` / `storage` / `redaction` 分散在三个顶层字段，`storage.table` 只有单向字符串，缺少与每条审计绑定的双向对账；
- `failure_policy: fail_closed` 把审计失败变成业务错误（`COMMON_AUDIT_FAILED`），与“审计失败只记日志、不影响业务”的目标相反；
- `event_naming` 字段只被 checker 用来比对固定模板，字段本身不承载额外信息。

本次按需求彻底改造，不保留旧字段、旧规则 ID 与旧限流配置的兼容层；旧 ADR 0028 / 0031 / 0032 中关于 access 的表述仅作历史记录。

## 决策

### 1. `bindings` → `audits`，`target` → `id`

`audits` 每项为 `{ id, event, step, table }`：

- `id` 是本地 snake_case 短名（如 `account_list`、`account_delete`），全局唯一，并被 `storage.tables[].used_by` 引用；
- `event` 必须是已声明的事件 ID，且只能来自三类载体：`cap.queues.queues.<id>`、`cap.crons.crons.<id>`、`feature.topics.broadcasts.<id>`；
- `step` 是触发该事件的载体步骤，checker 校验“kind + 载体字段 + 值”三者同时命中：
  - queue 事件 → `step.kind=queue` 且 `step.queue=event`；
  - cron 事件 → `step.kind=cron_start|cron_stop` 且 `step.cron=event`；
  - topic 事件 → 当前仓库的 topic 发布者只有 page action 的 `broadcasts` 步骤（`cap.services` 没有 topic 类型 step），因此指向 `feature.pages.*.actions.*.steps.*`，要求 `kind=broadcasts`、`broadcast=event`，且该 step 在 topic 的 `publishers` 中；
- `table` 必须是 `storage.tables[].table` 已声明的表；
- step 必须存在于 `cap.services` 或 `feature.pages`，否则报错。

旧的 `event_naming` 字段删除；事件命名约束（queue / cron / topic 前缀与本地 ID 的 snake_case 模式）写死在 `scripts/cmd/internal/check/access.go` 的常量里，不再在契约中维护第二份模板。

### 2. 顶层 `limits` 取代 `bindings.rate_limit`

`limits` 每项为 `{ protocol, kind, count }`：

- `protocol` 必须引用已存在的**具体协议契约 ID**（`cap.protocols.<proto>.<file>`，如 `cap.protocols.http.account`），不得写 `http` 这类协议类型；checker 从 `contracts/capabilities/protocols/*/*.yaml` 文件头 `id` 校验存在性；
- `kind` 是限流级别：`global`（协议入口全局限流）、`ip`、`account`（用户/账号）、`token`、`session`、`device`；
- `count` 为正整数（`min: 1`），语义是同一 `(protocol, kind)` 计数键在限流窗口内允许的请求数；窗口/算法/响应头/错误仍由 `platform.protocol.http.middleware.rate_limit` 定义；
- 同一 `(protocol, kind)` 唯一；
- `limits` 非空时，`platform.protocol.http.middleware` 的 `chain` 必须含 `rate_limit`，且它的 `description` 必须引用 `platform.access.limits`。

旧的 `platform.configs.backend.security.rate_limit.*` 6 组 12 个参数全部删除；`platform.access` 不再按 service 声明限流。

### 3. 删除 `event_naming`、`failure_policy`、`failure_error`

- 审计失败不再影响业务：`access.yaml` 的 `do_not` 明确“审计写入失败只记录 error 日志，不得影响正常业务，也不得返回审计错误码”；
- 删除 `COMMON_AUDIT_FAILED` 错误、`platform.i18n.base.strings.audit_failed` 文案、`response.yaml` 中 10008 的响应码映射与 `code_mapping_rules` 描述，并重生成所有生成物及前端 locale；
- 保留 `platform.configs.backend.security.audit.retention_days`，并在 `access.yaml` 的 `do_not` 与 meta 的 `storage` 描述中显式引用；`storage.records` 的 forbidden 仍覆盖核心凭据字段。

### 4. `record` + `storage` + `redaction` → `storage`

```yaml
storage:
  records:
    required: [...]
    optional: [...]
    forbidden: [...]
  tables:
    - table: audit_log
      used_by: [ ... ]
```

- `records.required` 仍必须覆盖 `event_id/actor_id/action/target_type/target_id/result/request_id/occurred_at`；
- `records.optional` 不得与 `required` 或 `forbidden` 重名；`required` 不得与 `forbidden` 重名；
- `records.forbidden` 仍必须覆盖 `password/token/authorization/secret/email/phone`；
- `storage.tables[].table` 唯一；`audits[].table` 与 `storage.tables[].used_by` 双向精确一致：每条 audit 的 table 必须命中某张表，且该表的 `used_by` 必须包含该 audit id；`used_by` 每项必须是存在的 audit id 且其 `table` 等于当前表；漏写、多余、跨表归属错误都会报错。

### 5. 规则与脚本迁移

- 旧规则 `access-target`、`access-rate-limit-profile` 删除；新规则为 `access-audit`、`access-audit-storage`、`audit-policy`、`access-limit`、`access-rate-limit-policy`；
- `scripts/cmd/internal/check/access.go` 重写：从 services / pages / queues / crons / topics / protocols 直接加载载体信息，做 kind、载体字段、值、publishers、storage 双向与记录字段校验；
- `scripts/cmd/gen_http_routes/main.go` 改为读 `audits` / `limits`：`audit` 列显示该 operation 直接 service step 命中的 audit id，`limits` 列显示该协议契约的级别与计数；不再读取 `bindings` 与 configs 限流档；
- `rule_ids_gen.go`、`docs/contracts/generated/{rule-tests,lineage,errors,http-routes}.md` 与 Go/TS 生成物同步重生成；
- `contract_new` 的 scaffold 提示与夹具、`access_test.go`、`contract_mutation_test.go`、`http_platform_test.go` 同步更新；新增负向用例覆盖错误 kind、错误载体字段/值、错误 topic publisher、table 双向漏写/多余、records 冲突、非法 protocol/kind/count、middleware 未引用 limits 等。

## 否决方案

- 保留 `bindings` / `event_naming` / `failure_policy` 兼容别名：会形成两套真相源，违背“彻底改造、不兼容旧版本”。
- 允许 `protocol: http` 这类协议类型：无法定位具体协议契约，也无法校验引用存在性。
- 用生成器回写 `storage.tables[].used_by`：会掩盖漏写；本次要求手写并双向强制校验。
- 保留 `fail_closed` 与 `COMMON_AUDIT_FAILED`：与“审计失败不影响业务”冲突，且会留下无调用方的错误码/文案。
- 把 `audits[].step` 仅校验为“存在”：不能保证是事件的实际载体步骤；本次强制 kind + 载体字段 + 值一致。
- 强行把 topic 的 step 当 service step 校验：当前 `cap.services` 没有 topic 类型 step，topic 唯一发布点是 page action 的 `broadcasts` 步骤；若强制 service step，topic 审计无法绑定。
- 本轮把 `audit_log` 补成 `data.tables` / `data.storage` 实体与 writer：改动面跨 data 层、query/service/DDL，超出本次 access 契约改造范围；列为下方缺口。

## 改造后仍缺的约束（后续硬化）

### P0（核心承诺目前没有机器闭环）

1. **`records` 字段没有来源映射，event payload 撑不起 required 8 字段**：现有 queue/topic payload 只有业务字段，缺 `event_id/action/target_type/result/request_id/actor_id` 等；`audits[]` 也没有字段来源声明。风险是 writer 只能硬编码凑字段。建议增加 `fields: [{field, source}]`，来源限定 event payload / step output / ctx / literal，并校验 required 全覆盖、类型与 nullable。
2. **审计覆盖从旧 23 条坍缩到 3 条，且没有覆盖底线**：旧 access 覆盖 account/auth/verification/token/dictionary/attachment 等 23 个事件，新结构只绑定实际存在的 2 个业务载体（`token_issued`、`notify_deleted`）加 1 个 topic（`account_deleted`）。`audits` 只有 `min_items: 1`，只校验已写条目的有效性，不校验“哪些 operation 必须审计”。风险是敏感写操作可以静默无审计。建议加覆盖规则（如 `POST/PATCH/DELETE` 且 `auth=Bearer` 必须命中 audit；`auth=None` 的 login/verification 单独必审）与不倒退基线。
3. **`storage` 与 `data.tables` / `data.storage` 脱节**：`audit_log` 只在 access 内出现，`contracts/data` 没有该表契约、没有 storage 条目、没有 owner module 与写 query/service；`records.required/optional/forbidden` 未与列名/类型/nullable 对账；旧 `engine/status/mode: append_only` 已删，append-only 只剩 `do_not` 文本。建议补 `data.tables.audit_log` + `data.storage.tables.postgres.webseed.audit_log`，再做 access↔data 对账；或将 storage.tables 的 `table` 明确限定为 `data.tables.*` 并校验存在性。
4. **“审计失败只记日志、不影响业务”仅剩散文**：旧 failure 字段删除后，没有机器字段约束 writer 不得进入业务事务、不得进 `step.errors`；`platform.logs` 没有审计失败字段，`platform.monitoring` 没有审计失败指标/告警，`platform.quality` 没有注入审计写失败的负向验收。建议在 access 增 `on_write_failure: log_only`、在 logs/monitoring/quality 补字段与负向测试。
5. **`limits` 缺窗口/算法参数**：只有 `count`，没有 `window_seconds`，`window_seconds` 配置已随旧限流档删除；middleware 只写“滑动窗口”，计数没有时间单位，`600/60/10` 无法实现或验收。建议 limits 增 `window_seconds` 或引用配置，middleware 的 algorithm/fail_mode/headers/error 结构化。
6. **`limits` 是协议契约文件级，不是路由级**：如 `cap.protocols.http.auth` 的 9 个 operation（5 个 auth=None、4 个 Bearer）共用一组限额，无法表达旧 `login=10`、`verification_send=5`、`token_verify=120` 的差异；`account` 在 auth=None 入口没有身份，`token/session/device` 无明确定义来源，多 kind 同时命中的组合规则（AND / 最严）未定义。建议支持 operation 全限定 ID 或 `operation/path+method`，逐 kind 定义 key 来源与组合语义。
7. **429 / `COMMON_RATE_LIMITED` 无法在 HTTP operation 中表达**：36 个 operation 没有一个声明 429；`http-errors` 要求非 2xx 错误属于文件 `owner_module` 码表，而 `COMMON_RATE_LIMITED` 属 base，声明 429 会被拒；平台基线状态不再自动注入，OpenAPI 也没有 429。运行时限流会返回 429，但契约/客户端无法表达。建议为被 limits 覆盖的 operation 注入 429 + `Retry-After` + `X-RateLimit-*`，或放行 base 平台错误。

### P1（语义/可达性/安全缺口）

8. **topic/cron 没有真正的服务端审计触发点**：topic publisher 目前只能是 page action，前端广播不保证 API-only 调用产生；`account_delete_broadcast` 与 `account_delete` 在 UI 删除时可能重复。cron 目前没有 `cron_start/cron_stop` step（只有 `platform.inits.backend.start_*`），所以当前 audits 没有 cron 条目，checker 只支持未来出现 cron step 的场景。建议 cron 审计锚定 handler service 的首步，topic 改服务端 sink 或从 audits 移除。
9. **只在成功路径触发**：三条 audit 的 step 都在成功末尾，事件只在成功时发出，`result` 的失败取值、`before/after` 的来源均无载体；queue 重试（max_attempts:3）没有幂等/去重键，可能重复审计。建议声明触发时机与 result 枚举，补失败审计入口或明确只记成功，加唯一键。
10. **审计 writer 不明**：queue 绑定的是 emitter step（issue.emit_issued、delete.notify_deleted），不是审计消费 writer；`notify_deleted` 是业务 command，`token_issued` 的 consumer `record_issued` 才自称记录审计，但全仓无 audit consumer/query/table。建议区分 trigger 与 writer/sink，或明确平台 audit writer 的消费点。
11. **forbidden 与 payload/实体敏感度不对齐**：forbidden 是 snake_case 字段名，`token_issued.payload.account` 是整实体（含 nickname pii、auth 凭据关系）；没有规则把 forbidden 应用到 payload/step 输入/record 来源，也没有复用 `sensitivity: pii|secret`。建议按路径/值模式定义 forbidden，并对 record 来源做敏感字段闭包校验。
12. **限流链位置与计数存储未契约化**：chain 中 `rate_limit` 在 `authentication`/`authorization` 之后，Bearer 无效令牌在认证阶段就 401，永远到不了限流点；计数器存储（Redis key/窗口原子性/失败关闭）没有契约载体，多 kind 的响应头取哪个未定义。建议 ip/global 前置、account/identifier 后置，声明计数器存储与组合规则。
13. **唯一性/成员/可达性校验不全**：未禁止同一 event 绑定多条 audit、同一 step 绑定多条 audit，也未显式校验 queue `emitted_by`/cron `start_by` 成员（依赖其他规则的间接校验）；step 在业务链上的可达性没有 audit 专属校验。建议补 `(event, step)` 唯一与成员关系对账。
14. **append-only / retention 非机器约束**：`retention_days` 只在文本中引用，没有 audit purge cron/query；`storage.tables` 没有 mode/status/engine，append-only 无法校验；`data.tables._base` 的 `updated_at/deleted_at` 与 append-only 冲突。建议 storage tables 声明 `mode: append_only`，禁 update/delete query，补保留期清理任务与配置对账。
15. **限流覆盖无底线 / 非 HTTP 协议**：不要求每个 `cap.protocols.*` 至少一条 limits（当前 5/5 是手写），且 checker 接受任意 `cap.protocols.*` 但只认 HTTP middleware。建议加覆盖规则并把 protocol 限定为有对应限流机制的协议。

### P2（可观测性/读路径）

16. **可观测性与验收缺失**：monitoring 无 rate-limit reject / audit failure 指标与告警；logs 无 audit 失败字段；quality/scenarios 无 429 与审计失败负向场景。
17. **审计读路径缺失**：RBAC 已有 `audit_read` 权限与 `auditor` 角色，但没有 audit query/entity/protocol/page 消费它。

## 影响

- 生成物变化：`apps/api/internal/generated/{config_gen,errors_gen}.go`、`apps/web/admin/src/generated/errors.ts`、`apps/web/packages/api-client/src/generated/operations.ts`、`docs/contracts/generated/{errors,http-routes,lineage,rule-tests}.md`；`apps/web/admin/src/shared/locales/{en,zh-CN}.json` 手删审计失败文案；
- `make contract-check`、`make gen-check`、`make gen-rule-tests-check`、`make check-rule-ids`、`make check-docs`、`go test ./...`（scripts/cmd 与 apps/api）、前端 typecheck/unit 测试均通过；
- 旧 ADR 中关于 `platform.access` 的旧字段/旧 rule ID 不再有效，以本 ADR 与现行契约为准。
