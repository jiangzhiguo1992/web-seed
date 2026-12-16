# 0042 platform.env / platform.logs 收口、access 双端记录与完整 ID 路径

> 2026-12-16 后续：[ADR 0043](0043-audit-record-wiring-and-scenario-coverage.md) 为双端 records 增加了 schema/service/query/场景的赋值链校验，并记录了运行时审计采集实现仍缺失的结论。

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/env.yaml`、`contracts/_meta/platform.env.yaml`、`contracts/platform/logs.yaml`、`contracts/_meta/platform.logs.yaml`、`contracts/platform/access.yaml`、`contracts/_meta/platform.access.yaml`、`contracts/data/tables/audit_backend_log.yaml`、`contracts/data/tables/audit_frontend_log.yaml`、`contracts/data/entities/audit_backend_log.yaml`、`contracts/data/entities/audit_frontend_log.yaml`、`contracts/data/queries/audit.yaml`、`contracts/capabilities/services/audit.yaml`、`scripts/cmd/internal/contractid/contractid.go`、`scripts/cmd/internal/check/access.go`

## 背景

1. `platform.env.configs.account_notify_endpoint` 是已无必要的环境字段，环境契约只保留真正按部署环境切换的配置。
2. `platform.logs.nodes.log_field.ref` 的取值来源说明已经由各分组的 `note` 承载，保留一个无校验、无消费者的 `ref` 会形成第二套说明。
3. `platform.access.storage.records` 原先把两张审计表压在同一份 required/optional/forbidden 上：后端关心 HTTP 入口、鉴权与请求语义，前端关心页面动作、交互与客户端环境，两者需要的字段集合不同，共有同一份清单无法做到「面面俱到」，也无法约束出差异化的审计表列。
4. 契约 ID 的引用规则是「文件 ID + YAML 字段名序列 + 终点项 id」，但实际存在大量省略分组字段的写法：queue 项缺 `queues`、cron 项缺 `crons`、错误码缺 `errors`、i18n 文案缺 `strings`，另有一处 query 的引用漏写 `queries`。checker 的 `contractid` 构造与正则也在沿用这些短路径，导致错误写法被发现前一直「校验通过」。

## 决策

1. 从 `platform.env.configs` 删除 `account_notify_endpoint`（meta 同步删除字段定义，staging/prod 配置值一并删除）。运行时不再通过该契约字段注册该配置。
2. 从 `platform.logs.nodes.log_field` 删除 `ref`，并删除所有 `fields.*` 条目的 `ref` 值；字段含义与来源由 `note` 承载。
3. `platform.access.storage.records` 改为且只改为 `backend`、`frontend` 两组，各自声明 `required` / `optional` / `forbidden`，并分别与 `audit_backend_log` / `audit_frontend_log` 的列对账。
   - backend：补齐 HTTP 入口上下文（`operation` / `method` / `path` / `http_status` / `duration_ms` / `client` / `auth_mode`）、链路 `trace_id`、以及 `actor_type` / `user_agent` / `referer` / `role` / `permissions` / `error_code` / `request_bytes` / `response_bytes` / `app` / `target_version` 等可选上下文。
   - frontend：补齐页面动作上下文（`page` / `page_action` / `action_step` / `trigger` / `page_route` / `client`）、聚合计数 `count`、以及 `trace_id` / `app_version` / `platform` / `locale` / `timezone` / `role` / `user_agent` / `referer` / `duration_ms` / `error_code` 等可选上下文。
   - 两端各自的 `forbidden` 都覆盖旧六项凭据，并分别扩展：backend 禁止请求/响应体、Cookie、token、密钥、证件类字段；frontend 额外禁止浏览器存储、剪切板、表单原值、验证码、定位与密码确认字段。
   - 同步扩展两张审计表、两个 entity、`data.queries.audit` 的两个 insert 查询、`AuditEvent` / `AuditReportInput` schema、audit record/report service 输入与两份验收场景。`frontend.count` 变为非空必填（默认 1）。
   - checker：`audit-policy` 校验双端各自集合不重名、`required` 为对应表非空列、`optional` 为可空列、`forbidden` 不得是对应表列；`required ∪ optional` 必须精确等于该端审计表的全部声明列（无遗漏、无多出）。`access-audit-storage` 不再拿一份 records 同时套两张表。
4. 统一完整 ID 路径（含分组字段名）：
   - `cap.queues.queues.<id>` 与 `cap.queues.queues.<queue>.consumers.<id>`；
   - `cap.crons.crons.<id>`；
   - `platform.errors.<module>.errors.<CODE>`；
   - `platform.i18n.<module>.strings.<id>`；
   - 修正描述中的 `data.queries.account.queries.get_account`。
   - `contractid.QueueID` / `QueueConsumerID` / `CronID` / `ErrorID` / `SplitError` 与全部 `_meta` pattern、checker 正则/解析、生成器、i18n usage 扫描、文档与测试同步改为完整路径；不保留旧短路径兼容。
5. 同步生成物（`rule_ids_gen.go`、rule-tests、docs/生成 model 等）和 README/摘要；新增本 ADR 并在被取代的旧 ADR 顶部加修订指引。

## 后果

- `storage.records.backend` 与 `storage.records.frontend` 的字段维度互不混用，后端用于访问/鉴权/请求分析，前端用于页面动作与交互分析；新列同时进入表、实体、查询、服务和验收场景，字段完整链路可追溯。
- 无分组字段的短 ID 不再通过任何 pattern/存在性/生成对账；所有契约、脚本、生成物与文档使用同一套全限定路径。
- `platform.env` 不再出现 `account_notify_endpoint`；`platform.logs` 的字段条目不再有 `ref` 字段。
