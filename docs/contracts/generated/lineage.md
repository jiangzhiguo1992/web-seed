# 契约血缘

> 由 `make gen-graph` 生成，禁止手写；`make gen-graph-check` 校验是否最新。
> 当前覆盖：`platform.configs` 参数与消费契约（来自参数 `used_by`）。

## 参数 → 消费契约

| 参数 | kind | persist | used_by |
|---|---|---|---|
| `platform.configs.backend.observability.tracing.default_sampling_ratio` | number | public | `platform.http.middleware` |
| `platform.configs.backend.observability.tracing.error_sampling_ratio` | number | public | `platform.http.middleware` |
| `platform.configs.backend.observability.tracing.parent_based` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.operations.backup.postgres.retention_days` | integer | public |  |
| `platform.configs.backend.operations.backup.postgres.rpo_minutes` | integer | public |  |
| `platform.configs.backend.operations.backup.postgres.rto_minutes` | integer | public |  |
| `platform.configs.backend.operations.backup.postgres.schedule` | string | public |  |
| `platform.configs.backend.operations.quality.coverage_api_line` | integer | public | `platform.quality` |
| `platform.configs.backend.operations.quality.coverage_web_line` | integer | public | `platform.quality` |
| `platform.configs.backend.operations.slo.error_budget.fast_burn` | number | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.error_budget.slow_burn` | number | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.http_availability.objective` | number | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.http_availability.window` | duration | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.http_latency.objective` | number | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.http_latency.threshold` | duration | public | `platform.observability.monitoring` |
| `platform.configs.backend.operations.slo.http_latency.window` | duration | public | `platform.observability.monitoring` |
| `platform.configs.backend.protocols.http.cors.allow_credentials` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.cors.allowed_headers` | list | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.cors.allowed_methods` | list | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.cors.exposed_headers` | list | public | `platform.http.middleware`, `platform.http.response` |
| `platform.configs.backend.protocols.http.cors.max_age_seconds` | integer | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.deprecation.min_window_days` | integer | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.limits.body_bytes` | bytes | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.limits.header_bytes` | bytes | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.limits.upload_bytes` | bytes | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.security_headers.hsts_include_subdomains` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.security_headers.hsts_max_age_seconds` | integer | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.external_call_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.handler_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.idle_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.read_header_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.read_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.shutdown_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.server.write_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.protocols.http.tls.min_version` | string | public | `platform.http.middleware` |
| `platform.configs.backend.runtime.account_notify_endpoint` | string | public | `cap.services.account` |
| `platform.configs.backend.runtime.account_notify_timeout` | duration | public | `cap.services.account` |
| `platform.configs.backend.runtime.app_env` | string | public | `platform.environments` |
| `platform.configs.backend.runtime.auth_verification_secret` | string | encrypted | `cap.services.verification` |
| `platform.configs.backend.runtime.database_conn_max_idle_time` | duration | public | `data.storage` |
| `platform.configs.backend.runtime.database_conn_max_lifetime` | duration | public | `data.storage` |
| `platform.configs.backend.runtime.database_max_conns` | integer | public | `data.storage` |
| `platform.configs.backend.runtime.database_max_idle_conns` | integer | public | `data.storage` |
| `platform.configs.backend.runtime.database_url` | string | sensitive | `data.storage` |
| `platform.configs.backend.runtime.http_addr` | string | public | `platform.http.middleware` |
| `platform.configs.backend.runtime.http_cors_origins` | string | public | `platform.http.middleware` |
| `platform.configs.backend.runtime.jwt_secret` | string | encrypted | `cap.services.token` |
| `platform.configs.backend.runtime.log_level` | string | public | `platform.observability.log_fields` |
| `platform.configs.backend.runtime.object_storage_access_key` | string | encrypted | `cap.services.attachment` |
| `platform.configs.backend.runtime.object_storage_bucket` | string | public | `cap.services.attachment` |
| `platform.configs.backend.runtime.object_storage_endpoint` | string | public | `cap.services.attachment` |
| `platform.configs.backend.runtime.object_storage_secret_key` | string | encrypted | `cap.services.attachment` |
| `platform.configs.backend.runtime.otel_exporter` | string | public | `platform.http.middleware`, `platform.observability.monitoring` |
| `platform.configs.backend.runtime.otel_exporter_otlp_endpoint` | string | public | `platform.http.middleware`, `platform.observability.monitoring` |
| `platform.configs.backend.runtime.redis_url` | string | public | `data.storage` |
| `platform.configs.backend.security.audit.retention_days` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.auth.access_ttl` | duration | public | `cap.services.auth`, `cap.services.token` |
| `platform.configs.backend.security.auth.issuer` | string | public | `cap.services.token` |
| `platform.configs.backend.security.auth.refresh_rotation` | boolean | public | `cap.services.token` |
| `platform.configs.backend.security.auth.refresh_ttl` | duration | public | `cap.services.auth`, `cap.services.token` |
| `platform.configs.backend.security.auth.reuse_detection` | boolean | public | `cap.services.token`, `feature.flows.auth` |
| `platform.configs.backend.security.mfa.enrollment_required` | boolean | public | `cap.services.auth` |
| `platform.configs.backend.security.mfa.recovery_codes` | integer | public | `cap.services.auth` |
| `platform.configs.backend.security.mfa.verify_first` | boolean | public | `cap.services.auth` |
| `platform.configs.backend.security.password.breach_check` | boolean | public | `cap.services.auth` |
| `platform.configs.backend.security.password.lockout` | duration | public | `cap.services.auth` |
| `platform.configs.backend.security.password.max_attempts` | integer | public | `cap.services.auth` |
| `platform.configs.backend.security.password.min_length` | integer | public | `cap.services.auth`, `feature.flows.auth` |
| `platform.configs.backend.security.password.require_mixed_case` | boolean | public | `cap.services.auth`, `feature.flows.auth` |
| `platform.configs.backend.security.rate_limit.list.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.list.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.login.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.login.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.token_refresh.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.token_refresh.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.token_verify.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.token_verify.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.verification_send.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.verification_send.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.verification_verify.requests` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.rate_limit.verification_verify.window_seconds` | integer | public | `platform.security.access` |
| `platform.configs.backend.security.roles.max_inheritance_depth` | integer | public | `platform.security.rbac` |
| `platform.configs.backend.security.session.absolute_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.security.session.device_binding` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.security.session.idle_timeout` | duration | public | `platform.http.middleware` |
| `platform.configs.backend.security.session.max_concurrent` | integer | public | `platform.http.middleware` |
| `platform.configs.backend.security.session.revoke_on_password_change` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.security.session.revoke_on_role_change` | boolean | public | `platform.http.middleware` |
| `platform.configs.backend.security.verification.code_length` | integer | public | `cap.services.verification` |
| `platform.configs.backend.security.verification.max_attempts` | integer | public | `cap.services.verification` |
| `platform.configs.backend.security.verification.ttl` | duration | public | `cap.services.verification` |
| `platform.configs.frontend.security.token.access_storage` | string | public | `feature.flows.auth`, `feature.pages.login` |
| `platform.configs.frontend.security.token.refresh_storage` | string | public | `feature.flows.auth`, `feature.pages.login` |

