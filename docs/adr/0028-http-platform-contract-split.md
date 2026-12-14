> **已被 [ADR 0029](0029-http-platform-contract-consolidation.md) 取代**：HTTP 平台契约已合并为 `request` / `response` / `route` / `middleware`，本文中的旧文件路径与类型名仅作历史记录。

# 0028 HTTP 平台契约拆分（字段级草案）

- 状态：Accepted（2026-12-10 已实施）
- 日期：2026-12-10
- 关联：`contracts/platform/protocol/**`、`contracts/_meta/platform.http.*.yaml`、`contracts/_meta/cap.protocols.http.yaml`、`contracts/_meta/platform.errors.yaml`、`contracts/_meta/platform.security.access.yaml`、`contracts/index.yaml`

> 本文记录拆分决策与字段级设计，已一次性落地：契约 + `_meta` + checker/generator + 测试 + 文档；旧文件删除，不做兼容。

> 2026-12-10 修订：路由总览与访问策略的来源已改为 `contracts/capabilities/http_route.yaml`；`platform.http.routing.access.binding_source` 与 `platform.http.middleware.authorization.binding_source` 均指向 `cap.http_route`，`platform.security.access` 只保留审计与限流，生成列新增 `version`。
>
> 2026-12-11 修订：`cap.http_route.paths` 改为 `client → version → 业务路径 → method` 的嵌套 map；业务路径去掉 client 段且不带前导 `/`；当前版本由 `platform.http.versioning.api.current` 提供。
>
> 2026-12-11 修订：`cap.protocols.http.paths` 同步为 `client → version → 业务路径 → method`，`mount.path` 删除并由 gen-graph 写入 `mount.sub_modules`（业务路径首段集合，每项必须是同 `owner_module` 的 `cap.services.<name>`）；`cap.http_route.auth` 改为认证方式 `Bearer|None`；队列级消息存活时长恢复为 `timeout`。文中关于 `mount.path`、`mount.api_version` 与队列级 `ttl` 的段落仅保留历史语境。
---

## 1. 背景

`contracts/platform/protocol/http_conventions.yaml`（326 行）同时承载九类事实：

1. 响应信封与错误消息来源；
2. 分页；
3. 请求/响应 header 注册表；
4. 状态码登记；
5. 平台基线错误响应；
6. 错误码 → `biz_code/status` 映射；
7. CORS 与安全响应头；
8. 超时与请求体积限制；
9. OpenAPI components。

`versioning.yaml`（65 行）独立存在，但脚本仍硬编码读旧路径。结果是：

- 改一个错误码要打开“HTTP 总契约”；
- 改一个 header 要读 CORS、安全头、传输层头三块；
- 限流机制错放在 `platform.security.access.rate_limit_defaults`；
- 状态码 → OpenAPI 响应名在 `spec/validate.go` 有一份 Go 硬编码表；
- `X-Request-Id` 在 CORS 中声明但运行时从不回写；
- `body_types` 里的 `note` 伪键混进了媒体类型 map；
- header 注册表的 `required` 永远为 `false`，没有语义。

结论：按“什么情况下会一起改”拆成 8 个单例契约。

---

## 2. 决策

### 2.1 目录与 ID

```text
contracts/platform/protocol/
└── http/
    ├── wire.yaml        # platform.http.wire
    ├── errors.yaml      # platform.http.errors
    ├── headers.yaml     # platform.http.headers
    ├── middleware.yaml  # platform.http.middleware
    ├── security.yaml    # platform.http.security
    ├── routing.yaml     # platform.http.routing
    ├── versioning.yaml  # platform.http.versioning
    └── openapi.yaml     # platform.http.openapi
```

`contracts/_meta/` 保持扁平，新增：

```text
_meta/platform.http.wire.yaml
_meta/platform.http.errors.yaml
_meta/platform.http.headers.yaml
_meta/platform.http.middleware.yaml
_meta/platform.http.security.yaml
_meta/platform.http.routing.yaml
_meta/platform.http.versioning.yaml
_meta/platform.http.openapi.yaml
```

删除：`_meta/platform.http_conventions.yaml`、`_meta/platform.versioning.yaml`。

### 2.2 职责矩阵

| 关注点 | 归属 | 不放在 |
|---|---|---|
| 域名、`APP_ENV`、HTTPS 开关、MFA 开关 | `platform/runtime/environments.yaml` | HTTP 契约 |
| 环境变量 schema、密钥 | `runtime/env.json`、`runtime/secrets.yaml` | HTTP 契约 |
| TLS 终止、最低版本、HSTS、CORS、CSP、CSRF/XSS 决策 | `http/security.yaml` | `environments` |
| 中间件链、认证注入、限流机制、超时、体积 | `http/middleware.yaml` | `platform.security.access` |
| 分页参数名与类型 | `http/wire.yaml` | `environments` |
| 分页数值边界/默认值 | `data/types.yaml` 的 `page_offset/page_limit` | `http/wire.yaml` |
| token 格式/TTL/claims/吊销 | `platform/security/auth_policy.yaml` | `http/middleware.yaml` |
| 权限点、角色、per-service 绑定 | `platform/security/{permissions,roles,access}.yaml` | `http/middleware.yaml` |
| 错误身份与语义 | `platform/errors/*.yaml` | `http/errors.yaml` |
| 错误 → HTTP code | `http/errors.yaml` | `platform/errors` |
| OpenAPI 组件 | `http/openapi.yaml` | `http/wire.yaml` |
| 路径/方法/访问覆盖 | `http/routing.yaml` | `cap.protocols.http` |

---

## 3. 字段级草案

