# 0040 platform.configs 的 applies_to 与 platform.env.configs 单一配置源

> 2026-12-16 修订：[ADR 0042](0042-platform-env-logs-access-records-and-full-ids.md) 从 `platform.env.configs` 删除 `account_notify_endpoint`；本文关于该字段的迁移描述仅作历史记录。

> 2026-12-16 路径修订：`.env.example` 已迁至 `apps/build/contracts/env.example`（gitignored 生成投影），见 [ADR 0048](0048-architecture-contract-consolidation.md)；下文路径仅作历史记录。

- 状态：Accepted（2026-12-15 已实施）
- 日期：2026-12-15
- 关联：`contracts/platform/configs.yaml`、`contracts/_meta/platform.configs.yaml`、`contracts/platform/env.yaml`、`contracts/_meta/platform.env.yaml`、`scripts/cmd/internal/check/platform_configs.go`、`scripts/cmd/internal/check/platform.go`、`scripts/cmd/internal/graph/configs.go`、`scripts/cmd/internal/contractspec/render.go`、`scripts/cmd/gen_env/main.go`

## 背景

1. `platform.configs` 的参数项原先用 `used_by` 指向已登记的消费契约，checker 要求每项命中 `contracts/index.yaml`，仅代码或运维消费时只能写空列表。它无法表达「将来会用到哪里」，空列表也让参数用途失去约束力。
2. `platform.env` 用 `differences` 手工登记差异、用 `secrets_source` 描述密钥来源、用 `never_committed` 维护禁提交模式；差异需要人工与真实值对账，密钥来源与禁提交清单无法被机器校验。同时，部署环境实际需要切换的连接串、密钥与端点仍在 `platform.configs` 中，同一类配置分散在两个文件。
3. 归属原则：环境无关的参数默认值、边界与持久化等级属于 `platform.configs`；随部署环境切换的值属于 `platform.env.configs`。两者合起来才是完整的配置真相源。

## 决策

1. `platform.configs` 的参数项把 `used_by` 改为 `applies_to`（required、unique、`min_items: 1`）。`applies_to` 只是「参数将要应用到哪些契约或位置」的索引，只校验非空字符串列表，**不做存在性校验**：目标可以尚未登记、尚未实现，也不要求目标反向声明。删除 `config-used-by` 规则。
2. `platform.env` 顶层 `environments` 改名为 `configs`，并删除 `differences`、`secrets_source`、`never_committed` 及 `environment-shape` 中对应的差异/密钥校验（保留 name 唯一与 `require_https` 下的 https 校验）。`configs[]` 每项保留原有 `name` / `description` / `api_base_url` / `web_base_url` / `debug` / `seed` / `logging` / `security`，新增随部署环境切换的配置：`postgres_url`、`redis_url`、`jwt_secret`、`auth_verification_secret`、`http_cors_origins`、`otel_exporter`、`otel_exporter_otlp_endpoint`、`account_notify_endpoint`、`object_storage_endpoint`、`object_storage_bucket`、`object_storage_access_key`、`object_storage_secret_key`。可关闭能力的 endpoint 省略表示未启用。
3. 从 `platform.configs` 删除上述 12 个环境配置对应的参数：`database_url`（改名为 `postgres_url` 后迁入 env）、`redis_url`、`jwt_secret`、`auth_verification_secret`、`http_cors_origins`、`otel_exporter`、`otel_exporter_otlp_endpoint`、`account_notify_endpoint`、`object_storage_*`。`platform.configs` 只保留环境无关的参数。
4. 新增 `config-single-source` 规则：`platform.env.configs[]` 中出现的环境配置字段名不得同时是 `platform.configs` 的参数名；环境切换配置只能在 `platform.env` 定义，防止双写回归。
5. 运行时同步：`config.Load` 从 `POSTGRES_URL` 读取连接串（`Config.PostgresURL`）；`account_notify_endpoint` 从参数注册表移除后默认值直接取空字符串；`.env.example` 只投影剩余的全局 env 参数。
6. 脚本同步：checker 读取 `applies_to`（不再查 index 存在性）；`config-env-enums` 读取 `platform.env.configs[].name`；`gen-graph` 的 lineage 投影 `applies_to`；`contract-new` 的 configs 骨架写 `applies_to`；rule ids 与 rule-tests 重新生成。不保留旧字段的读取、别名或兼容分支。

## 后果

- 规划中的配置使用位置可以先写 `applies_to`，不会被「目标未登记/未实现」拦截；未填 `applies_to` 或空列表由 `min_items: 1` 拒绝。
- 环境差异不再需要手工登记为 `differences`；`platform.env.configs` 本身就是各环境配置的唯一事实源，环境间是否一致不再设限。
- `platform.configs` 不再重复登记 `platform.env.configs` 字段，重名由 `config-single-source` 拒绝；跨参数关系（TTL、连接池大小）仍由 `config-cross` 校验。
- 字段删除是破坏性契约变更，不提供旧字段兼容；旧 key 直接触发 `schema.unknown-field`。
