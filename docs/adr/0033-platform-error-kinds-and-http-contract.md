# 0033 platform 错误分类与 HTTP 平台契约收敛

- 状态：Accepted（2026-12-15 已实施）
- 日期：2026-12-15
- 关联：`contracts/_meta/platform.errors.yaml`、`contracts/_meta/platform.i18n.yaml`、`contracts/_meta/platform.protocol.http.request.yaml`、`contracts/_meta/platform.protocol.http.response.yaml`、`contracts/_meta/platform.protocol.http.middleware.yaml`、`contracts/platform/protocol/http/*.yaml`、`scripts/cmd/internal/check/*.go`、`scripts/cmd/internal/spec/policy.go`

## 背景

`platform.http.*` 名称弱化了协议归属；错误类型 `wire | internal` 混合了后端协议错误、仅后端错误与前端自产生错误；`header_values` 的平铺字符串列表无法表达 Accept 与响应 Content-Type、Content-Type 与 body.kind 的对应关系；`headers[].cors` 与 `platform.configs` 中的 CORS 头列表形成双重真相源。本文收敛这些平台契约规则，旧 ADR 0024/0029/0030/0031 中与之冲突的表述仅作历史记录。

## 决策

1. **契约改名**：`platform.http.request/response/middleware` 全部更名为 `platform.protocol.http.*`，`_meta` 文件名、ID、index、脚本与生成物同步迁移，不保留旧名兼容层。
2. **错误类型**：`platform.errors.*.errors[].kind` 枚举为 `frontend | wire | backend`。
   - `wire`：后端产生且随协议返回前端，必须在 `platform.protocol.http.response.codes` 登记 code/status；
   - `backend`：后端产生且不随协议返回前端（原 `internal`），只能在 data/capabilities 错误来源与 `wire_mappings` 中出现；
   - `frontend`：前端自产生、不返回后端但展示给用户，不进入 HTTP response 或 `response.codes`。
3. **错误/文案引用归属**：契约中对 `platform.errors.<module>.errors.<CODE>` 与 `platform.i18n.<module>.strings.<id>` 的引用（含 `description` 等字段，YAML 注释不算）必须指向自身模块或 `base`/`system`；`platform.protocol.http.response` 的 `codes`/`wire_mappings` 为全局错误注册表例外。`errors`/`i18n` 文件的 `owner_module` 必须等于文件名 stem。
4. **used_by 统计**：errors/i18n 的 `used_by` 只统计契约结构化字段中的引用；`description`、`do_not`、`comment` 等说明性文本、YAML 注释、scenarios 与自身文件不计入。
5. **response.msg 一致性**：`cap.protocols.http` 非 2xx 响应的 `msg` 必须等于 `status + code` 对应 wire 错误的 `i18n` 引用；2xx 的 `msg` 必须是存在的 `platform.i18n` 引用。
6. **header_values 结构化**：
   - `accepts[]` 为 `{ value, response_content_types }`；Accept 必须 `source: client`，cap 的 Accept 值只能取自 accepts，响应 Content-Type 必须命中已声明 Accept 对应的 `response_content_types`；
   - `content-types[]` 为 `{ value, kind }`；Content-Type 值只能取自该表并与 request/response `body.kind` 对应，`body.kind` 枚举与 kind 集合由脚本对账。
7. **CORS 单一真相源**：删除 `platform.configs` 的 `allowed_headers` / `exposed_headers`；request 与 response 的 `headers[].cors` 分别是 allowed_headers / exposed_headers 的唯一来源。
8. **wire_mappings**：规则为 `wire 错误 → 映射到它的 backend 错误列表`（原 internal），`min_items=1`，必须覆盖全部 backend 错误且每个 backend 只映射一次。
9. **middleware 配置边界**：超时、体积/上传/头上限、CORS 数值、TLS/HSTS、弃用窗口、限流档位等数值参数归 `platform.configs`；HTTP 状态码、错误码、Retry-After 等协议语义归 `platform.protocol.http.response`；middleware 只描述执行顺序与语义并引用两者。

## 否决方案

- 保留旧 `platform.http.*` 名称或兼容别名：会继续让新旧 ID 并存，违背契约单一真相源。
- 将前端错误并入 `wire` 且允许无 code：无法区分协议错误与前端自产生错误，也使“所有 wire 都有 HTTP code”无法硬校验。
- 继续在 `platform.configs` 维护 CORS 头列表：与 `headers[].cors` 冲突，产生双重真相源。
- 用 `header_values` 平铺字符串列表：无法表达 Accept ↔ 响应 Content-Type 与 Content-Type ↔ body.kind 的映射。
