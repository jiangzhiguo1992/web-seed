# 0041 platform.logs 改为按实现层划分的日志字段切面

> 2026-12-16 修订：[ADR 0042](0042-platform-env-logs-access-records-and-full-ids.md) 删除 `nodes.log_field.ref` 以及所有字段条目的 `ref`；本文关于该字段的提及仅作历史记录。

- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`contracts/platform/logs.yaml`、`contracts/_meta/platform.logs.yaml`、`scripts/cmd/internal/check/observability.go`、`scripts/cmd/internal/check/access.go`、`contracts/platform/protocol/http/middleware.yaml`、`contracts/_meta/platform.access.yaml`

## 背景

1. `platform.logs.fields` 原先是一张扁平字段清单，用 `required_for: [http|job|worker|cli|test|audit]` 标注入口。这些值混合了传输入口与实现层，无法表达 `queries / services / protocols / flows / actions` 各自要输出哪些字段，也不是按实现层定制的字段切面。
2. 契约还混入了日志实现约定（`format`、`timestamp`、`level_field`）、PII 名单（`pii_source`、`never_log`）和领域规则正文（顶层 `rules`），超出「日志字段切面」这一横切职责。
3. 其他契约反过来约束 `platform.logs` 的内部形状：`platform.access` 的 checker 读取 `platform.logs.fields` 并要求 `audit_*` 带 `required_for: [audit]`；HTTP `middleware.access_log` 又复制了一份字段清单。这造成双源与跨契约侵入。
4. 日志是横切关注点：字段契约应集中在一个切面文件，不应向 `data.queries`、`cap.services`、`cap.protocols.http`、`feature.flows`、`feature.pages` 的分层契约注入日志字段。

## 决策

1. `platform.logs` 保留全层公共信封字段 `required`（`time` / `level` / `msg`），把 `fields` 改为按实现层划分的五个切面分组：`queries`、`services`、`protocols`、`flows`、`actions`。每个分组只声明对应实现层日志要输出的字段（如 `queries.query` / `query_kind` / `table` / `rows_affected` / `cache_hit`，`services.step_kind` / `tx_mode` / `attempt`，`protocols.method` / `path` / `status` / `bytes`，`flows.flow_step` / `side` / `pipeline`，`actions.action_step_kind` / `event`）。跨层关联字段（`request_id`、`trace_id`、`duration_ms`、`error_code`）同名出现时，`type` / `enum` / `pii` 必须一致。
2. 删除顶层 `format`、`timestamp`、`level_field`、`pii_source`、`rules`、`never_log`；删除字段级 `required_for`（分组本身即作用域）。日志字段名、类型、枚举、PII 标记和说明仍由 `nodes.log_field` 统一约束；`required` 的字段级 `format` 一并去掉。
3. 删除 `platform.access` 对 `platform.logs` 字段形状的校验（`checkAuditFailureLogFields`）及规则文本里的对应条款；HTTP `middleware.access_log` 的描述改为引用 `platform.logs.fields.protocols`，不再复制字段清单。审计失败三字段（`audit_event`、`audit_action`、`audit_error`）仍在 `fields.services` 中登记为服务层字段。`platform.configs.backend.runtime.log_level` 与 `platform.logs.required.level` 的枚举值域对账保留：它只依赖公共 `level` 字段的值域，不依赖分组字段。
4. 用 `log-field-groups` 规则取代 `log-field-refs`：校验五个切面分组齐全且非空、每组至少声明一个仅本组拥有的字段（按实现层定制，不能照抄）、组内字段名唯一、切面字段不得与 `required` 重名、跨组同名字段的 `type` / `enum` / `pii` 一致。`_meta` 以 `node_ref: log_field` 复用字段定义，`fields` 的五个子字段均为必填且 `min_items: 1`。
5. 相关脚本同步：`observability.go` 重写、`access.go` 去耦合、`placement.go` 移除 `platform.logs` 的顶层 `rules` 白名单、`rule_ids_gen.go` 与 `rule-tests.md` 重新生成、`contracts/index.yaml` 的测试落点改为 `observability_test.go`。不留旧字段读取、别名或兼容分支。

## 后果

- 旧顶层字段与 `required_for` 直接触发 `schema.unknown-field`；新分组直接由 `_meta` 与 `log-field-groups` 双向约束。五组以外的新分组同样被拒绝。
- 每层只需看 `platform.logs.fields.<层>` 就能知道该层日志输出什么字段；被切契约保持不变，不再持有日志字段白名单或反向约束。
- 各层共享的关联字段必须在不同分组保持完全一致的定义；每层还必须保留只属于自己的字段，防止五组退化成同一张字段表的复制。
- `never_log` glob 与 `pii_source` 不再由本契约维护；字段上的 `pii` 标记保留，`pii: true` 的字段必须按脱敏要求输出。