> 记法：`name: type, required|optional, 约束 — 说明`。每个文件的实例 key 顺序必须与 `fields` 顺序一致。
>
> 字段分级：结构化字段（`status`/`source`/`type`/`mode`/`enabled`/`error`/`headers` 等）一律脚本校验；`summary`/`do_not`/`description`/`reason` 是文档与软区，不承载可判定的规则。上一版 `response.success/error/error_msg/raw`、`envelope.code/msg/data`、`pagination.response.shape/ordering` 这类“规则型 prose”已删除，语义分别由 checker 规则、`openapi.components` 和 `data.queries` 的排序校验承担。

### 3.1 `platform.http.wire`

`targets`: `dir=contracts/platform/protocol/http`、`glob=wire.yaml`、`id=platform.http.wire`

**fields（顺序）**

```text
id: string, required, const platform.http.wire
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
response: object, required
  empty_status: integer.32, required, const 204
envelope: object, required
  success_code: integer.32, required, const 0
  code_min: integer.32, required, const 1000
  code_max: integer.32, required, const 9999
  code_source: string, required, const platform.http.errors
status_codes: object, required
  success: list<integer.32>, required, min_items 1
  client_error: list<integer.32>, required, min_items 1
  server_error: list<integer.32>, required, min_items 1
  forbidden_usage: list<string>, required, min_items 1
error_responses: object, required
  always: list<integer.32>, required, min_items 1
  secured: list<integer.32>, required, min_items 1
  body: list<integer.32>, required, min_items 1
  deprecated: list<integer.32>, required, min_items 1
body_types: map<string>, required, key_patterns ^[a-z][a-z0-9_]*$
pagination: object, required
  style: string, required, enum [offset]
  request: list<object>, required, min_items 2
    name: string, required, pattern ^[a-z][a-z0-9_]*$
    in: string, required, enum [query]
    required: boolean, required
    type: string, required, pattern ^_types\.customs\.[a-z][a-z0-9_]*$
  response: object, required
    page_suffix: string, required, const Page
    fields: list<string>, required, unique, min_items 4
```

**实例骨架**

```yaml
id: platform.http.wire
summary: "HTTP 报文：信封、状态码、媒体类型与分页"
schema_version: 1
stability: draft
do_not:
  - "响应信封不得改写；data 只在成功时非 null"
  - "业务错误不得用 200 返回"
  - "text/binary 响应不包 JSON 信封；204 与 text/binary 是仅有的不包信封的成功响应"
response:
  empty_status: 204
envelope:
  success_code: 0
  code_min: 1000
  code_max: 9999
  code_source: platform.http.errors
status_codes:
  success: [ 200, 201, 202, 204 ]
  client_error: [ 400, 401, 403, 404, 405, 409, 410, 413, 415, 422, 423, 429 ]
  server_error: [ 500, 502, 503, 504 ]
  forbidden_usage:
    - "200 表示错误"
    - "500 表示业务校验失败"
    - "302 用于 API 重定向"
error_responses:
  always: [ 400, 405, 429, 500, 503 ]
  secured: [ 401, 403 ]
  body: [ 413, 415 ]
  deprecated: [ 410 ]
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: "text/plain"
  binary: application/octet-stream
pagination:
  style: offset
  request:
    - { name: offset, in: query, required: false, type: _types.customs.page_offset }
    - { name: limit, in: query, required: false, type: _types.customs.page_limit }
  response:
    page_suffix: Page
    fields: [ items, offset, limit, has_more ]
```

**rules**

- `http-wire`：状态码三段互斥、排序、范围正确；`error_responses` 的状态必须属于 `client_error ∪ server_error`；`body_types` 的键集合必须等于 `cap.protocols.http.request.body.kind` 的 enum；媒体类型唯一；`envelope.success_code=0`、`code_min=1000`、`code_max=9999`；`code_source` 指向已登记契约；分页参数名必须是 `offset`/`limit` 且类型分别是 `page_offset`/`page_limit`；`empty_status=204`。
- `http-pagination`：operation 的 `offset`/`limit` 必须成对出现且类型与 `wire.pagination` 一致；禁止 `page/page_size/per_page/skip/take/cursor` 别名；任何带分页参数的 operation 的 2xx JSON 返回类型必须以 `page_suffix` 结尾且包含 `fields` 列出的全部字段；排序稳定性由 service/query 的 `ORDER BY` 唯一 tiebreaker 保证（`data.queries` 校验），HTTP 层不重复声明。

**删除/搬迁**

- `pagination.request[].default/min/max` 不再写在 HTTP 契约；数值边界只在 `contracts/data/types.yaml` 的 `page_offset/page_limit`。
- `body_types` 里的 `note` 键删除。
- `method_allowed` 移到 `routing.yaml`（方法语义不属于报文格式）。

---

### 3.2 `platform.http.errors`

`targets`: `dir=contracts/platform/protocol/http`、`glob=errors.yaml`、`id=platform.http.errors`

**fields（顺序）**

```text
id: string, required, const platform.http.errors
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
code_mapping_rules: map<object>, required, key_patterns ^[1-5][0-9]{2}$
  item_fields:
    when: string, required
    response: string, required, pattern ^[A-Z][A-Za-z0-9]*$
code_biz_ranges: map<object>, required, key_patterns ^[a-z][a-z0-9_]*$
  item_fields:
    min: integer.32, required, min 1, max 9999
    max: integer.32, required, min 1, max 9999
codes: map<object>, required, key_patterns ^platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*$
  item_fields:
    biz_code: integer.32, required, min 1, max 9999
    status: integer.32, required, min 100, max 599
wire_mapping_fallback: string, required, pattern ^platform\.errors\.base\.COMMON_[A-Z][A-Z0-9_]*$
wire_mappings: map<list<string>>, required, key_patterns ^platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*$
```

