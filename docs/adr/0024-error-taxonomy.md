# 0024 错误分类与错误契约

- 状态：Accepted
- 日期：2026-12-08
- 关联：`contracts/_meta/platform.errors.yaml`、`contracts/platform/errors/*.yaml`、`_meta/cap.services.yaml`、`_meta/cap.protocols.http.yaml`、`_meta/feature.flows.yaml`、`_meta/feature.pages.yaml`

> 2026-12-09 更新：wire 错误文案迁入 `platform.i18n.strings.<module>.<business>`；`errors[]` 只保留 `i18n` 引用；`internal_errors[]` 保留 `message` 开发者文案，不进入 i18n。


## 背景

旧错误目录把五个正交维度揉进了同一条目与文件路径：

1. **身份**：错误 ID 写成 `platform.errors.<file>.errors.<CODE>`，文件 stem 被编码进 ID。
2. **归属**：文件按"子域"分（auth / verification / token），但 code 前缀统一是 `AUTH_*`，i18n 也是 `errors.auth.*`，文件与语义域不一致。
3. **暴露**：`biz_code / status / i18n / message` 全部 required，导致"后端专有错误"无法登记，只能散落在 Go 的 `errors.New`。
4. **传输映射**：`status / biz_code` 与错误定义混在一起，且 API 层可以绕过 catalog 手填 `Problem{Code, Status, Message}`，产生 503 + `COMMON_INTERNAL(1007/500)` 这类漂移。
5. **呈现**：`show` 属于页面 step，但曾被误认为错误属性；同一 code 在不同页面确实有不同 `show`。

同时发现两个确定性缺陷：

- `openapibuild.loadCommonErrors` 读取 `item["code"]`，而错误项字段是 `id`，导致 `COMMON_*` 基线错误从未注入 OpenAPI `x-error-codes`。
- `gen_scenarios.loadErrorBizCodes` 同样读取 `item["code"]`，导致场景覆盖度把 `biz_code` 当作 0，负向场景的 covered 判定失真。

## 决策

**错误类型是数据模型的两个列表，不是目录；目录按归属（域）分。**

### 1. 五个正交维度

| 维度 | 载体 |
|---|---|
| 身份 | `platform.errors.<CODE>`，全局唯一，不编码文件位置 |
| 归属 | 一个域一个文件；文件 stem = 域 = code 前缀 = biz_code 区间；`module` 决定 i18n 第一前缀 |
| 暴露 | 同一文件内的 `errors`（协议可见）与 `internal_errors`（仅后端）两个列表 |
| 传输映射 | `errors[]` 的 `status / biz_code`；`internal_errors[]` 的 `maps_to` |
| 呈现 | `feature.pages` 的 action step：`show / sources` |

### 2. 两个列表

```yaml
errors:            # 协议可见
  - { id, biz_code, status, retryable, i18n, used_by }
internal_errors:   # 仅后端
  - { id, retryable, log_level, message, maps_to }
```

- `errors[]` 的 `used_by` 由 `make gen-graph` 写回**返回该错误的 HTTP operation**，不再统计 flow step。
- 每个非 `COMMON_*` 的 `errors[]` 必须至少被一个 operation 返回；`COMMON_*` 是 HTTP 基线，按 status 注入。
- `internal_errors[]` 不写 `status / biz_code / i18n`，禁止被 operation / flow / page / scenario 引用。
- `internal_errors[].maps_to` 只能指向 `COMMON_*`；业务翻译（如唯一约束冲突 → `ACCOUNT_NUMBER_TAKEN`）必须发生在 service 层。
- 未声明的内部错误统一走 `_base.internal_fallback`（默认 `COMMON_INTERNAL`）。

### 3. 文件与域

```text
contracts/platform/errors/
├── _base.yaml           # 词汇、号段、mapping_rules、internal_fallback
├── common.yaml          # COMMON_*：协议基线
├── account.yaml         # ACCOUNT_*
├── auth.yaml            # AUTH_*：凭据、绑定、验证码、令牌
├── dictionary.yaml      # DICTIONARY_*
├── attachment.yaml      # ATTACHMENT_*
├── unit.yaml            # UNIT_*（原 system.yaml）
└── infra.yaml  # INFRA_*：仅 internal_errors
```

- 删除 `_base.order`、`naming.max_total`、`biz_code.ranges.data_access`、`data_access.common_errors`。
- 删除 `verification.yaml` / `token.yaml`，并入 `auth.yaml`；`system.yaml` 更名为 `unit.yaml`。

### 4. 呈现不在错误目录

`show` 是页面 step 对具体交互的展示选择，不是错误属性。前端本地失败（网络、超时、取消）不属于 `platform.errors`，因此也不写入 `platform.i18n.strings`；如需文案，由前端自己的 locale 资源维护。

### 5. 运行时

- 生成 Go catalog：`Catalog[code] = {Class, BizCode, Status, Retryable, I18n, Message, MapsTo, LogLevel}`。
- 生成 Web map：`biz_code → { code, i18n, retryable }`。
- HTTP writer 只接受错误 code：wire 错误直接取 `status/biz_code/message`；internal 错误按 `maps_to` 输出并记录内部 code + cause；未知错误走 fallback。
- `Problem` 不再由调用方同时提供 `Code / Status / Message`。

## 后果

- 错误 ID 一次性迁移：`platform.errors.<file>.errors.<CODE>` → `platform.errors.<CODE>`。
- 所有 operation / flow / page / scenario / checker / 生成器 / 测试引用同步迁移。
- OpenAPI 基线 `x-error-codes` 恢复；场景覆盖度的 `biz_code` 判定恢复。
- `show` 与 `errors.client.*` 的边界被显式记录，后续不再重复讨论。

## 不能保证什么

- 不能保证后端不再写裸 `errors.New`；需要额外的 Go lint 禁止 modules 中的未登记内部错误。
- 不能保证 `show` 的 UX 选择合理，也不能保证 409/422 的业务语义选择正确；靠 review。
- 不能保证翻译质量；i18n 只保证 key 完整、默认值一致。
