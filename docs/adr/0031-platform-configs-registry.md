> **部分内容已被 [ADR 0032](0032-platform-contract-consolidation.md) 取代**：`platform.runtime.secrets`、`auth_policy`、`session`、`tracing` 等契约已删除；其有用参数已按 ADR 0032 归集回 `platform.configs`，`secrets-refs` 已移除。本文保留当时的配置收敛决策。

> **2026-12-15 修订**：CORS 的 `allowed_headers`/`exposed_headers` 配置参数已删除，改以 `headers[].cors` 为唯一真相源；middleware 配置边界见 [ADR 0033](0033-platform-error-kinds-and-http-contract.md)。

> **2026-12-15 修订**：[ADR 0040](0040-platform-config-applies-to-and-env-configs.md) 将参数项 `used_by` 改为 `applies_to`（不要求目标已登记，`min_items: 1`），并把随部署环境切换的配置迁入 `platform.env.configs`；本文关于 `used_by` 与空列表的表述已被取代。

> **2026-12-16 路径修订**：`.env.example` 已迁至 `apps/build/contracts/env.example`（gitignored 生成投影），见 [ADR 0048](0048-architecture-contract-consolidation.md)；下文路径仅作历史记录。
# 0031 平台配置参数收敛到 platform.configs

- 状态：Accepted（2026-12-14 已实施）
- 日期：2026-12-14
- 关联：`contracts/platform/configs.yaml`、`contracts/_meta/platform.configs.yaml`、`contracts/platform/runtime/secrets.yaml`、`contracts/_meta/platform.env.yaml`、`scripts/cmd/internal/check/platform_configs.go`

## 背景

`platform.protocol.http` 的若干参数（超时、体积上限、CORS、TLS、HSTS、弃用窗口）与 `platform/runtime/env.json` 的环境变量只有「映射到 config」的意义，没有可由 checker 证明的规则约束；把它们写进语义契约只会制造看似可校验、实际不可判定的字段。与此同时，`env.json` 与 `secrets.yaml`、`auth_policy.yaml`、`session.yaml`、`access.yaml`、`tracing.yaml`、`audit.yaml` 各自散落数值参数，配置真相被拆在多个文件。

## 决策

### 1. 新增配置参数注册表

`contracts/platform/configs.yaml`（单例，ID `platform.configs`，与 `registry.yaml` 平级）与模板 `contracts/_meta/platform.configs.yaml`：

- 顶层固定 `backend` / `frontend` 两个域，其下是 `功能分组 → 参数列表` 的 map（如 `protocols.http.server`、`security.rate_limit.list`）；参数全路径 = `platform.configs.<域>.<组名>.<name>`。
- 参数条目字段：`name` / `description` / `env?` / `kind` / `default?` / `values?` / `min?` / `max?` / `pattern?` / `persist` / `used_by`。值类型用 `kind`（`string/integer/number/boolean/duration/bytes/list`），不占用只承载数据类型的 `type`。
- `used_by` 是消费该参数的契约文件 ID 列表，只做**单向存在性检查**（必须命中 `index.yaml` 已登记契约），不要求目标契约反向声明。
- 敏感模型：`persist` 单字段三态——`public`=明文入库，`sensitive`=敏感且被 gitignore，`encrypted`=敏感且加密上传。`sensitive`/`encrypted` 必须声明 `env`、禁止 `default`，并必须登记在 `platform.runtime.secrets`；`secrets.env` 反向要求参数 `persist` 为 `sensitive` 或 `encrypted`。
- 参数名全路径唯一；`env` 全局唯一。
- 值域：`duration` 只允许正时长（`ns/us/µs/ms/s/m/h/d`），`bytes` 只允许正整数，`pattern` 必须整体锚定，`min ≤ max`，`default` 必须在 `values` 内。
- 跨参数关系：`backend.security.auth.access_ttl < refresh_ttl`、`backend.security.session.idle_timeout < absolute_timeout`、`backend.runtime.database_max_idle_conns <= database_max_conns` 由 `config-cross` 校验，参数缺失同样报错。

### 2. 退役 env.json

- 删除 `contracts/platform/runtime/env.json` 与契约 ID `platform.config.env`；环境变量参数迁入 `backend.runtime.*`，`env` 字段承载原名。
- 原 APP_ENV/LOG_LEVEL 枚举对齐迁为 `config-env-enums`：`app_env` / `http_addr` / `log_level` 必须存在，`app_env.values` 等于 `platform.env` 环境名，`log_level.values` 等于 `platform.logs` 的 level 枚举。
- `secrets-refs` 与 `auth-policy-storage` 的「env 必须存在」检查改为读取 `platform.configs`。

### 3. 迁移清单