**实例骨架**

```yaml
id: platform.http.errors
summary: "错误码到 HTTP 传输的映射与基线响应"
schema_version: 1
stability: draft
do_not:
  - "错误身份与语义只在 platform/errors 定义；本文件只做传输映射"
  - "internal 错误不得直接作为 HTTP error 返回"
code_mapping_rules:
  "400": { when: "请求体/参数校验失败", response: BadRequest }
  # ... 原样迁移 14 条
code_biz_ranges:
  base: { min: 1000, max: 1999 }
  common: { min: 7000, max: 9999 }
  account: { min: 2000, max: 5999 }
codes:
  platform.errors.base.COMMON_BAD_REQUEST: { biz_code: 1001, status: 400 }
  # ... 原样迁移全部 code
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
wire_mappings:
  platform.errors.base.COMMON_INTERNAL:
    - platform.errors.system.INFRA_DB_CONSTRAINT_VIOLATED
  platform.errors.base.COMMON_UNAVAILABLE:
    - platform.errors.system.INFRA_DB_NOT_CONFIGURED
    - platform.errors.system.INFRA_DB_UNAVAILABLE
```

**rules**

- `http-error-codes`（现有）：`code_biz_ranges` 的区间高于 `success_code` 且全局互不重叠；`code_mapping_rules` 的 key 是 100-599 的 HTTP 状态；`codes` 的 key 必须是 wire 且带 code 映射；`biz_code` 全局唯一、落在模块区间；`status` 必须在 `code_mapping_rules` 中；`wire_mapping_fallback` 是 base `COMMON_*` 且 status 是 `always` 基线；`wire_mappings` 的 key 是 `always` 覆盖的基线 wire，每个 internal 全局只出现一次。
- `http-response-components`（替代 `http-default-errors`）：`code_mapping_rules` 不得为空；每个 `response` 必须在 `openapi.components.responses` 中存在；每个组件必须被恰好一个状态引用；429/503 组件必须声明 `Retry-After`。

**删除/搬迁**

- `spec/validate.go` 的 `defaultResponseNames` 删除；`normalize.go`、`openapibuild`、`check/http.go` 改读 `code_mapping_rules.response`。
- `platform.errors._meta` 的 `error-code-mapping` 规则文本改为引用 `platform.http.errors`。

---

### 3.3 `platform.http.headers`

`targets`: `dir=contracts/platform/protocol/http`、`glob=headers.yaml`、`id=platform.http.headers`

**fields（顺序）**

```text
id: string, required, const platform.http.headers
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
request: list<object>, required, unique_key name
  item_fields:
    name: string, required, pattern ^[A-Za-z0-9_-]+$
    source: string, required, enum [client, proxy, auth, body, server]
    cors: boolean, required
    description: string, required
response: list<object>, required, unique_key name
  item_fields:
    name: string, required, pattern ^[A-Za-z0-9_-]+$
    source: string, required, enum [server, proxy, body]
    cors: boolean, required
    description: string, required
transport: list<string>, required, unique, min_items 1
forbidden: list<string>, required, unique, min_items 1
```

**实例骨架**

```yaml
id: platform.http.headers
summary: "HTTP 头注册表：方向、来源、CORS 资格与禁用头"
schema_version: 1
stability: draft
do_not:
  - "传输层头由 HTTP server/proxy 生成，不写进 request/response"
  - "认证只使用 Authorization: Bearer；禁止 Cookie/Set-Cookie"
request:
  - { name: X-Request-Id, source: server, cors: false, description: "服务端生成，仅写入日志 request_id；忽略客户端值，不回写响应头" }
  - { name: Authorization, source: auth, cors: true, description: "Bearer JWT；request.headers 中用 auth: Bearer 标记" }
  - { name: Content-Type, source: body, cors: true, description: "有 body 时必填；值必须等于 body.kind 对应的媒体类型" }
  - { name: Accept, source: client, cors: true, description: "可选；声明期望的响应媒体类型" }
response:
  - { name: Content-Type, source: body, cors: false, description: "有 body 时必填；由 body 媒体类型派生" }
  - { name: Location, source: server, cors: false, description: "仅 201 的资源地址；API 不产生 3xx" }
  - { name: Retry-After, source: server, cors: true, description: "429/503 必填" }
  - { name: Cache-Control, source: server, cors: false, description: "缓存策略" }
  - { name: ETag, source: server, cors: false, description: "实体标签" }
  - { name: Last-Modified, source: server, cors: false, description: "最后修改时间" }
  - { name: Deprecation, source: server, cors: true, description: "仅 deprecated operation" }
  - { name: Sunset, source: server, cors: true, description: "仅 deprecated operation" }
  - { name: X-RateLimit-Limit, source: server, cors: true, description: "限流上限" }
  - { name: X-RateLimit-Remaining, source: server, cors: true, description: "剩余额度" }
  - { name: X-RateLimit-Reset, source: server, cors: true, description: "重置时间" }
transport:
  - Connection
  - Content-Length
  - Expect
  - Keep-Alive
  - Proxy-Authenticate
  - Proxy-Authorization
  - Proxy-Connection
  - TE
  - Trailer
  - Transfer-Encoding
  - Upgrade
forbidden:
  - Host
  - Cookie
  - Set-Cookie
  - X-Forwarded-For
  - X-Forwarded-Host
  - X-Forwarded-Proto
  - X-Real-IP
```

**rules**

