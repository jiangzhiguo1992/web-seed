# 事故响应

> **状态：延期。** `platform.monitoring` 契约尚未实现，本手册待监控与告警落地后启用；以下内容仅作后续设计参考。

## 触发

`platform.monitoring` 的告警触发时使用本手册：`high_error_rate`（快速燃烧）与 `latency_degraded`（慢速燃烧）。

## 步骤

1. 确认告警对应的环境、SLI 与时间窗口；记录 `request_id` 与 `trace_id`。
2. 查 `http_requests_total` / `http_request_duration_seconds` 的 `route`/`status` 维度，定位受影响端点。
3. 查 `db_query_duration_seconds` / `db_errors_total`，区分应用错误与数据库错误。
4. 若最近有发布，先回滚到上一个通过 `make contract-compat` 的版本；回滚前确认迁移可逆。
5. 错误预算燃烧超过阈值时，冻结非必要变更，直到 `fast_burn` 回落。
6. 事故结束后补 ADR 或 playbook 更新，并把新告警/阈值写回 `platform.monitoring`。

## 禁止

- 不要在未确认影响面时直接重启数据库。
- 不要把审计日志或 PII 粘进事故记录；只记录 `request_id`、`trace_id` 与错误码。