- `platform.protocol.http.middleware` 描述中的数值：超时、体积上限、CORS、TLS 最低版本、HSTS、弃用窗口 → `backend.protocols.http.*`，描述只引用参数名。
- `env.json` 全部 17 项 → `backend.runtime.*`。
- `platform.security.auth_policy`：access/refresh TTL、密码最小长度/最大失败次数/锁定、验证码长度/TTL/最大尝试次数、MFA 恢复码 → `backend.security.auth/password/verification/mfa.*`；结构字段保留在 auth_policy。
- `platform.security.session`：并发、空闲超时、绝对超时 → `backend.security.session.*`；吊销触发布尔策略保留在 session。
- `platform.access`：保留天数 → `backend.security.audit.retention_days`。
- `platform.observability.tracing`：采样比与 parent_based → `backend.observability.tracing.*`；exporter 与 `OTEL_EXPORTER` 合并。
- `platform.access`：per-service 限流数值 → `backend.security.rate_limit.<profile>.{requests,window_seconds}`，binding 只写档引用 `platform.configs.backend.security.rate_limit.<profile>`（`access-rate-limit-profile` 校验档存在且字段为 integer）。
- `platform.security.auth_policy` 的 do_not 中前端 token 存储位置 → `frontend.security.token.{access_storage,refresh_storage}`。

- 运维与质量数值：`backup` 的 `schedule/retention_days/rpo_minutes/rto_minutes` → `backend.operations.backup.<engine>.*`；`slo` 的 `slis[].{objective,window,threshold}` 与 `error_budget.{fast_burn,slow_burn}` → `backend.operations.slo.<sli>.*` / `backend.operations.slo.error_budget.*`，alert condition 改写为引用参数路径；`quality` 的覆盖率阈值 → `backend.operations.quality.coverage_{api,web}_line`，`coverage_check` 改读 `platform.configs`；`roles.constraints.max_inheritance_depth` → `backend.security.roles.max_inheritance_depth`，`role-inheritance` 从 configs 读取。

保留不迁：`metrics` 桶（指标形状）、`i18n` locale（与 project.defaults 联动）、`project.apps.timeout_ms`（OpenAPI 生成输入）、`access` 的 audit 布尔绑定（绑定结构而非全局参数）、`quality` 的 packages/exclude 与 CI jobs/gates（路径与命令，不是调参）。

### 4. enforcement

`platform.configs` 为 `generated+tested`：checker 规则 `config-unique` / `config-used-by` / `config-secret` / `config-value` / `config-cross` / `config-env-enums` / `config-refs`，测试 gate 为 `scripts/cmd/internal/check/platform_configs_test.go`；生成 gate 为 `make gen-config`（`apps/api/internal/generated/config_gen.go`，backend 默认值与边界投影）与 `make gen-env`（`.env.example`，带 `env` 的后端参数，敏感参数只输出空值）。`contract-new` 支持 `type=platform.configs`。

### 5. 实现接线

- `config.Load()` 通过生成的 `generated.ConfigDefaults` 取默认值与边界：`APP_ENV`、`HTTP_ADDR`、`LOG_LEVEL`、`DATABASE_URL`、`DATABASE_MAX_CONNS`、`ACCOUNT_NOTIFY_ENDPOINT`、`ACCOUNT_NOTIFY_TIMEOUT`、`backend.protocols.http.server.{read_header_timeout,read_timeout,write_timeout,idle_timeout}` 与 `backend.protocols.http.limits.header_bytes`。
- `adminapi/main.go` 用 `LOG_LEVEL` 构造 slog level；`adminapi.New` 把 `DatabaseMaxConns` 设为 `sql.DB.SetMaxOpenConns`；`httpserver.Options` 新增四个超时字段与 `MaxHeaderBytes` 并由 `adminapi.Run` 传入。
- auth、session、access 限流与 tracing/backup/slo 在本仓库没有运行时实现（`apps/api` 无认证中间件、会话存储或限流器），仅保留参数声明。

## 后果

- `index.yaml` 移除 `platform.config.env`，新增 `platform.configs`（tested gate + orphan_whitelist）；`_meta/platform.env.yaml` 的 `env-consumers` 规则与 `platform.security.session` 的 `session-policy` 规则删除（数值关系改由 `config-cross` 承担）。
- `scripts/cmd/internal/check/config.go`、`session.go` 删除；`secrets.go`、`auth_policy.go` 改为读取 `platform.configs`；`gen_http_routes` 从 `platform.configs` 解析限流档。
- 平台文档与 `_meta/README.md` 更新；`scripts/gen-env.sh` 改为调用 `scripts/cmd/gen_env`，`config.go` 注释的来源改为 `platform/configs.yaml`。
- 字段 `used_by` 替代 `applies_to`，规则 ID 为 `config-used-by`；`platform.configs` 的 index enforcement 为 `generated+tested`，`gen-check-core` 新增 `gen-config-check` / `gen-env-check`。
