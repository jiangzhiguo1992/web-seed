# 0043 审计记录字段的赋值链与验收场景覆盖校验

> **2026-12-18 后续变更**：scenario 契约、场景投影与验收执行链已整体移除；本文仅保留历史记录，现行约定见 [ADR 0063](0063-remove-scenario-contracts-and-move-build.md)。

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：[0042](0042-platform-env-logs-access-records-and-full-ids.md)、`contracts/_meta/platform.access.yaml`、`contracts/platform/access.yaml`、`contracts/capabilities/services/audit.yaml`、`contracts/data/queries/audit.yaml`、`contracts/scenarios/tables/audit.yaml`、`contracts/scenarios/protocols/http/audit.yaml`、`scripts/cmd/internal/check/access.go`、`scripts/cmd/internal/check/access_record_paths_test.go`

## 深挖结论

1. **运行时侧尚无审计采集实现**：`apps/api` 中除生成模型外，没有任何非生成代码引用 `audit_backend_log`、`audit_frontend_log`、`AuditEvent`、`AuditReportInput` 或 `audit_event`；HTTP 入口没有 `audits` 中间件，也没有审计写入器、上报接口读取或队列消费者。因此原先新增的 33 个 backend 字段与 31 个 frontend 字段在运行时并没有真实赋值路径。该缺口不能靠契约校验补出，`platform.quality.must_test.audit_failure_isolated` 仍为 planned。本次不伪造运行时实现；后续实现审计中间件/写入器时必须按本 ADR 的字段链落地。
2. **契约内字段链已闭合**：`storage.records` 的全部 required/optional 字段已存在于对应审计表列、entity 字段、insert 查询参数与 `tables[].columns`、`AuditEvent` / `AuditReportInput` schema、service 写入 step input、`scenario.tables.audit` 场景、`scenario.protocols.http.audit` 上报场景，以及生成 Go 模型与 SQL DDL。
3. **frontend.actor_id 是认证注入字段**：它不出现在 `AuditReportInput`，由 `report` 的 `prepare_record` 用认证 `account_id` 生成后再写入审计表；`AuditReportInput` 的 30 个属性恰好等于 `storage.records.frontend` 去掉 `actor_id`，场景 expected row 必须覆盖 `actor_id`，上报 body 不要求覆盖它。
4. **原有场景校验有覆盖盲区**：`scenario.tables` 只校验输入不含未知参数、非空参数齐全，且 `expect.db.added` 行的列存在；optional 字段及 expected row 漏字段不会被发现，所以新增字段可能从验收场景中悄悄漏掉。

## 决策

1. 在 `platform.access` 的 `_meta` 增加 `access-record-wiring` 规则：要求 `storage.records.backend` 与 `AuditEvent`、`storage.records.frontend` 与 `AuditReportInput`（扣除认证注入的 `actor_id`）字段一一对应；`required` 字段在 schema 中必须 `required: true`，`optional` 字段必须 `nullable: true` 且不 required；insert 查询的 param 与 `tables[].columns` 必须精确覆盖 records 字段（除 `ctx`、`id` 外无缺少无多出）；service 写入 step input 必须为每个 records 字段提供来源赋值（backend 引用 `params.record.<field>`，frontend 引用 `params.input.<field>`，`actor_id` 由认证注入）。
2. 在 `_meta/platform.access.yaml` 增加 `access-record-scenario` 规则：每一端至少有一条正向的 insert 查询表场景；该场景 `input` 与 `expect.db.added` 行必须覆盖该端全部 required 与 optional records 字段。前端上报的协议场景 `when.body` 必须覆盖除 `actor_id` 外的全部 frontend records 字段，expected row 必须覆盖全部 frontend fields。字段不满足时 `make contract-check` 直接报错。
3. 增加 [access_record_paths_test.go](../../scripts/cmd/internal/check/access_record_paths_test.go) 的负向用例：逐项破坏 schema 属性、service input 赋值、query param、required 标志、表场景 input/expected row、协议场景 body/expected row，确认新规则确实触发；另断言生成模型 `model_gen.go` 的 JSON 字段与 `schema.sql` DDL 均包含每个 records 字段。
4. 新增本 ADR 并在 ADR 0042 顶部标注后续关系；`rule_ids_gen.go` 与 `rule-tests.md` 重新生成，两个新规则都有直接测试引用。

## 后果

- 以后在 `storage.records.backend` / `storage.records.frontend` 增加或重命名字段时，必须同时补齐 schema、insert 查询、service step 赋值、场景与生成模型；任何一环遗漏都会被 `make contract-check` / `go test` 拒绝。
- 运行时采集缺失是已知且未掩盖的风险：在审计中间件、`audit_event` 生产者、前端上报处理器与写入实现落地前，「字段已定义、场景已覆盖」不等于「运行时已采集」。
