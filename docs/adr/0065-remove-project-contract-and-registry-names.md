# 0065 删除 project 契约与 derive/OpenAPI 实现，plug.registry 条目新增展示名

- 状态：Accepted（2026-12-24 已实施）
- 日期：2026-12-24
- 关联：`contracts/project.yaml`、`contracts/_meta/project.yaml`、`contracts/_meta/plug.registry.yaml`、`contracts/plug/registry.yaml`、`contracts/index.yaml`、`contracts/plug/architecture.yaml`、`scripts/cmd/derive/**`、`scripts/cmd/internal/openapibuild/**`、`scripts/cmd/gen_openapi/**`、`scripts/cmd/gen_openapi_types/**`、`scripts/cmd/internal/spec/{validate,versions}.go`、`scripts/cmd/internal/yamlcmp/**`、`scripts/cmd/gen_api_client/**`、`apps/web/packages/api-client/src/generated/openapi.ts`、`apps/web/packages/api-client/src/generated/operations.ts`
- 原则：不做旧版本兼容，不保留 project 契约、derive 命令或 app 级配置的替代读取分支。

## 决策

1. **删除 project 契约**：删除 `contracts/project.yaml` 与 `contracts/_meta/project.yaml`；`contracts/index.yaml` 移除 project 条目、orphan 白名单与 enforcement gates。
2. **把 project.apps 的等价信息迁移到 plug.registry**：
   - app client 归属 → `plug.registry.clients.<client>` 与 `protocols.http`；
   - client 展示名 → `clients.<client>.name`（新增必填字段，值分别为管理端 / 网页端 / 移动端）；模块同样新增 `name`（系统 / 通用 / 统计 / 通知 / 账号）；
   - HTTP 契约归属由 `clients.<client>.protocols.http` 唯一声明，`client-inventory` 双向对账，替代原 app `includes`；日志/审计的 `app` 字段改为引用 `plug.registry.clients` 的 `name`；契约文档、规则文本和 README 同步改写为 registry 语义；
   - locale 集合以 `plug.i18n._base.yaml` 为唯一来源，替代原 `project.defaults` 校验。
   - registry 不承载的字段（app 级 `timeout_ms`、`generated.spec`、`derive` 配置、`project` 项目级版本/许可证/货币等）彻底删除。
3. **当前只做契约设计，移除 OpenAPI 相关实现**：删除 `scripts/cmd/internal/openapibuild`、`scripts/cmd/gen_openapi`、`scripts/cmd/gen_openapi_types`、`apps/web/packages/api-client/src/generated/openapi.ts`、`client.typecheck.ts`，以及只服务于它们的 `scripts/cmd/internal/spec/{validate,versions}.go`、`yamlcmp`、`gen_openapi` 相关 Makefile/CI 入口与 `oasdiff` 基线分支。随后复核边界，删除 `scripts/cmd/gen_api_client`、`apps/web/packages/api-client/src/generated/operations.ts`、`client.test.mjs` 与 `createApiClient`；`api-client` 只保留 `gen_model` 生成的模型类型与 `ApiError`（新增 `error.ts` / `error.test.mjs`）。`scripts/cmd/internal/spec` 中仅服务于投影的死 helper（`HTTPPolicy.Clients`、`EffectiveStatuses`、`ResponseName`、`loadPlugClients`）删除，保留 contract-check 使用的 policy/normalize/components helper。`scripts/cmd/go.mod` 移除 `kin-openapi` 及未使用依赖。`plug.protocol.http.*`、`biz.protocols.http.*`、`biz.routes.*` 等契约设计及 `contract-check` 校验保留。
4. **删除 derive 工具链**：删除 `scripts/cmd/derive`、`scripts/derive.sh`、`scripts/derive-smoke.sh`、Makefile 的 `derive`/`derive-smoke` 目标、CI 的 derive-smoke job、`plug.quality.ci.jobs` 对应项与相关文档章节。
5. **registry 与 HTTP 规则更新**：`http-client` 规则补充“HTTP 契约必须登记在 owner_client 的 `clients.<client>.protocols.http` 中，由 `client-inventory` 双向对账”；`_meta/biz.protocols.http.yaml` / `biz.routes.yaml` 中移除 app 级描述。

## 影响

- project 契约及其模板、index 登记、app 级规则、project 相关脚本与文档均删除；历史 ADR 仅作为当时记录保留，并清理已失效的 project 文件引用。
- 当前不提供 OpenAPI 投影、前端 operation 清单与运行时 API client（`createApiClient`）；后续若恢复投影/客户端生成，应以 `plug.registry.clients.<client>.protocols.http` 与 `name` 为输入。
- 新增测试覆盖：registry `name` 字段必填、HTTP 契约归属 registry 校验、project 契约文件与 index 引用已删除；已移除 OpenAPI 实现相关的测试同步删除。
- 校验命令：`make contract-check`、`make gen-check`、`make check-index`、`make audit-types`、`make audit-meta-text`、`cd scripts/cmd && go test ./...`、前端 `typecheck`。