- `http-headers`：注册表 direction/source 合法；`transport`/`forbidden` 不与注册表重叠；`cap.protocols.http` 用到的每个头必须在对应方向注册（`Content-Type` 例外，由 body 派生）；`Authorization` 只能 `auth: Bearer` 且请求中只出现一次；`Content-Type` 或 `X-Request-Id` 不得作为 header 参数/响应头出现；`Retry-After` 仅 429/503；`Location` 仅 201；`Deprecation`/`Sunset` 仅 deprecated；`X-Request-Id` 必须以 source=server、cors=false 注册在 request 中，且不得出现在 response 或 CORS allowed/exposed。
- `http-retry-after`（现有）：429/503 的 platform response 必须声明 `Retry-After`；operation 不得声明缺少它的 429/503。
- `cors-policy`（在 security）：`allowed_headers`/`exposed_headers` 必须是本注册表的子集。

**删除/搬迁**

- 原 `headers.request[].required` 删除（全局 required 无意义；operation 自己声明）。
- `transport_headers` 改名 `transport`。
- `X-Request-Id` 从 CORS allowed/exposed 移除，作为 request 头注册（见 §7 决策）。

---

### 3.4 `platform.http.middleware`

`targets`: `dir=contracts/platform/protocol/http`、`glob=middleware.yaml`、`id=platform.http.middleware`

**fields（顺序）**

```text
id: string, required, const platform.http.middleware
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
chain: list<object>, required, unique_key name, min_items 1
  item_fields:
    name: string, required, enum [request_id, problem_writer, real_ip, access_log, recoverer, security_headers, cors, body_limit, timeout, authentication, authorization, rate_limit, request_validation]
    description: string, required
auth: object, required
  scheme: string, required, const Bearer
  header: string, required, pattern ^[A-Za-z0-9_-]+$
  security_scheme: string, required, pattern ^[A-Za-z0-9_-]+$
  injected_params: list<string>, required, unique, min_items 1, pattern ^[a-z][a-z0-9_]*$
authorization: object, required
  binding_source: string, required, const platform.security.access
  deny_by_default: boolean, required, const true
rate_limit: object, required
  algorithm: string, required, enum [fixed_window, sliding_window, token_bucket]
  key_by: list<string>, required, unique, min_items 1, enum [ip, account, route, device]
  fail_open: boolean, required, const false
  headers: list<string>, required, unique, min_items 1
  error: string, required, pattern ^platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*$
timeouts: object, required
  server_read_header: string, required, pattern ^[0-9]+(ms|s|m|h)$
  server_read: string, required, pattern ^[0-9]+(ms|s|m|h)$
  server_write: string, required, pattern ^[0-9]+(ms|s|m|h)$
  server_idle: string, required, pattern ^[0-9]+(ms|s|m|h)$
  handler: string, required, pattern ^[0-9]+(ms|s|m|h)$
  external_call: string, required, pattern ^[0-9]+(ms|s|m|h)$
limits: object, required
  max_body_bytes: integer.32, required, min 1
  max_upload_bytes: integer.32, required, min 1
  max_header_bytes: integer.32, required, min 1
```

**实例骨架**

```yaml
id: platform.http.middleware
summary: "HTTP 请求管线：中间件顺序、认证注入、限流、超时与体积"
schema_version: 1
stability: draft
do_not:
  - "认证只负责验签与注入 account_id/access_token；权限由 authorization 读取 platform.security.access"
  - "限流机制只在本文件定义；access 只写 per-service 的 requests/window_seconds"
chain:
  - { name: request_id, description: "服务端生成 request id，写入 context 与日志" }
  - { name: problem_writer, description: "统一错误信封与 Retry-After 写入" }
  - { name: real_ip, description: "仅在可信边缘代理之后解析来源 IP" }
  - { name: access_log, description: "结构化访问日志" }
  - { name: recoverer, description: "panic → COMMON_INTERNAL" }
  - { name: security_headers, description: "读取 security.security_headers" }
  - { name: cors, description: "读取 security.cors" }
  - { name: body_limit, description: "读取 limits.max_body_bytes" }
  - { name: timeout, description: "读取 timeouts.handler" }
  - { name: authentication, description: "Bearer JWT 验签并注入 auth.injected_params" }
  - { name: authorization, description: "读取 platform.security.access 的 permissions，deny by default" }
  - { name: rate_limit, description: "读取 rate_limit 与 access 的 per-service 覆盖" }
  - { name: request_validation, description: "OpenAPI strict-server + request validator" }
auth:
  scheme: Bearer
  header: Authorization
  security_scheme: Bearer
  injected_params: [ account_id, access_token ]
authorization:
  binding_source: platform.security.access
  deny_by_default: true
rate_limit:
  algorithm: sliding_window
  key_by: [ ip, account ]
  fail_open: false
  headers: [ Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset ]
  error: platform.errors.base.COMMON_RATE_LIMITED
timeouts:
  server_read_header: 5s
  server_read: 15s
  server_write: 30s
  server_idle: 60s
  handler: 10s
  external_call: 3s
limits:
  max_body_bytes: 1048576
  max_upload_bytes: 10485760
  max_header_bytes: 16384
```

**rules**

- `http-middleware`：chain 必须恰好包含词表中的 13 个名字，顺序即执行顺序；不得重复；`security_headers/cors/body_limit/timeout/authentication/authorization/rate_limit/request_validation` 必须能在对应策略块中找到配置；`auth.header` 必须在 `headers.yaml.request` 注册为 `source: auth`；`auth.security_scheme` 必须存在于 `openapi.components.securitySchemes`；checker 的 auth-injected 参数集合直接读 `auth.injected_params`，不再硬编码；`authorization.binding_source` 必须存在；`rate_limit.headers` 必须全部注册且 CORS 暴露；`rate_limit.error` 必须是 wire 且映射到 429；`rate_limit.fail_open=false`。
- `http-timeouts`：duration 可解析且为正；`server_read_header < server_read ≤ server_write`；`handler < server_write`；`external_call ≤ handler`。
- `http-limits`：全部为正；`max_body_bytes ≤ max_upload_bytes`。
- `access-rate-limit-policy`（保留在 `platform.security.access` 的规则里）：任何 binding 带 `rate_limit` 时，`platform.http.middleware.rate_limit` 必须存在。

