# 0037 审计错误出口、prepare 显式输入与 operation 级限流

- 状态：Accepted（2026-12-15 已实施）
- 后续：[0038](0038-platform-access-api-level-audit.md) 已将审计迁移至 API/middleware 级，删除本 ADR 的 `on_error`、service 审计步骤与 literal 输入；本 ADR 的 operation 级 limits 与 `window_seconds` 仍有效（字段顺序/单引号按 0038 调整）。
- 日期：2026-12-15
- 关联：[0036](0036-platform-access-review-and-hardening.md)、[0035](0035-platform-access-audit-loop.md)、`contracts/_meta/cap.services.yaml`、`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`scripts/cmd/internal/check/{access,services,service_chain}.go`、`scripts/cmd/gen_http_routes/main.go`

本轮处理 0036 复核遗留的两个结构性 P0，并落实三条契约要求：`audits`/`limits` 的 item 单行 flow map、`limits.protocols` 具体到 HTTP operation、`limits[].window_seconds`。

## 1. 错误出口审计：service 级 `on_error`

### 1.1 语义

`cap.services.services[].on_error` 是可选 step id（`_meta/cap.services.yaml`，位于 `tx_mode` 之后、`params` 之前）：

> 任一 step 返回错误时，**先执行 `on_error` 指定的错误尾链**，再返回原错误；错误尾链由 `on_error` 步骤经 `goto`/`when[].goto` 可达的步骤组成。

检查器 `service-on-error` 约束：

1. `on_error` 必须指向本 service 已存在的 step；
2. `on_error` 步骤及错误尾链内所有 step 都不得从首步经 `goto`/`when` 到达（与成功路径互斥）；
3. 错误尾链内每个 step 的 `errors` 必须为空（避免错误递归/被业务错误闭包污染）；
4. 错误尾链内每个 step 的 `goto` 与 `when[].goto` 只能指向 `$end` 或尾链内 step；
5. `service-goto` 的可达性改为“从首步可达 **或** 在错误尾链内”；未声明 `on_error` 的 service 行为不变；
6. 错误尾链内 step 的 input 若引用成功路径前序 step 输出，仍会被 `service-chain` 的 reach 校验拒绝；只能引用 `params.*` / `literal.*` 或尾链内更早 step 输出。

### 1.2 24 个受审 service 的落地

- 24 个 `audits.backend` 覆盖的 service 全部追加 `on_error: prepare_audit_failure`。
- 每个 service 尾部新增：
  - `prepare_audit_failure`（logic，output `record: AuditEvent`，显式 inputs）；
  - `emit_audit_failure`（queue `cap.queues.queues.AuditEvent`，input `record`）；
  - 错误尾链 `prepare_audit_failure → emit_audit_failure → $end`。
- 成功路径仍为 `prepare_audit → emit_audit → $end`；原 `$end` 的非错误终态规则保持。
- 所有原 `errors` 声明不变：任意 step 的错误出口现在按 DSL 语义进入 `on_error` 尾链，不再直接绕过审计。
- **注意**：这仍是契约/检查器语义；本仓库尚未有 service DSL 的运行时执行器，真实代码实现必须按 `on_error` 语义在返回错误前执行尾链。`audit_error_exit` 负向测试与 contract-check 只验证契约，不替代 runtime 测试。

### 1.3 访问规则

- 新增 `audit-error-exit`：backend 审计 service 必须声明 `on_error`；错误尾链必须包含匹配审计事件的载体步骤；错误尾链的所有 `$end` 终态都必须是匹配 service 任一 backend 事件的载体；错误尾链步骤 `errors` 为空；
- 新增 `audit-prepare-inputs`：所有 output 含 `cap.services.audit.schemas.AuditEvent` 的 logic 步骤必须显式声明六个 input：`ctx`、`result`、`target_id`、`event_id`、`action`、`target_type`；成功路径 `result: literal.success`，错误尾链 `result: literal.failure`；错误尾链的 input 值只能为 `params.*` 或 `literal.*`，不得引用 `step.*`（错误早退时前序输出可能不存在）；
- `audit-terminal-paths` 仍检查所有非错误 `$end` 终态；`audit-failure-isolation` 继续覆盖 `prepare_audit*`/`emit_audit*` 与触发步骤的 errors。

## 2. prepare_audit 显式输入与 literal 输入语法

### 2.1 `literal.<token>` 输入

`cap.services.steps[].input.value` 新增 `literal.<token>`（token `[A-Za-z0-9_.:-]+`）：

- 仅 `step.input.value` 允许（`service-input-format`；`returns.value` 仍不接受）；when 分支只承载 `description` 软约束业务描述，不接受可执行表达式；
- `inputValueType` 把 literal 视为 `_types.basics.string`，`inputValueNullable` 为非空；`checkServiceInputExpr` 校验 token 非空/字符合法；空 `literal.` 报错。

### 2.2 24 个 service 的显式输入

成功 `prepare_audit` 输入：

```yaml
- { id: ctx, value: params.ctx, description: "请求上下文；提供 actor_id/request_id/occurred_at/ip/device_id" }
- { id: result, value: literal.success, description: "审计结果：成功" }
- { id: event_id, value: literal.audit.<resource>.<action>, description: "审计事件 ID" }
- { id: action, value: literal.<resource>.<action>, description: "审计动作标识" }
- { id: target_type, value: literal.<resource>, description: "审计目标类型" }
- { id: target_id, value: <目标来源>, description: "审计目标 ID 快照" }
```

`prepare_audit_failure` 同构，`result` 为 `literal.failure`；`target_id` 只允许 `params.*`/`literal.*`。

`event_id` 取 `audit.<resource>.<action>`（沿用旧绑定命名），`action`/`target_type` 为 `<resource>.<action>`/`<resource>`。`target_id` 取业务可得的稳定引用：

- 单资源写操作：`params.id`；
- 账号绑定/token issue：`params.account_id`；
- 创建类：成功取实体 id（`create_account.output.account.id`、`create_attachment.output.attachment.id`、`create_dictionary.output.dictionary.id`），失败用 `params.input.number`/`params.input.code`/`literal.attachment_create_upload`；
- 登录：`params.input.identifier`；验证码：`params.input.target`；
- 无稳定目标的失败路径（token refresh/logout、dictionary import）：`literal.token_refresh`/`literal.token_logout`/`literal.dictionary_import`。

`ctx` 显式输入保证 actor_id/request_id/occurred_at/ip/device_id 有来源；`before`/`after` 仍为可选字段，暂未强制显式输入（后续可补业务快照输入）。

## 3. limits：operation 粒度、window_seconds 与单行化

- `limits[].protocols` 现在每项必须是**具体 HTTP operation ID**（`cap.protocols.<proto>.<file>.paths.<...>.<method>`），不能是协议文件契约 ID（`cap.protocols.http.account`）或协议类型（`http`）。
- 每个已声明 HTTP operation 必须至少出现在一条 `limits` 中（覆盖基线由“每个协议文件”升级为“每个 operation”）；同一 `(operation, kind)` 仍唯一。
- `limits[].window_seconds` 新增必填正整数（`_meta` min:1 + checker 校验）；`count` 含义固定为 `window_seconds` 窗口内允许的请求数；限流算法/响应头由 `platform.protocol.http.middleware.rate_limit` 描述。
- 当前 4 条 limits 展开为：
  - `http_global`：37 个 operation 全量，`global`，600 次/60s；
  - `http_account_shared`：除 `auth` 外 28 个 operation，`account`，60 次/60s；
  - `auth_ip`：9 个 auth operation，`ip`，60 次/60s；
  - `auth_account`：9 个 auth operation，`account`，10 次/60s。
- `audits.backend` / `audits.frontend` / `limits[]` 的 item 全部改为单行 flow map（`- { ... }`），`fields` 等嵌套 map 也单行；实际文件为 `contracts/platform/access.yaml`。
- `scripts/cmd/gen_http_routes/main.go` 改为按 operation ID 取 limits，生成列显示 `kind=count/window_seconds`（如 `global=600/60s`）；`docs/contracts/generated/http-routes.md` 与 OpenAPI/模型等随 `make gen` 刷新。
- `platform.protocol.http.middleware.rate_limit` 描述同步改为 operation ID 数组 + `window_seconds`。

## 4. 仍未解决（后续）

1. **无运行时**：`on_error` 尾链、`literal` 输入、prepare 显式输入目前只在契约与 checker 层；需要 codegen/执行器与 runtime 负向测试（`audit_failure_isolated` 仍为 planned）。
2. **指标**：`platform.monitoring` 已延期；审计失败指标/告警、限流 429 指标仍无。
3. **429 响应**：本轮只补 `window_seconds` 与 operation 粒度；`COMMON_RATE_LIMITED` 仍不在 owner module 错误码表、operation 仍未声明 429/`Retry-After`/`X-RateLimit-*`，OpenAPI 仍无法表达限流响应。
4. `target_id` 失败路径是业务快照选择（部分为 literal），不是强身份关联；`before`/`after` 无显式输入；`actor_id` 依赖 `ctx` 注入，未做字段级 schema 校验。
5. 去重唯一键冲突语义、前端其余自报字段、interval/batch 消费端仍如 0036 所述。

## 5. 校验

- `make contract-check`：通过（包含新增 `audit-error-exit` / `audit-prepare-inputs` / `service-on-error` 规则）。
- `make gen` / `make gen-check` / `make gen-rule-tests-check`：通过。
- `scripts/cmd` 与 `apps/api` `go test ./...`：通过。
- 新增/更新测试：`access_test.go`（错误出口、prepare 输入、operation 限流、window_seconds）、`service_on_error_test.go`、`contract_new/main_test.go`、`contract_mutation_test.go`、`http_platform_test.go`。