## 契约 → 参数

| 契约 | 参数 |
|---|---|
| `cap.services.account` | `platform.configs.backend.runtime.account_notify_endpoint`, `platform.configs.backend.runtime.account_notify_timeout` |
| `cap.services.attachment` | `platform.configs.backend.runtime.object_storage_access_key`, `platform.configs.backend.runtime.object_storage_bucket`, `platform.configs.backend.runtime.object_storage_endpoint`, `platform.configs.backend.runtime.object_storage_secret_key` |
| `cap.services.auth` | `platform.configs.backend.security.auth.access_ttl`, `platform.configs.backend.security.auth.refresh_ttl`, `platform.configs.backend.security.mfa.enrollment_required`, `platform.configs.backend.security.mfa.recovery_codes`, `platform.configs.backend.security.mfa.verify_first`, `platform.configs.backend.security.password.breach_check`, `platform.configs.backend.security.password.lockout`, `platform.configs.backend.security.password.max_attempts`, `platform.configs.backend.security.password.min_length`, `platform.configs.backend.security.password.require_mixed_case` |
| `cap.services.token` | `platform.configs.backend.runtime.jwt_secret`, `platform.configs.backend.security.auth.access_ttl`, `platform.configs.backend.security.auth.issuer`, `platform.configs.backend.security.auth.refresh_rotation`, `platform.configs.backend.security.auth.refresh_ttl`, `platform.configs.backend.security.auth.reuse_detection` |
| `cap.services.verification` | `platform.configs.backend.runtime.auth_verification_secret`, `platform.configs.backend.security.verification.code_length`, `platform.configs.backend.security.verification.max_attempts`, `platform.configs.backend.security.verification.ttl` |
| `data.storage` | `platform.configs.backend.runtime.database_conn_max_idle_time`, `platform.configs.backend.runtime.database_conn_max_lifetime`, `platform.configs.backend.runtime.database_max_conns`, `platform.configs.backend.runtime.database_max_idle_conns`, `platform.configs.backend.runtime.database_url`, `platform.configs.backend.runtime.redis_url` |
| `feature.flows.auth` | `platform.configs.backend.security.auth.reuse_detection`, `platform.configs.backend.security.password.min_length`, `platform.configs.backend.security.password.require_mixed_case`, `platform.configs.frontend.security.token.access_storage`, `platform.configs.frontend.security.token.refresh_storage` |
| `feature.pages.login` | `platform.configs.frontend.security.token.access_storage`, `platform.configs.frontend.security.token.refresh_storage` |
| `platform.environments` | `platform.configs.backend.runtime.app_env` |
| `platform.http.middleware` | `platform.configs.backend.observability.tracing.default_sampling_ratio`, `platform.configs.backend.observability.tracing.error_sampling_ratio`, `platform.configs.backend.observability.tracing.parent_based`, `platform.configs.backend.protocols.http.cors.allow_credentials`, `platform.configs.backend.protocols.http.cors.allowed_headers`, `platform.configs.backend.protocols.http.cors.allowed_methods`, `platform.configs.backend.protocols.http.cors.exposed_headers`, `platform.configs.backend.protocols.http.cors.max_age_seconds`, `platform.configs.backend.protocols.http.deprecation.min_window_days`, `platform.configs.backend.protocols.http.limits.body_bytes`, `platform.configs.backend.protocols.http.limits.header_bytes`, `platform.configs.backend.protocols.http.limits.upload_bytes`, `platform.configs.backend.protocols.http.security_headers.hsts_include_subdomains`, `platform.configs.backend.protocols.http.security_headers.hsts_max_age_seconds`, `platform.configs.backend.protocols.http.server.external_call_timeout`, `platform.configs.backend.protocols.http.server.handler_timeout`, `platform.configs.backend.protocols.http.server.idle_timeout`, `platform.configs.backend.protocols.http.server.read_header_timeout`, `platform.configs.backend.protocols.http.server.read_timeout`, `platform.configs.backend.protocols.http.server.shutdown_timeout`, `platform.configs.backend.protocols.http.server.write_timeout`, `platform.configs.backend.protocols.http.tls.min_version`, `platform.configs.backend.runtime.http_addr`, `platform.configs.backend.runtime.http_cors_origins`, `platform.configs.backend.runtime.otel_exporter`, `platform.configs.backend.runtime.otel_exporter_otlp_endpoint`, `platform.configs.backend.security.session.absolute_timeout`, `platform.configs.backend.security.session.device_binding`, `platform.configs.backend.security.session.idle_timeout`, `platform.configs.backend.security.session.max_concurrent`, `platform.configs.backend.security.session.revoke_on_password_change`, `platform.configs.backend.security.session.revoke_on_role_change` |
| `platform.http.response` | `platform.configs.backend.protocols.http.cors.exposed_headers` |
| `platform.observability.log_fields` | `platform.configs.backend.runtime.log_level` |
| `platform.observability.monitoring` | `platform.configs.backend.operations.slo.error_budget.fast_burn`, `platform.configs.backend.operations.slo.error_budget.slow_burn`, `platform.configs.backend.operations.slo.http_availability.objective`, `platform.configs.backend.operations.slo.http_availability.window`, `platform.configs.backend.operations.slo.http_latency.objective`, `platform.configs.backend.operations.slo.http_latency.threshold`, `platform.configs.backend.operations.slo.http_latency.window`, `platform.configs.backend.runtime.otel_exporter`, `platform.configs.backend.runtime.otel_exporter_otlp_endpoint` |
| `platform.quality` | `platform.configs.backend.operations.quality.coverage_api_line`, `platform.configs.backend.operations.quality.coverage_web_line` |
| `platform.security.access` | `platform.configs.backend.security.audit.retention_days`, `platform.configs.backend.security.rate_limit.list.requests`, `platform.configs.backend.security.rate_limit.list.window_seconds`, `platform.configs.backend.security.rate_limit.login.requests`, `platform.configs.backend.security.rate_limit.login.window_seconds`, `platform.configs.backend.security.rate_limit.token_refresh.requests`, `platform.configs.backend.security.rate_limit.token_refresh.window_seconds`, `platform.configs.backend.security.rate_limit.token_verify.requests`, `platform.configs.backend.security.rate_limit.token_verify.window_seconds`, `platform.configs.backend.security.rate_limit.verification_send.requests`, `platform.configs.backend.security.rate_limit.verification_send.window_seconds`, `platform.configs.backend.security.rate_limit.verification_verify.requests`, `platform.configs.backend.security.rate_limit.verification_verify.window_seconds` |
| `platform.security.rbac` | `platform.configs.backend.security.roles.max_inheritance_depth` |
