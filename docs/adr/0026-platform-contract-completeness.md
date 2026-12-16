> **已被 [ADR 0029](0029-http-platform-contract-consolidation.md) 取代**：HTTP 平台契约已合并为 `request` / `response` / `route` / `middleware`，本文中的旧文件路径与类型名仅作历史记录。

# ADR 0026：平台契约完整性、目录边界与延期项

> 已被 ADR 0028 取代：限流机制迁入 `platform.protocol.http.middleware`，HTTP 安全头与 CORS 迁入 `platform.protocol.http.security`。本文保留当时的完整性盘点。
>
> 2026-12-16 补充：架构契约已由 [ADR 0048](0048-architecture-contract-consolidation.md) 收敛为 `layout` + `dependencies` 并执行真实 import 校验；本文中 `go_arch.yaml` 的模块依赖声明描述仅作历史记录。


- 状态：已采纳
- 日期：2026-12-09
- 关联：`docs/adr/0025-platform-contract-layout.md`、`contracts/platform/README.md`、`contracts/index.yaml`

## 背景

platform 目录已经按变更轴拆成 protocol / registry / runtime / errors / security / observability / architecture。仍有三类问题：

1. `quality.yaml` 是平台根目录里唯一的契约文件，和“目录承载关注点”不一致。
2. 多个平台契约只写了策略，没有定义失败语义、存储落点或消费方：`access.audit`、`platform.protocol.http.middleware.rate_limit`、`platform.protocol.http.security.cors`、`env.json` 的 `LOG_LEVEL`/`JWT_SECRET` 等。
3. P0/P1 缺口（审计、追踪、SLO、备份、密钥、i18n、会话）没有契约；P2 的按需项如果现在建空文件，会违反“契约必须有 enforcement”的规则。

## 决策

### 1. platform 根目录只放目录

`contracts/platform/` 下不再放契约文件；每个关注点一个目录。`README.md` 是导航文档，不属于契约，保留在根。

单文件关注点只有在“目录里只有这一个文件，且以后不会增加其他文件”时才允许直接放在 platform 根；当前没有这种契约。`quality/` 保留目录，为后续 coverage/gates 拆分留位置。

### 2. quality 移入 `quality/quality.yaml`

契约 ID 仍是 `platform.quality`，文件 stem 仍是 `quality`；只改 `targets.dir` 与路径引用。质量契约新增 `ci.workflow` / `ci.jobs`，与 `.github/workflows/ci.yml` 的 job 集合逐项对账；`gates` 保留测试门槛，补 strict-tables / strict-protocols / strict-pages / a11y。

### 3. 本次新增的平台契约

| 契约 | 文件 | 解决的问题 |
|---|---|---|
| `platform.access` | `security/audit.yaml` | `access.audit: true` 的记录字段、存储、失败策略与脱敏 |
| `platform.security.session` | `security/session.yaml` | 并发会话、空闲/绝对超时、改密/角色变更吊销 |
| `platform.i18n` | `i18n/_base.yaml` + `i18n/<module>.yaml` | locale 集合、回退、展示格式与按模块拆分的文案；文件 stem 与 registry.modules 一一对应 |
| `platform.observability.tracing` | `observability/tracing.yaml` | W3C 传播、采样、导出与 span 词汇 |
| `platform.monitoring` | `observability/slo.yaml` | SLI、错误预算与告警 |
| `platform.runtime.backup` | `runtime/backup.yaml` | 备份目标、RPO/RTO 与恢复演练 |
| `platform.runtime.secrets` | `runtime/secrets.yaml` | 密钥清单、轮换、owner 与消费方 |

### 4. 本次补齐的既有契约

- `access.yaml`：`audit_policy`；限流机制在 `platform.protocol.http.middleware.rate_limit`（key_by / algorithm / fail_open / headers / error）。
- `platform/protocol/http/security.yaml`：CORS 的 allowed_methods / allowed_headers / exposed_headers；`security_headers`（CSP、HSTS、nosniff、Referrer-Policy）。
- `env.json`：每个键加 `x-status: active|planned`；补 `REDIS_URL`、`OBJECT_STORAGE_*`、`OTEL_EXPORTER_OTLP_ENDPOINT`；active 键必须被 `config.go` 读取。
- `go_arch.yaml`：补 `system` 模块依赖；checker 要求每个 module 都有依赖声明。
- `auth_policy.yaml`：MFA 的 `storage`（表名 + active/planned）与 `enrollment`。
- `cap.protocols.http`：删除已废弃的 `x-idempotency` 允许键。

### 5. P2 的处理

以下项只登记为延期，不建空契约：

| 项 | 原因 |
|---|---|
| `platform/compliance.yaml` | 没有审计/合规消费者；建了也只能是 review-only |
| `platform/features.yaml` | 功能开关没有代码消费者 |
| `platform/notifications.yaml` | 通知模块尚未实现；先有 `cap.services.notification` 再谈平台策略 |
| `capabilities/integrations.yaml` | 没有第三方集成 |
| `features/i18n.yaml` | 由 `platform.i18n` 承担 locale 策略；文案目录等有真实页面文案再建 |
| `security/session.yaml` | 已转为 P1 契约，见上表 |

### 6. 已定义、实现待接的项

这些不是契约缺口，是代码落地点；按“契约先行、实现后补”处理：

- `audit_log` 表、审计写入中间件；`mfa_secret` 表与 MFA 流程。
- Redis / 对象存储的真实连接与 compose 服务。
- `platform.protocol.http.middleware.limits.max_header_bytes` / `max_body_bytes` / `platform.protocol.http.middleware.timeouts.handler` 的实际接线。
- 限流中间件、CORS 中间件、安全响应头中间件。
- OTEL tracing、metrics 导出、SLO 告警。
- i18n provider 与页面文案迁移。
- 会话并发/空闲超时的运行时实现。

## 后果

- `contract-check` 新增规则：`audit-policy`、`access-audit-policy`、`access-rate-limit-policy`、`env-consumers`、`quality-ci`、`http-security-headers`、`tracing-refs`、`slo-refs`、`backup-refs`、`secrets-refs`、`session-policy`、`i18n-refs`、`architecture-module-deps`。
- 新增契约类型必须同时登记 `_meta`、`index.yaml`、`enforcement_gates.tested` 与测试断言，否则 `contract-check` 直接失败。
- 目录移动只改路径与 `targets.dir`；契约 ID 不随路径变化。