> `chain` 是目标管线顺序，不是当前 `server.go` 的逐行快照。`security_headers/cors/body_limit/timeout/authentication/authorization/rate_limit` 尚未接线，由 ADR 0026 的实现待接项跟踪；契约先固定顺序与配置，checker 只校验契约内部的引用完整性，不解析 Go 源码。

**删除/搬迁**

- `platform.security.access.rate_limit_defaults` 删除；`_meta/platform.security.access.yaml` 对应字段与规则删除。
- checker 的 `isAuthInjectedParam()` 删除，改读 `auth.injected_params`。

---

### 3.5 `platform.http.security`

`targets`: `dir=contracts/platform/protocol/http`、`glob=security.yaml`、`id=platform.http.security`

**fields（顺序）**

```text
id: string, required, const platform.http.security
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
https: object, required
  termination: string, required, const edge
  required_environments: list<string>, required, unique, min_items 1
  tls_min_version: string, required, enum ["1.2", "1.3"]
  plaintext: string, required, const forbidden
  api_redirect: string, required, const forbidden
cors: object, required
  allowed_origins_source: string, required, const platform.environments
  allow_credentials: boolean, required
  max_age_seconds: integer.32, required, min 0
  allowed_methods: list<string>, required, unique, min_items 1, enum [GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD]
  allowed_headers: list<string>, required, unique, min_items 1
  exposed_headers: list<string>, required, unique
security_headers: list<object>, required, unique_key name
  item_fields:
    name: string, required
    value: string, required
    environments: list<string>, required, unique, min_items 1
csrf: object, required
  mode: string, required, enum [not_applicable, double_submit]
  reason: string, required
  token_header: string, optional
  token_cookie: string, optional
  safe_methods: list<string>, optional, unique
xss: object, required
  response_media_types: list<string>, required, unique, min_items 1
  html: string, required, const forbidden
```

**实例骨架**

```yaml
id: platform.http.security
summary: "HTTP 传输层安全：HTTPS、CORS、安全头、CSRF 与 XSS 决策"
schema_version: 1
stability: draft
do_not:
  - "证书与私钥不进仓库；证书由平台/边缘注入"
  - "API 不产生 3xx 重定向；HTTPS 跳转只在边缘层"
https:
  termination: edge
  required_environments: [ staging, prod ]
  tls_min_version: "1.2"
  plaintext: forbidden
  api_redirect: forbidden
cors:
  allowed_origins_source: platform.environments
  allow_credentials: false
  max_age_seconds: 600
  allowed_methods: [ GET, POST, PUT, PATCH, DELETE, OPTIONS ]
  allowed_headers: [ Authorization, Content-Type, Accept ]
  exposed_headers: [ Deprecation, Sunset, Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset ]
security_headers:
  - { name: "X-Content-Type-Options", value: "nosniff", environments: [ dev, test, staging, prod ] }
  - { name: "Referrer-Policy", value: "no-referrer", environments: [ dev, test, staging, prod ] }
  - { name: "Content-Security-Policy", value: "default-src 'self'; frame-ancestors 'none'; object-src 'none'", environments: [ dev, test, staging, prod ] }
  - { name: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains", environments: [ staging, prod ] }
csrf:
  mode: not_applicable
  reason: "认证只使用 Authorization Bearer；不使用 Cookie，CSRF 不适用"
xss:
  response_media_types: [ application/json, text/plain, application/octet-stream ]
  html: forbidden
```

**rules**

- `https-policy`：`required_environments` 集合必须等于 `platform.environments` 中 `security.require_https=true` 的环境集合；每个 HSTS 环境必须是 HTTPS 环境；`termination=edge`、`plaintext=forbidden`、`api_redirect=forbidden`。
- `cors-policy`：`allow_credentials=false`（`csrf.mode=double_submit` 时允许 true）；`allowed_methods` ⊆ `routing.methods` 的大写集合 + OPTIONS/HEAD；`allowed_headers` ⊆ `headers.request` 名称（大小写不敏感）且必须含 Authorization/Content-Type；`exposed_headers` ⊆ `headers.response` 名称。
- `csrf-policy`：`not_applicable` 时 `allow_credentials=false`、`headers.forbidden` 含 Cookie/Set-Cookie、`token_*`/`safe_methods` 不得出现；`double_submit` 时 `token_header/token_cookie/safe_methods` 必填，Cookie/Set-Cookie 必须注册而非禁用。
- `xss-policy`：`response_media_types` ⊆ `wire.body_types` 的值集合且不含 `text/html`；`html=forbidden`。
- `http-security-headers`（现有，迁到本文件）：名称唯一、环境已声明、staging/prod 必须有 HSTS、CSP 必须含 `frame-ancestors 'none'` 与 `object-src 'none'`、nosniff 全环境。

---

### 3.6 `platform.http.routing`

`targets`: `dir=contracts/platform/protocol/http`、`glob=routing.yaml`、`id=platform.http.routing`

**fields（顺序）**

```text
id: string, required, const platform.http.routing
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
path: object, required
  case: string, required, const lower
  separator: string, required, const "-"
  trailing_slash: boolean, required, const false
  segment: string, required
  parameter: string, required
mount: object, required
  version_prefix: string, required, const forbidden
  client_segment: string, required, const paths
methods: map<object>, required, key_patterns ^(get|post|put|patch|delete)$
  item_fields:
    body: boolean, required
    statuses: list<integer.32>, required, min_items 1
access: object, required
  binding_source: string, required, const platform.security.access
  deny_by_default: boolean, required, const true
overview: object, required
  generated: string, required, const docs/contracts/generated/http-routes.md
  columns: list<string>, required, unique, min_items 1
```

