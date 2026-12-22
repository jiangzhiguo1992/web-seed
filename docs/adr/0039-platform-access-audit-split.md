# 0039 platform.access 审计瘦身、页面 action 绑定与前后端审计落表拆分

> 2026-12-16 修订：[ADR 0042](0042-platform-env-logs-access-records-and-full-ids.md) 把 `storage.records` 按 `backend` / `frontend` 分组并各自定制 required/optional/forbidden，同时扩展两张审计表字段；本文关于单一 `storage.records` 的描述仅作历史记录。

- 状态：Accepted（2026-12-15 已实施）
- 日期：2026-12-15
- 关联：[0038](0038-platform-access-api-level-audit.md)、`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/access.go`、`contracts/data/tables/audit_backend_log.yaml`、`contracts/data/tables/audit_frontend_log.yaml`、`contracts/data/entities/audit_backend_log.yaml`、`contracts/data/entities/audit_frontend_log.yaml`、`contracts/data/queries/audit.yaml`、`contracts/capabilities/services/audit.yaml`
- 本文取代 0035 / 0036 / 0038 中关于 `audits[].fields`、`audits.frontend[].protocol`、`interval_seconds`、`batch_size`、`limits[].kind` 的 `token`/`session` 与 `audit_log` 单表的约定。

## 1. audits 字段收口

- `audits.backend[]` 与 `audits.frontend[]` 的 item 删除 `fields`。
  - 删除 `_meta/platform.access.yaml` 的 `fields` 定义与 `access-audit-fields` 规则。
  - checker 删除字段来源映射校验（`ctx.*` / `protocol.*` / `request.*` / `input.*` / `literal.*`）、`loadAccessSchemas` 与 protocol request schema 解析。
  - `storage.records` 的 required/optional/forbidden 仍保留，继续约束两张审计表的列形状。
- `audits.frontend[]` 删除 `protocol`、`interval_seconds`、`batch_size`；`protocol` 改为单值 string `action`。
  - `action` 是具体到 step 的页面动作 step ID：`feature.pages.<page>.actions.<action>.steps.<step>`，必填。
  - `action` 必须存在，且必须是广播该 audit `event` topic 的 `kind=broadcasts` step；同一 action 不得被多条 frontend 审计重复引用（checker 报 `access-audit`）。
  - 统计周期/批量上报属于 `feature.topics` 的后续议题，本轮不在 access 定义。
- `audits.backend[].protocol` 不得被多条 backend 重复引用；`access-audit` 规则文本同步。
- `access-coverage` 的豁免按 service + method 判断：`cap.services.audit.services.Report` 的 POST operation 豁免，其余非 GET operation 必须被 `audits.backend[].protocol` 覆盖。

## 2. limits.kind

- `limits[].kind` 枚举与 checker 白名单同步删除 `token`、`session`，只保留 `global` / `ip` / `account` / `device`。
- `_meta` 规则文本、报错文本与 `platform.protocol.http.middleware` 的 `rate_limit` 描述同步。

## 3. 前后端审计落表拆分

- `data.tables.audit_log` 改名为 `data.tables.audit_backend_log`（文件 `contracts/data/tables/audit_backend_log.yaml`），供 `audits.backend[].table` 使用。
- 新增 `data.tables.audit_frontend_log`（文件 `contracts/data/tables/audit_frontend_log.yaml`），供 `audits.frontend[].table` 使用。
- 两张表各自新增同名 `data.entities.*` 实体（`auditBackendLog` / `auditFrontendLog`）、`insert_audit_backend_log` / `insert_audit_frontend_log` 写查询（同一 `data.queries.audit` 查询集）、唯一索引 `uq_audit_backend_log_event_request` / `uq_audit_frontend_log_event_request`、`data.storage` 条目、`platform.registry` 与 `contracts/index.yaml` 登记。
- `cap.services.audit.services.Record` 的写入步骤改为 `insert_audit_backend_log`；`report` 的写入步骤改为 `insert_audit_frontend_log`。
- `scenario.tables.audit` 拆为 `insert_audit_backend_log` 与 `insert_audit_frontend_log` 两条正向场景；`scenario.protocols.http.audit` 的写表改为 `audit_frontend_log`。
- `platform.access.storage.tables` 拆成 `audit_backend_log` 与 `audit_frontend_log` 两个条目，`used_by` 分别精确对应 backend / frontend 审计项。
- checker 要求 `audits.backend[].table` 为 `audit_backend_log`、`audits.frontend[].table` 为 `audit_frontend_log`。
- 新旧命名不兼容：`audit_log`、`insert_audit_log`、`uq_audit_log_event_request` 不再保留。

## 4. 校验

`make contract-check`、`make gen`、`make gen-check`、`make check-rule-ids`、`go test ./...`（scripts/cmd）通过。历史 ADR 中的旧字段/旧表名描述以本文为准。

## 5. 边界复核（2026-12-15）

- 同一 `frontend.action` 被多条 `audits.frontend` 重复引用时，`access-audit` 报错；`action` 是单值 string，数组和旧的 `actions` 字段都会被拒绝。
- `action` 必须解析到存在的 page / action / step，且该 step 必须是广播同一 `event` topic 的 `kind=broadcasts` step；只写到 action 不带 step 的引用被拒绝。
- `audits.backend[].table` 固定为 `audit_backend_log`，`audits.frontend[].table` 固定为 `audit_frontend_log`，跨端复用被 `access-audit` 拒绝；`storage.tables[].used_by` 仍逐项双向对账。
- `access-coverage` 的豁免收紧为 `cap.services.audit.services.Report` 的 **POST** operation；同 service 的其他 method 不豁免，必须被 backend protocol 覆盖。
