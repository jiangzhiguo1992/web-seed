# 契约血缘

> 由 `make gen-graph` 生成，禁止手写；`make gen-graph-check` 校验是否最新。
> 当前覆盖：`plug.configs` 参数与计划应用位置（来自参数 `applies_to`）。

## 参数 → 应用位置

| 参数 | kind | persist | applies_to |
|---|---|---|---|
| `plug.configs.backend.observability.tracing.default_sampling_ratio` | number | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.observability.tracing.error_sampling_ratio` | number | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.observability.tracing.parent_based` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.operations.backup.postgres.retention_days` | integer | public | `plug.operations.backup` |
| `plug.configs.backend.operations.backup.postgres.rpo_minutes` | integer | public | `plug.operations.backup` |
| `plug.configs.backend.operations.backup.postgres.rto_minutes` | integer | public | `plug.operations.backup` |
| `plug.configs.backend.operations.backup.postgres.schedule` | string | public | `plug.operations.backup` |
| `plug.configs.backend.operations.quality.coverage_api_line` | integer | public | `plug.quality` |
| `plug.configs.backend.operations.quality.coverage_web_line` | integer | public | `plug.quality` |
| `plug.configs.backend.protocols.http.cors.allow_credentials` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.cors.allowed_methods` | list | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.cors.max_age_seconds` | integer | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.deprecation.min_window_days` | integer | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.limits.body_bytes` | bytes | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.limits.header_bytes` | bytes | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.limits.upload_bytes` | bytes | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.security_headers.hsts_include_subdomains` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.security_headers.hsts_max_age_seconds` | integer | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.external_call_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.handler_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.idle_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.read_header_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.read_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.shutdown_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.server.write_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.protocols.http.tls.min_version` | string | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.runtime.account_notify_timeout` | duration | public | `biz.services.account` |
| `plug.configs.backend.runtime.app_env` | string | public | `plug.env` |
| `plug.configs.backend.runtime.database_conn_max_idle_time` | duration | public | `data.storage` |
| `plug.configs.backend.runtime.database_conn_max_lifetime` | duration | public | `data.storage` |
| `plug.configs.backend.runtime.database_max_conns` | integer | public | `data.storage` |
| `plug.configs.backend.runtime.database_max_idle_conns` | integer | public | `data.storage` |
| `plug.configs.backend.runtime.http_addr` | string | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.runtime.log_level` | string | public | `plug.logs` |
| `plug.configs.backend.security.audit.retention_days` | integer | public | `plug.access` |
| `plug.configs.backend.security.auth.access_ttl` | duration | public | `biz.services.auth`, `biz.services.token` |
| `plug.configs.backend.security.auth.issuer` | string | public | `biz.services.token` |
| `plug.configs.backend.security.auth.refresh_rotation` | boolean | public | `biz.services.token` |
| `plug.configs.backend.security.auth.refresh_ttl` | duration | public | `biz.services.auth`, `biz.services.token` |
| `plug.configs.backend.security.auth.reuse_detection` | boolean | public | `biz.services.token`, `view.flows.auth` |
| `plug.configs.backend.security.mfa.enrollment_required` | boolean | public | `biz.services.auth` |
| `plug.configs.backend.security.mfa.recovery_codes` | integer | public | `biz.services.auth` |
| `plug.configs.backend.security.mfa.verify_first` | boolean | public | `biz.services.auth` |
| `plug.configs.backend.security.password.breach_check` | boolean | public | `biz.services.auth` |
| `plug.configs.backend.security.password.lockout` | duration | public | `biz.services.auth` |
| `plug.configs.backend.security.password.max_attempts` | integer | public | `biz.services.auth` |
| `plug.configs.backend.security.password.min_length` | integer | public | `biz.services.auth`, `view.flows.auth` |
| `plug.configs.backend.security.password.require_mixed_case` | boolean | public | `biz.services.auth`, `view.flows.auth` |
| `plug.configs.backend.security.session.absolute_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.session.device_binding` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.session.idle_timeout` | duration | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.session.max_concurrent` | integer | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.session.revoke_on_password_change` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.session.revoke_on_role_change` | boolean | public | `plug.protocol.http.middleware` |
| `plug.configs.backend.security.verification.code_length` | integer | public | `biz.services.verification` |
| `plug.configs.backend.security.verification.max_attempts` | integer | public | `biz.services.verification` |
| `plug.configs.backend.security.verification.ttl` | duration | public | `biz.services.verification` |
| `plug.configs.frontend.security.token.access_storage` | string | public | `view.flows.auth`, `view.pages.login` |
| `plug.configs.frontend.security.token.refresh_storage` | string | public | `view.flows.auth`, `view.pages.login` |
| `plug.configs.remote.runtime.maintenance_enabled` | boolean | public | `plug.protocol.http.middleware` |