**实例骨架**

```yaml
id: platform.http.routing
summary: "HTTP 路由：路径/方法约定与访问覆盖"
schema_version: 1
stability: draft
do_not:
  - "路径段只允许小写 kebab；参数只允许 snake_case"
  - "HEAD/OPTIONS 不在源契约声明；由框架/生成器处理"
path:
  case: lower
  separator: "-"
  trailing_slash: false
  segment: "^[a-z0-9]+(-[a-z0-9]+)*$"
  parameter: "^[a-z][a-z0-9_]*$"
mount:
  version_prefix: forbidden
  client_segment: paths
methods:
  get: { body: false, statuses: [ 200, 204 ] }
  post: { body: true, statuses: [ 200, 201, 202, 204 ] }
  put: { body: true, statuses: [ 200, 204 ] }
  patch: { body: true, statuses: [ 200, 204 ] }
  delete: { body: false, statuses: [ 204 ] }
access:
  binding_source: platform.security.access
  deny_by_default: true
overview:
  generated: docs/contracts/generated/http-routes.md
  columns: [ method, path, service, owner, auth, permissions, audit, rate_limit, success, errors, deprecated ]
```

**rules**

- `http-routing`：`path.segment`/`path.parameter` 必须能编译且整体锚定；`cap.protocols.http` 的每个 path 段（除 `{param}`）必须匹配 `segment`，参数必须匹配 `parameter`；不得有尾斜杠/空段/扩展名；method 必须 ∈ `methods`（HEAD/OPTIONS 直接拒绝）；`methods.<m>.body=false` 时不得有 request body；2xx 必须 ∈ `methods.<m>.statuses`；非 2xx 必须是基线或 operation errors；每个 operation 的 service 必须有 access binding（现有 `access-coverage`）；有权限的 service 必须声明 Authorization（现有 `http-security`）；`overview.columns` 必须等于生成器的列集合；`docs/contracts/generated/http-routes.md` 必须最新（`make gen-http-routes-check`）。

**路由总览生成规则**

- 输入：`cap.protocols.http` 原始契约 + `platform.security.access` + `platform.http.{wire,headers,middleware,versioning}`。
- 排序：path 字典序，再 method 字典序；输出字节级稳定。
- 列：`method | path | service | owner | auth | permissions | audit | rate_limit | success | errors | deprecated`。
- `auth` = operation 是否声明 `Authorization`；`permissions/audit/rate_limit` 取 access binding；`rate_limit` 写 `requests/window_seconds`；`success` 写排序后的 2xx；`errors` 写非 2xx 的 `error` ID（排序）；`deprecated` = 文件或 operation `stability: deprecated`。
- 生成物只写 `docs/contracts/generated/http-routes.md`，不进入 `contracts/`。
- `http-operation`（现有）：operationId 由 file+path+method 派生，path+method 全局唯一，service 必须存在。
- `http-mount` / `http-path-params` / `http-version`（现有，更新引用）。

---

### 3.7 `platform.http.versioning`

`targets`: `dir=contracts/platform/protocol/http`、`glob=versioning.yaml`、`id=platform.http.versioning`

**fields（顺序）**

```text
id: string, required, const platform.http.versioning
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
api: object, required
  scheme: string, required, enum [url_major]
  current: string, required, pattern ^v[0-9]+$
  supported: list<string>, required, unique, min_items 1, pattern ^v[0-9]+$
  stability_levels: list<object>, required, min_items 1
    item_fields:
      level: string, required, enum [experimental, stable, deprecated]
      note: string, required
contract: object, required
  schema_version: integer.32, required, const 1
  evolution: string, required, enum [additive_only]
compatibility: object, required
  accepted_breaking_changes: list<object>, required
    item_fields:
      id: string, required
      baseline: string, required
      reason: string, required
      scope: list<string>, required, min_items 1, pattern ^v[0-9]+$
  breaking_changes: object, required
    definition: list<string>, required, min_items 1
    requires: string, required, enum [major_version_bump]
  non_breaking: list<string>, required, min_items 1
deprecation: object, required
  header_required: boolean, required
  headers: list<object>, required, min_items 1
    item_fields:
      name: string, required
      format: string, required
      example: string, required
  min_window_days: integer.32, required, min 90
  process: list<string>, required, min_items 1
detection: object, required
  command: string, required
  baseline_command: string, required
  tool: string, required
  baseline: string, required
  fail_on: list<string>, required, min_items 1
  note: string, required
```

**实例骨架**（在原文件基础上只增 `api.supported`，删除 `client_requirements`）

```yaml
api:
  scheme: url_major
  current: v1
  supported: [ v1 ]
  stability_levels:
    - { level: experimental, note: "可随时变更，需显式标注" }
    - { level: stable, note: "遵守弃用流程" }
    - { level: deprecated, note: "已弃用，倒计时中" }
# contract/compatibility/deprecation/detection 原样迁移
```

**rules**

- `versioning-refs`：`api.current ∈ api.supported`；每个 `mount.api_version ∈ api.supported`；每个 supported 至少有一个 mount；`accepted_breaking_changes.scope ⊆ supported` 且 id 唯一；`deprecation.headers` 必须在 `headers.yaml.response` 注册且格式/示例合法；`min_window_days ≥ 90`；`detection` 的 make 目标存在；`project.yaml` 的每个 api app 只能包含 supported 版本且同一 app 不混版本。
- `contract-compat` 继续负责枚举 append-only 与 oasdiff。

**删除**

