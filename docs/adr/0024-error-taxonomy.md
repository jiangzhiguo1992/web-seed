> **已被 [ADR 0029](0029-http-platform-contract-consolidation.md) 取代**：HTTP 平台契约已合并为 `request` / `response` / `route` / `middleware`，本文中的旧文件路径与类型名仅作历史记录。


> **2026-12-15 修订**：`errors[].kind` 调整为 `frontend | wire | backend`：wire 为后端产生且随协议返回前端（必须映射 `platform.protocol.http.response.codes`），backend 为后端产生且不随协议返回（原 internal，可经 `wire_mappings` 转 wire），frontend 为前端自产生并展示给用户（不进入 HTTP 协议）。引用归属约束覆盖全部契约层（同 owner_module 或 base/system），`used_by` 只统计契约字段引用（排除 description/do_not/comment/自身文件/scenarios）。
# 0024 错误分类与错误契约

- 状态：Accepted
- 日期：2026-12-08
- 关联：`contracts/_meta/platform.errors.yaml`、`contracts/_meta/platform.i18n.yaml`、`contracts/platform/errors/*.yaml`、`contracts/platform/i18n/*.yaml`、`_meta/cap.services.yaml`、`_meta/cap.protocols.http.yaml`、`_meta/feature.flows.yaml`、`_meta/feature.pages.yaml`

## 背景

旧错误目录把五个正交维度揉进了同一条目与文件路径：

1. **身份**：错误 ID 写成 `platform.errors.<file>.errors.<CODE>`，文件 stem 被编码进 ID。
2. **归属**：文件按"子域"分（auth / verification / token），但 code 前缀统一是 `AUTH_*`，i18n 也是 `errors.auth.*`，文件与语义域不一致。
3. **暴露**：`biz_code / status / i18n / message` 全部 required，导致"后端专有错误"无法登记，只能散落在 Go 的 `errors.New`。
4. **传输映射**：`status / biz_code` 与错误定义混在一起，且 API 层可以绕过 catalog 手填 `Problem{Code, Status, Message}`，产生 503 + `COMMON_INTERNAL(1007/500)` 这类漂移。
5. **呈现**：`show` 属于页面 step，但曾被误认为错误属性；同一 code 在不同页面确实有不同 `show`。

## 决策

**错误类型是数据模型的一个列表，`kind` 是唯一分类字段；HTTP 映射归 protocol；文件 stem 即模块。**

### 1. 五个正交维度

| 维度 | 载体 |
|---|---|
| 身份 | `platform.errors.<module>.errors.<CODE>`，全局唯一 |
| 归属 | 一个模块一个文件；文件 stem = 模块；`owner_module` 必须在 `platform.registry.modules` |
| 类型 | `errors[].kind: wire | internal` |
| 传输映射 | `platform.protocol.http.errors`：`codes.<module>.<CODE>` 的 `biz_code / status`；`wire_mapping_fallback`；`wire_mappings`；operation 的 `errors[].maps_from` |
| 呈现 | `feature.pages` 的 action step：`show / sources` |

### 2. 单列表与暴露面

```yaml
errors:
  - id: ACCOUNT_NOT_FOUND
    kind: wire
    i18n: platform.i18n.account.strings.not_found
    used_by:
      - { id: cap.protocols.http.account, count: 1 }
  - id: ACCOUNT_NOTIFIER_UNAVAILABLE
    kind: internal
    log_level: error
    message: "Account deletion notifier unavailable"
    used_by:
      - { id: cap.services.account, count: 1 }
```

- `kind: wire` 是用户可见错误：包含后端协议错误与前端自产生错误，不保证都有 code；必须写 `i18n` 与非空 `used_by`，且禁止 `log_level/message`。
- `kind: internal` 的条目必须写 `log_level/message/used_by`，且禁止 `i18n`。
- `errors[].used_by` 是 `{ id, count }` 列表，由 `make gen-graph` 扫描 contracts 下所有引用该错误的契约文件头 ID 及次数写回（scenarios 不参与统计）；wire 与 internal 都按直接引用统计，所有条目都必须非空。
- 带 code 的非 `COMMON_*` wire 条目必须至少被一个 operation 返回；`COMMON_*` 是 HTTP 基线，按 status 注入；前端自产生的无 code wire 错误不参与可达性校验。
- internal 可以出现在 data/capabilities 的错误来源中（query/table/entity/lifecycle/service），但只能在 HTTP 边界通过 `response.<status>.errors[].maps_from` 或 `wire_mappings` 转换为 wire；`errors[].error`、flow/page/scenario 只能引用 wire。
- `wire_mappings` 与 operation 的 `maps_from` 共同保证：同一 internal 错误全局只映射到一个 wire 错误；表约束的 `INFRA_DB_CONSTRAINT_VIOLATED` 由平台映射到 `COMMON_INTERNAL`，不在每个 operation 重复；`wire_mapping_fallback` 仍必须是 base 模块的 `COMMON_*`，且 status 必须被 `error_responses.always` 覆盖。
- 未声明的内部错误统一走 `wire_mapping_fallback`（默认 `platform.errors.base.errors.COMMON_INTERNAL`）。

