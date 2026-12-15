# ADR 0029：HTTP 平台契约合并为 request / response / route / middleware

> **2026-12-15 修订**：`platform.http.*` 已更名为 `platform.protocol.http.*`；`header_values` 改为结构化对象列表；错误 kind 与引用归属规则见 [ADR 0033](0033-platform-error-kinds-and-http-contract.md)。
> **2026-12-14 修订**：`platform.protocol.http.route` 与 `platform.protocol.http.openapi` 已删除；版本从 `cap.http_route.paths` 的最高共享 vN 派生，路径/方法/认证约束并入 `cap.http_route` 与 `cap.protocols.http` 的规则；标准 OpenAPI 组件由 `platform.protocol.http.response` 生成；`platform.protocol.http.middleware` 只保留 chain 与逐项描述。本文中的四份契约与 `route.yaml`/`openapi.yaml` 描述仅作历史记录。

> **部分被 [ADR 0030](0030-http-error-code-authority.md) 修订**：`code_mapping_rules`、`codes`、`wire_mappings` 改为手工维护的第一真相源；头来源统一为 `client / proxy / server`；`status_mapping_rules` 的组件字段改名为 `openapi_components`。本文中的生成方向与旧来源描述仅作历史记录。

- 状态：已接受（码表生成与头来源条款由 ADR 0030 修订）
- 日期：2026-12-14
- 取代：[ADR 0028](0028-http-platform-contract-split.md)

## 背景

ADR 0028 把 HTTP 平台契约拆成 `wire` / `errors` / `headers` / `middleware` / `security` / `routing` / `versioning` 七份。拆分后出现三类重复与漂移：

- `wire` 与 `errors` 都描述响应信封和错误返回，operation 侧还要维护 `errors[].maps_from`，internal → wire 的映射分散在 operation 与平台两处。
- `headers` 同时承载请求头与响应头，`security` 与 `middleware` 都声明请求管线，`routing` 与 `versioning` 都约束路径和版本。
- 业务码与状态码缺少双向校验，模块区间、码表、wire/internal 覆盖关系无法从一个契约完整推导。

## 决策

HTTP 平台契约收敛为四份：

| 文件 | 类型 | 内容 |
|---|---|---|
| `platform/protocol/http/request.yaml` | `platform.protocol.http.request` | 请求头、传输层头、分页请求参数 |
| `platform/protocol/http/response.yaml` | `platform.protocol.http.response` | `status_mapping_rules`、`code_mapping_rules`、`codes`、`wire_mappings`、响应头 |
| `platform/protocol/http/route.yaml` | `platform.protocol.http.route` | 路径/方法约定、访问覆盖、版本、兼容与弃用 |
| `platform/protocol/http/middleware.yaml` | `platform.protocol.http.middleware` | 中间件链、认证注入、限流、预算、HTTPS/CORS/安全头/CSRF/XSS |

具体规则：

- `status_mapping_rules` 登记全部可返回的 HTTP status；每个 status 必须绑定一个 OpenAPI response component，component 不得复用。
- `code_mapping_rules` 直接以 `base` + `platform.registry.modules` 为 key，每个模块一个 10000 宽的连续闭区间 `ranges`，`codes` 汇总该模块全部 wire 错误。
- `codes` 汇总全部 `kind: wire` 错误，值为 `{code, status}`；`code` 必须落在所属模块区间，`status` 必须来自 `status_mapping_rules`，`status + code` 全局唯一。
- `code_mapping_rules.<module>` 直接包含 `ranges` 与 `codes`，每个模块区间宽 10000；删除错误时旧 code 进入 `reserved`，新错误不复用旧码。
- `platform.protocol.http.response` 不再保留 `response` / `envelope` / `error_responses` / `body_types` / `pagination`；成功码 `0`、空响应 `204`、媒体类型和 `Page` 约定由脚本常量维护。
- 操作响应不再声明 `errors`；`response.<status>` 是变体列表，每项为 `{code, msg, headers?, body?}`。2xx 只有一个 `code=0` 变体；非 2xx 每个业务错误一个变体，`code` 来自 `codes`，`msg` 必须是 `platform.i18n` 引用。
- `wire_mappings` 汇总全部 `kind: internal` 错误，每个 internal 恰好映射到一个非 2xx wire 错误；不兼容旧的 operation 级 `maps_from`。
- 请求头与传输层头进 `request.yaml`，响应头进 `response.yaml`；版本与路由合并进 `route.yaml`；安全与中间件合并进 `middleware.yaml`。

## 后果

- ~~`gen-graph` 从 `platform.registry` 与 `platform.errors` 生成 `ranges`、`codes`、`wire_mappings`，人工只维护模块区间边界。~~ 该生成方向已由 ADR 0030 反转为手工真相源；`gen-graph` 只保留 `code_mapping_rules` 的 module key 与 ranges 生成，`codes`/`reserved`/`codes` 映射/`wire_mappings` 均手工维护。
- `contract-check` 双向校验：status 与 component、code 与区间、wire 与 internal 覆盖、operation `code` 与 `codes`、cap 请求/响应头与平台注册表。
- `cap.protocols.http` 的请求/响应头统一由平台注册表约束；`source=client` 的请求头（`middleware.auth.header` 除外）必须被至少一个 operation 使用，`source=client` 的响应头由平台原样回显、源契约不得声明，`proxy/server` 请求头由平台注入；`platform.protocol.http.request.header_values` 的 accepts 声明响应 Accept 媒体类型，content-types 声明 request/response Content-Type 媒体类型，cap 必须取自此表并保持 Accept 与响应 Content-Type 对应。
- 旧的 `platform.protocol.http.wire` / `errors` / `headers` / `security` / `routing` / `versioning` 类型与文件全部删除，不做兼容层。