- `client_requirements` 自由文本（迁到 `docs/guides/architecture.md` 的客户端兼容说明；契约只留可校验项）。

---

### 3.8 `platform.http.openapi`

`targets`: `dir=contracts/platform/protocol/http`、`glob=openapi.yaml`、`id=platform.http.openapi`

**fields（顺序）**

```text
id: string, required, const platform.http.openapi
summary: string, required
schema_version: integer.32, required, const 1
stability: string, required, enum [draft, stable, deprecated]
do_not: set<string>, required, unique
version: string, required, const "3.1.0"
servers: object, required
  from: string, required, const mount.api_version
  path: string, required, const "/<api_version>"
naming: object, required
  schema: string, required
  response: string, required
  header: string, required
  security_scheme: string, required
components: object, required
  schemas: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  responses: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  parameters: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  examples: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  requestBodies: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  headers: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  securitySchemes: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  links: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  callbacks: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
  pathItems: map<any>, optional, key_patterns ^[A-Z][A-Za-z0-9]*$
```

**实例骨架**

```yaml
id: platform.http.openapi
summary: "OpenAPI 3.1 文档与平台组件"
schema_version: 1
stability: draft
do_not:
  - "源 HTTP 契约不得声明 components；组件由 normalizer 生成"
  - "非 platform schema 不得手写 properties"
version: "3.1.0"
servers:
  from: mount.api_version
  path: "/<api_version>"
naming:
  schema: "^[A-Z][A-Za-z0-9]*$"
  response: "^[A-Z][A-Za-z0-9]*$"
  header: "^[A-Z][A-Za-z0-9]*$"
  security_scheme: "^[A-Z][A-Za-z0-9]*$"
components:
  # schemas/responses/headers/securitySchemes 原样迁移
```

**rules**

- `http-shared`（现有，迁到本文件）：components 只允许 10 个 section；securitySchemes 类型合法；responses/parameters/headers/requestBodies/links/callbacks/pathItems 结构合法；`$ref` 可解析。
- `http-components`（现有）：direct type ID 生成的 schema 必须且只能有一个 source 溯源键；非 platform schema 不得写 properties；`cap.protocols.http` 的 `$ref` 必须指向存在的组件。
- `http-openapi`：`version=3.1.0`；`naming` 正则整体锚定且组件名匹配；`components.securitySchemes.Bearer` 必须存在且是 `http/bearer/JWT`；`components.schemas.ApiErrorResponse` 必须是封闭 object、required `code/msg/data`、`code.minimum = envelope.code_min`、`code.maximum = envelope.code_max`、`data.type = null`；`components.headers.RetryAfter` 必须存在且 schema 为 string；每个 `responses` 组件必须有非空 description 且 content schema `$ref` 指向 `ApiErrorResponse`；429/503 必须引用 `RetryAfter`。
- `http-response-components`（在 errors）：状态 ↔ 组件双射。

---

## 4. 与 `cap.protocols.http` 的双向校验

| 平台契约 | → `cap.protocols.http` | `cap.protocols.http` → 平台契约 |
|---|---|---|
| `wire` | 状态码、媒体类型、分页参数与响应形状 | 每个 body.kind 必须在 `body_types`；每个 status 必须在 `status_codes`；每个分页返回必须是 `Page` |
| `errors` | 每个非 2xx 的 status 必须有 `code_mapping_rules.response` 映射；每个 error 必须有 code 映射 | 每个 `response` 组件必须被某个 status 使用；每个 `codes` key 必须是 wire 错误；`maps_from` 必须是 internal |
| `headers` | 每个 operation header 必须注册；429/503 必须 `Retry-After`；201 才能 `Location`；deprecated 才能 `Deprecation/Sunset` | 注册表不得出现未使用的传输层头；CORS 列表必须是注册表子集 |
| `middleware` | 有权限的 service 必须 `Authorization`；auth-injected 参数不得来自 HTTP 参数；限流 binding 必须有 middleware | 每个 `injected_params` 必须被某个 service 使用；`rate_limit.error` 必须被 access 引用 |
| `security` | CORS allowed/exposed 必须是 header 注册表子集；HTTPS 环境集合必须等于 environments | HSTS 必须出现在安全头；`text/html` 不得出现在 `body_types` |
| `routing` | 路径段/参数/方法/状态必须匹配；每个 operation service 必须有 access binding | 每个 access binding 必须被 operation 暴露；HEAD/OPTIONS 不得出现在源契约 |
| `versioning` | 每个 mount.api_version 必须 ∈ supported；每个 supported 必须有 mount | `api.current` 必须是某个 mount 的版本；弃用头必须注册在 headers |
| `openapi` | 每个 `$ref` 必须解析；每个 schema 必须有一个 source；operationId 格式 | 每个组件必须被引用；Bearer 必须与 middleware 一致；ApiErrorResponse 必须与 wire 一致 |

---

## 5. 脚本改造

### 5.1 Go 工具

