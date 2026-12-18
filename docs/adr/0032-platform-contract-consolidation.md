# 0032 platform 契约收敛：删除、合并与参数迁移

> **后续变更（2026-12-15）**：`platform.monitoring` 契约及其 `_meta` 模板已删除，monitoring 延期，仅保留 `contracts/platform/monitoring/.gitkeep` 占位；相关 checker、测试与 `platform.configs.backend.operations.slo.*` 参数已移除。

> **后续变更（2026-12-15）**：[ADR 0040](0040-platform-config-applies-to-and-env-configs.md) 将参数项 `used_by` 改为 `applies_to`（不再允许空列表），并把随部署环境切换的配置迁入 `platform.env.configs`；本文关于 `used_by` 的表述已被取代。

> **2026-12-16 路径修订**：`.env.example` 已迁至 `apps/build/contracts/env.example`（gitignored 生成投影），见 [ADR 0048](0048-architecture-contract-consolidation.md)；下文路径仅作历史记录。

- 状态：Accepted（2026-12-14 已实施）
- 日期：2026-12-14
- 关联：`contracts/platform/monitoring.yaml`、`contracts/platform/access.yaml`、`contracts/platform/rbac.yaml`、`contracts/platform/configs.yaml`、`contracts/platform/protocol/http/middleware.yaml`、`apps/api/internal/platform/httpserver/server.go`

> 2026-12-16 后续变更：[ADR 0044](0044-rbac-dynamic-roles-permission-entry-points.md) 重写 `platform.rbac`：删除静态角色与 `default_role`，改为动态角色模型、CRUD 权限动作与权限入口点清单；本文关于 `platform.rbac` 的旧结论已被取代。

## 背景

`platform` 下多个契约的功能重叠或不再需要独立文件：

- `platform.runtime.backup` 当前阶段不考虑备份契约；
- `platform.runtime.secrets` 的敏感参数已由 `platform.configs` 的 `persist` 承担，其他敏感内容应由所属模块声明；
- `platform.observability.tracing` 的追踪职责由 HTTP 中间件承担，且示例 API 未接入 OTel；
- `platform.observability.metrics` 与 `platform.observability.slo` 字段与语义高度重合；
- `platform.access` 与 `platform.security.audit` 描述同一入口策略的两半；
- `platform.security.permissions` 与 `platform.security.roles` 都是 RBAC 映射；
- `platform.security.auth_policy` 与 `platform.security.session` 的结构约束没有独立、可机检的消费者。

## 决策

1. **删除** `platform.runtime.backup`、`platform.runtime.secrets`、`platform.observability.tracing`、`platform.security.auth_policy`、`platform.security.session` 及其 `_meta`、checker、测试与文档；不做旧 ID 兼容。
2. **合并**为三个契约：
   - `platform.monitoring`：指标、标签、导出、SLI、错误预算与告警；SLO 数值仍在 `platform.configs.backend.operations.slo.*`。
   - `platform.access`：`bindings[]` 同时承载 `event`（审计）与 `rate_limit`（限流档引用）；审计记录、存储、脱敏与失败语义在同一文件；权限仍在 `cap.http_route`。
   - `platform.rbac`：权限点、边界、角色与继承约束；最大继承深度在 `platform.configs.backend.security.roles.max_inheritance_depth`。
3. **参数归集到 configs（唯一真相源）**：`platform.configs` 是代码配置与 `.env.example` 的单一来源，恢复被删除契约中有用的参数：`backend.security.auth/password/verification/mfa/session.*`（含 TTL、密码策略、MFA、会话与吊销开关）、`backend.observability.tracing.*`、`backend.runtime.otel_exporter*`、`backend.operations.backup.postgres.*` 与 `frontend.security.token.*`；补充 `backend.protocols.http.server.shutdown_timeout`。`used_by` 允许空列表表达仅代码/运维消费的参数；恢复 `config-cross` 校验 TTL、超时与数据库连接池大小关系；`config-secret` 只校验 `persist` 与 `env/default`。
4. **追踪**：`request_id` 保留为服务端请求 ID；在 HTTP 中间件链新增 `trace_id`（服务端生成 32 位小写十六进制，写入 context 与结构化日志，出站 HTTP 用 `traceparent` 传播），忽略客户端 `traceparent`，响应不回写。`platform.logs` 删除未使用的 `span_id`。
5. **脚本与生成物同步**：checker 合并为 `observability.go`（`checkMonitoring`）、`access.go`（`checkAccess`）、`rbac.go`（`checkRbac`）；`gen_http_routes`、`gen_pages`、`contract-new`、graph 血缘、规则 ID 映射与生成文档全部按新 ID 重生成。

## 否决方案

- **保留旧契约做兼容层**：违反「契约是唯一真相源」，会永久维护两份语义。
- **把 `request_id` 直接当 trace id**：请求 ID 与追踪 ID 的语义和格式不同，且会误把服务端请求排错 ID 暴露为分布式链路身份。
- **把已删除契约的参数原样搬进 configs**：没有代码或配置消费者的参数只会制造不可判定的配置漂移。
