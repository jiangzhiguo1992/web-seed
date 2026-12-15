# ADR 0030：HTTP 错误码表与头来源的权威反转

> **2026-12-15 修订**：`internal` 已更名为 `backend`，前端自产生错误使用 `frontend`，所有 `wire` 必须在 `codes` 登记；`wire_mappings` 为 `wire 错误 → backend 错误列表` 且 `min_items=1`；完整现行规则见 [ADR 0033](0033-platform-error-kinds-and-http-contract.md)。
> **2026-12-14 修订**：`Authorization` 不再仅由 `cap.http_route.auth` 在生成层派生；`cap.protocols.http` 的 `request.headers` 必须在 auth=Bearer 时声明 Authorization、auth=None 时不得声明，由 `http-route-auth-header` 双向校验。`middleware.auth.header` 不再作为请求头注册表的例外来源。

- 状态：已接受
- 日期：2026-12-14
- 修订：[ADR 0029](0029-http-platform-contract-consolidation.md) 的码表生成与头来源条款

## 背景

ADR 0029 让 `gen-graph` 从 `platform.errors` 与 `platform.registry` 生成 `platform.protocol.http.response` 的 `code_mapping_rules`、`codes` 与 `wire_mappings`。这把权威方向写反了：业务码分配、下线码保留与 internal → wire 转换应当是人工决策的第一真相源，`platform.errors` 和 `cap.protocols.http` 只能引用并接受反向校验。头来源里的 `auth` / `body` 也把传输语义混进了来源分类，无法用 `client / proxy / server` 三个稳定来源表达。

## 决策

- `headers[].source` 在 request 与 response 中统一为 `client / proxy / server`。`client` 请求头（`middleware.auth.header` 除外）必须至少被一个 operation 使用；`client` 响应头由平台原样回显，源契约不得声明；`proxy / server` 请求头由平台注入，源契约不得声明。Authorization 以 `source: client` 注册但由 `cap.http_route.auth` 派生；request Content-Type 以 `client`、response Content-Type 以 `server` 注册。
- `status_mapping_rules.<status>` 的 OpenAPI 组件字段改名为 `openapi_components`，不再使用含义过宽的 `response`。
- `code_mapping_rules.<module>.codes` 与 `reserved` 是手工维护的第一真相源，每项写 `code + description`；`reserved` 是 `list<object>`，记录已下线业务码，不得与 `codes` 重复。
- `codes`（wire 错误 → `code / status`）手工维护，`code` 必须取自所属模块的 `codes`，`status` 必须来自 `status_mapping_rules`。
- `wire_mappings`（wire 错误 → internal 错误列表）手工维护，必须覆盖 `platform.errors` 的全部 internal 错误且每个 internal 只出现一次。
- `gen-graph` 只补齐 `code_mapping_rules` 的 module key 与 ranges（key 集合 = `base` + `platform.registry.modules`），不写 `codes`/`reserved`/顶层 `codes`/`wire_mappings`；`platform.errors`、`cap.protocols.http` 与 `codes` 全部改为按上述真相源反向校验。

## 后果

- 新增 wire 错误必须手工分配模块区间内的 code 并写入 `codes`；删除错误必须把旧 code 连同说明移入 `reserved`，新错误不得复用。
- 新增 `platform.registry.modules` 时 `gen-graph` 自动补 `code_mapping_rules` 的 module key 与空闲 ranges，`codes`/`reserved` 保持手工。
- `contract-check` 的 `http-error-codes` 规则反向核对 `platform.errors` 的 wire/internal 集合与码表、映射表，漂移不再通过生成物掩盖。