| 文件 | 动作 |
|---|---|
| `internal/spec/policy.go` | 拆成 `LoadHTTPWire/Errors/Headers/Middleware/Security/Routing/Versioning/OpenAPI`，组合 `HTTPPolicy`；删除单文件路径 |
| `internal/spec/validate.go` | 删除 `DefaultResponseName`/`defaultResponseNames`；调用方改读 `code_mapping_rules.response` |
| `internal/spec/normalize.go` | 非 2xx 的 `$ref` 名称改由 `code_mapping_rules.response` 提供；错误文案路径更新 |
| `internal/openapibuild/openapi.go` | components 读 `openapi.yaml`；基线响应读 `errors.yaml`；认证方案读 `middleware.yaml` |
| `internal/graph/anchors.go` | `errorCodeSet` 读 `http/errors.yaml` |
| `check/platform.go` | `platformSingletonTypes` 换 8 个新类型 |
| `check/http.go` | 改用 policy 子结构；`isAuthInjectedParam` 改读 `auth.injected_params`；所有路径文案更新 |
| `check/http_conventions.go` | 拆成 `http_wire.go` / `http_headers.go` / `http_security.go` / `http_middleware.go` / `http_routing.go` / `http_openapi.go` |
| `check/versioning.go` | 新路径 + `supported` 双向校验 |
| `check/errors.go` | 新错误映射路径 + `code_mapping_rules.response` 双射 |
| `check/access.go` | 删除 `rate_limit_defaults` 校验；改读 `middleware.rate_limit` |
| `scripts/cmd/gen_http_routes` | 新增：HTTP 契约 + access → `docs/contracts/generated/http-routes.md` |
| `Makefile` | 新增 `gen-http-routes` / `gen-http-routes-check`，接入 `gen-check-core` |
| `contracts/index.yaml` | entries / orphan_whitelist / enforcement_gates 更新 |
| `audit_meta_text/main.go` | 词汇表删除 `http_conventions`，补新字段名 |

**规则文本引用更新（容易漏）**

- `_meta/cap.protocols.http.yaml`：
  - 所有 `platform.http_conventions` 字样替换为新契约路径
  - `http-status` → `platform.http.wire.status_codes`
  - `http-body-types` → `platform.http.wire.body_types`
  - `http-shared` 声明迁到 `_meta/platform.http.openapi.yaml`（规则文本 → `platform.http.openapi.components`）
  - `http-errors` → `platform.http.errors` + `platform.http.wire.error_responses`
  - 删除 `http-default-errors`（由 `http-response-components` 替代）
- `_meta/platform.errors.yaml`：`error-code-mapping` → `platform.http.errors`
- `_meta/platform.security.access.yaml`：`access-rate-limit-policy` → `platform.http.middleware.rate_limit`
- `gen_errors/main.go`：文件头与 `errors.md` 模板里的 `platform/protocol/http_conventions.yaml` → `platform/protocol/http/errors.yaml`
- `httpserver/problem.go`、`httpserver/server.go`：注释里的旧路径
- `docs/contracts/generated/errors.md`、`apps/api/internal/generated/errors_gen.go`、`apps/web/admin/src/generated/errors.ts`：由 `make gen-errors` 重新生成
- `docs/adr/{0001,0016,0023,0024,0025,0026}`：顶部加一行历史路径说明或 `Superseded by 0028`；不改写历史正文
- `check/type_scan_test.go`：`json_type` 白名单从 `http_conventions.yaml` 改为 `http/openapi.yaml`

### 5.2 测试

- 全部 fixture 路径改为 `contracts/platform/protocol/http/*.yaml`。
- 每个新规则至少一正一反：`http-wire`、`http-pagination`、`http-response-components`、`http-headers`、`http-middleware`、`http-timeouts`、`http-limits`、`https-policy`、`cors-policy`、`csrf-policy`、`xss-policy`、`http-security-headers`、`http-routing`、`versioning-refs`、`http-shared`、`http-components`、`http-openapi`。
- `make gen-rule-ids` 重新生成 `rule_ids_gen.go`。
- `enforcement_gates.tested` 指向真实测试文件。

### 5.3 文档

- `contracts/platform/README.md`：目录树、职责表、错误模型引用。
- `contracts/README.md`：目录树、OpenAPI 生成链、error code 路径。
- `contracts/_meta/README.md`：`_meta` 文件表、HTTP 段说明。
- `contracts/capabilities/README.md`：HTTP 绑定引用路径。
- `docs/index.md`、`docs/guides/architecture.md`、`docs/contracts/generated/README.md`。
- 在 0024/0025/0026 顶部加一行“Superseded by 0028”的记录性说明；本文确认后改为 Accepted。

---

## 6. 删除清单

- `contracts/platform/protocol/http_conventions.yaml`
- `contracts/platform/protocol/versioning.yaml`
- `contracts/_meta/platform.http_conventions.yaml`
- `contracts/_meta/platform.versioning.yaml`
- `check/http_conventions.go`（拆分后删除）
- `spec.DefaultResponseName` 与 `defaultResponseNames`
- `platform.security.access.rate_limit_defaults`（契约 + `_meta` + checker）
- `isAuthInjectedParam()` 硬编码
- `_meta/cap.protocols.http.yaml` 的 `http-default-errors` 规则（由 `http-response-components` 替代）
- `body_types` 里的 `note` 键
- header 注册表全局 `required`
- 源契约 `head`/`options` 声明（`_meta/cap.protocols.http.yaml` 的 `head`/`options` 字段）
- `versioning.client_requirements`
- `X-Request-Id` 的 CORS allowed/exposed（以 request 头注册，不回写）

---

## 7. 两个已定假设

1. **`X-Request-Id` 不回写**：按最小改动，保留运行时“服务端生成、只进日志”的行为；契约把 `X-Request-Id` 作为 request 头注册（`source: server`、`cors: false`），并从 CORS 的 allowed/exposed 移除。若未来要回写，需同步改契约、runtime 与测试。
2. **本次违反 playbook 的“5 个契约文件”上限**：这是原子迁移（8 新 + 2 删 + checker/generator 同步），拆 PR 会产生不可编译的中间态。实施时在 PR 描述里显式记录该例外。

---

## 8. 验收

```bash
make gen-graph
make gen
make lint-tools
make test-tools
make check-rule-ids
make gen-graph-check
make contract-check
make gen-check
make check-index
./scripts/check-docs.sh
```

全部通过后，`0028` 状态改为 Accepted，旧文件删除，文档同步。