## 应用位置 → 参数

| 应用位置 | 参数 |
|---|---|
| `biz.services.account` | `plug.configs.backend.runtime.account_notify_timeout` |
| `biz.services.auth` | `plug.configs.backend.security.auth.access_ttl`, `plug.configs.backend.security.auth.refresh_ttl`, `plug.configs.backend.security.mfa.enrollment_required`, `plug.configs.backend.security.mfa.recovery_codes`, `plug.configs.backend.security.mfa.verify_first`, `plug.configs.backend.security.password.breach_check`, `plug.configs.backend.security.password.lockout`, `plug.configs.backend.security.password.max_attempts`, `plug.configs.backend.security.password.min_length`, `plug.configs.backend.security.password.require_mixed_case` |
| `biz.services.token` | `plug.configs.backend.security.auth.access_ttl`, `plug.configs.backend.security.auth.issuer`, `plug.configs.backend.security.auth.refresh_rotation`, `plug.configs.backend.security.auth.refresh_ttl`, `plug.configs.backend.security.auth.reuse_detection` |
| `biz.services.verification` | `plug.configs.backend.security.verification.code_length`, `plug.configs.backend.security.verification.max_attempts`, `plug.configs.backend.security.verification.ttl` |
| `data.storage` | `plug.configs.backend.runtime.database_conn_max_idle_time`, `plug.configs.backend.runtime.database_conn_max_lifetime`, `plug.configs.backend.runtime.database_max_conns`, `plug.configs.backend.runtime.database_max_idle_conns` |
| `plug.access` | `plug.configs.backend.security.audit.retention_days` |
| `plug.env` | `plug.configs.backend.runtime.app_env` |
| `plug.logs` | `plug.configs.backend.runtime.log_level` |
| `plug.operations.backup` | `plug.configs.backend.operations.backup.postgres.retention_days`, `plug.configs.backend.operations.backup.postgres.rpo_minutes`, `plug.configs.backend.operations.backup.postgres.rto_minutes`, `plug.configs.backend.operations.backup.postgres.schedule` |
| `plug.protocol.http.middleware` | `plug.configs.backend.observability.tracing.default_sampling_ratio`, `plug.configs.backend.observability.tracing.error_sampling_ratio`, `plug.configs.backend.observability.tracing.parent_based`, `plug.configs.backend.protocols.http.cors.allow_credentials`, `plug.configs.backend.protocols.http.cors.allowed_methods`, `plug.configs.backend.protocols.http.cors.max_age_seconds`, `plug.configs.backend.protocols.http.deprecation.min_window_days`, `plug.configs.backend.protocols.http.limits.body_bytes`, `plug.configs.backend.protocols.http.limits.header_bytes`, `plug.configs.backend.protocols.http.limits.upload_bytes`, `plug.configs.backend.protocols.http.security_headers.hsts_include_subdomains`, `plug.configs.backend.protocols.http.security_headers.hsts_max_age_seconds`, `plug.configs.backend.protocols.http.server.external_call_timeout`, `plug.configs.backend.protocols.http.server.handler_timeout`, `plug.configs.backend.protocols.http.server.idle_timeout`, `plug.configs.backend.protocols.http.server.read_header_timeout`, `plug.configs.backend.protocols.http.server.read_timeout`, `plug.configs.backend.protocols.http.server.shutdown_timeout`, `plug.configs.backend.protocols.http.server.write_timeout`, `plug.configs.backend.protocols.http.tls.min_version`, `plug.configs.backend.runtime.http_addr`, `plug.configs.backend.security.session.absolute_timeout`, `plug.configs.backend.security.session.device_binding`, `plug.configs.backend.security.session.idle_timeout`, `plug.configs.backend.security.session.max_concurrent`, `plug.configs.backend.security.session.revoke_on_password_change`, `plug.configs.backend.security.session.revoke_on_role_change`, `plug.configs.remote.runtime.maintenance_enabled` |
| `plug.quality` | `plug.configs.backend.operations.quality.coverage_api_line`, `plug.configs.backend.operations.quality.coverage_web_line` |
| `view.flows.auth` | `plug.configs.backend.security.auth.reuse_detection`, `plug.configs.backend.security.password.min_length`, `plug.configs.backend.security.password.require_mixed_case`, `plug.configs.frontend.security.token.access_storage`, `plug.configs.frontend.security.token.refresh_storage` |
| `view.pages.login` | `plug.configs.frontend.security.token.access_storage`, `plug.configs.frontend.security.token.refresh_storage` |