### 3. 文件与模块

`contracts/platform/errors/_base.yaml` 承载跨模块通用错误，不写 `owner_module`；其余文件与 `platform.registry.modules` 一一对应，不能多也不能少：

```text
contracts/platform/errors/
├── _base.yaml           # COMMON_*：跨模块协议基线
├── common.yaml          # DICTIONARY_* + ATTACHMENT_* + UNIT_*
├── account.yaml         # ACCOUNT_* + AUTH_*
├── system.yaml          # INFRA_*：系统级运行时错误
├── stats.yaml           # 审计与统计：暂无
└── notice.yaml          # 通知：暂无
```

文件 stem 决定错误全路径 ID 的第二段（`_base.yaml` → `base`）；`errors[]` 可为空，但空模块文件必须保留，以维持 registry 的一一对应。

`COMMON_*` 从 `common` 迁到 `base` 时只改全路径 ID，`biz_code / status / message` 保持不变，HTTP body 仍只携带数字 `code`；受影响契约均为 `stability: draft`，`make contract-compat-baseline` 未检测到 OpenAPI 破坏（oasdiff 不解析 `x-error-codes` 扩展；兼容结论基于 `biz_code / status / message` 不变）。当前不引入别名；未来若 stable 错误 ID 必须改名，应新增 `aliases` 并在生成层输出旧 ID → 新 ID 映射，而不是复用旧 ID。

### 4. code 映射不在错误目录

```yaml
# contracts/platform/protocol/http/errors.yaml
code_mapping_rules:
  "400": { when: "...", response: BadRequest }
  # ...
code_biz_ranges:
  base: { min: 1000, max: 1999 }
  common: { min: 7000, max: 9999 }
  account: { min: 2000, max: 5999 }
codes:
  platform.errors.base.errors.COMMON_BAD_REQUEST: { biz_code: 1001, status: 400 }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
```

- `success_code` 复用 `envelope.success_code`，不重复定义。
- `platform.errors` 只描述错误身份与暴露面；`biz_code/status` 是 HTTP 传输事实，由 protocol 拥有。
- checker 对账：带 code 的 wire 条目必须在 `codes` 中，biz_code 落在所属模块区间且全局唯一，status 必须出现在 `code_mapping_rules`；前端自产生的 wire 错误可以没有 code；`codes` 不得引用 internal 或未登记的 wire；每个 `code_biz_ranges` 模块至少有一个带 code 的 wire 错误。

### 5. 呈现不在错误目录

`show` 是页面 step 对具体交互的展示选择，不是错误属性。前端自产生的**业务错误**可以登记为 `kind: wire` 并进入 `platform.i18n`；网络、超时、取消等运行时失败仍由前端运行时自行处理。

### 6. 运行时

- 生成 Go catalog：`Catalog[code] = {Class, BizCode, Status, I18n, Message, LogLevel}`；`BizCode/Status` 由 protocol 映射 join，`Message` 取 i18n 默认 locale；另生成 `WireMappings[internal] = wire`。
- 生成 Web map：`biz_code → { code, i18n, message }`；无 code 的前端 wire 错误只进入 code map，`i18n` 是全路径 key。
- HTTP writer 只接受错误 code：wire 错误直接取 `status/biz_code/message`；internal 错误按 `WireMappings` 输出并记录内部 code + cause，未登记的 internal 走 `wire_mapping_fallback`；未知错误走 fallback。
- `Problem` 不再由调用方同时提供 `Code / Status / Message`。

## 后果

- 错误 ID 迁移为 `platform.errors.<module>.errors.<CODE>`；所有 operation / flow / page / scenario / checker / 生成器 / 测试引用同步迁移。
- i18n 文案按模块拆文件；`strings[].id` 只写文件内局部 key，外部引用一律全路径。
- `used_by` 统一为 `{ id, count }`；`retryable` 从契约与生成物移除。
- OpenAPI 基线 `x-error-codes` 输出全路径 code；场景覆盖度按全路径 code 与 biz_code 判定。
- `show` 与 `errors.client.*` 的边界被显式记录，后续不再重复讨论。

## 不能保证什么

- 不能保证后端不再写裸 `errors.New`；需要额外的 Go lint 禁止 modules 中的未登记内部错误。
- 不能保证 `show` 的 UX 选择合理，也不能保证 409/422 的业务语义选择正确；靠 review。
- 不能保证翻译质量；i18n 只保证 key 完整、默认值一致。
