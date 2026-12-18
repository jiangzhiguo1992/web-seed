# ADR 0003：契约驱动的 HTTP / 页面验收执行器

> **2026-12-18 后续变更**：scenario 契约、场景投影与验收执行链已整体移除；本文仅保留历史记录，现行约定见 [ADR 0063](0063-remove-scenario-contracts-and-move-build.md)。

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：已采纳（runner 与单测已落地；真实执行依赖 API 实现与前端页面）
- 日期：2026-11-26
- 关联：`apps/build/contracts/scenarios/{protocols/http/manifest.yaml,pages.yaml}`、`scripts/cmd/acceptance_http`、`apps/web/admin/e2e`、`scripts/cmd/internal/acceptance`、`docs/playbooks/acceptance-{protocols,pages,tables}.md`、`docs/adr/0004-nondeterministic-column-assertions.md`

## 背景

`scenario.protocols.http` / `scenario.pages` 已经是多步骤、逐层引用的契约，但只有生成清单，没有执行器。没有执行器时，“场景通过”只能靠人工或实现侧另写一套断言，契约会重新退化为文档。

## 决策 1：HTTP 验收在真实 PG + 真实 HTTP 边界执行

- runner 读取 `apps/build/contracts/scenarios/protocols/http/manifest.yaml`，每个场景：
  1. 重置一次性 PG schema，应用 `apps/api/schema.sql`；应用前把 `DEFAULT (now())` 固定为 `given.clock`，让数据库默认 `created_at/updated_at` 也具备确定性；
  2. 写入 `given.db`；
  3. 逐步发 HTTP 请求；
  4. 每步前后快照**全部物理表**（整库 diff），按主键 diff；这样能抓到契约未声明表的意外写入；
  5. 断言状态码、响应体精确值、DB added/changed/removed。
- 表 ID → 物理表名从 `contracts/data/tables/*.yaml` 读取；不在 runner 手写映射。
- 安全：只允许库名含 `acceptance`/`test` 的库执行 `DROP SCHEMA`，否则拒绝；显式覆盖用 `ACCEPTANCE_ALLOW_DESTRUCTIVE=1`。
- 确定性注入通过请求头：
  - `X-Acceptance-Clock`：RFC3339 UTC，替代 `time.Now()`；`steps[].clock` 可覆盖本步骤，用于多步骤 `updated_at` 断言；schema reset 仍固定为 `given.clock`；
  - `X-Acceptance-Id-Seq`：逗号分隔 ID 序列；
  - `X-Acceptance-Anonymous` / `Role` / `Permissions`：actor 与权限。
  runner 只发送头；API 不识别就会得到非确定数据，DB 断言失败——这是真实信号，不用“容忍时间差异”掩盖。
- `then.events` 目前标记为 `events-unverified` warning：没有事件总线/outbox 可观察，不能伪造覆盖。接入 outbox 后再升级为硬断言。

**否决**：在 runner 里 mock DB。mock 会绕开真实约束（唯一索引、CHECK、级联更新），验收会变成假通过。

## 决策 2：页面验收用 Playwright + testid，不用 CSS

- 页面契约的 `ui.widgets[].id` 映射为稳定 testid：
  - 页面根 `page.<page>`；
  - 字段 `page.<page>.field.<field>`；
  - 动作 `page.<page>.action.<action>`；
  - 布局元素 `page.<page>.element.<elementId>`；
  - 表格行 `page.<page>.row.<tableElementId>.<keyValue>`；
  - 视图状态 `page.<page>.state.<stateKey>`。
- 页面场景新增 `path_params`（路由参数）与 `row`（行定位）：
  - `path_params` 必须与 route path 的 `:param` 完全一致；
  - `row.table` 必须是本页 table 元素；`row.key` 必须是该 data service 的返回列；
  - 只有读取 `row.*` 的动作才允许 `row`。
- runner 重置/种子/快照真实 PG（整库），执行页面动作后轮询 DB diff；不写 CSS 选择器，不 sleep。
- 当前前端页面尚未实现，因此 `make test-e2e` 在 `E2E_PAGES_READY != 1` 时跳过；这是显式的“未实现”，不是假通过。页面实现后设置该变量即启用。
- 认证页（密码哈希/JWT/验证码）暂不覆盖：这些列是非确定值，需要先给 `then.db` 增加 `ignore_columns`/正则断言，不能靠猜哈希。

## 决策 3：runner 与生成物同源

- HTTP runner 只读 `apps/build/contracts/scenarios/protocols/http/manifest.yaml`；页面 runner 只读 `pages.yaml`。
- 清单中的 `actor`/`given`/`steps` 由 `gen_scenarios` 生成；`http` 段含 method/path/service，页面步骤含 `services`/`rules` 标注。
- 生成器纳入 `make gen-check`；runner 不手写第二份场景。

## 边界

- runner 不启动 API/数据库容器，只消费 `ACCEPTANCE_BASE_URL` 与 `ACCEPTANCE_DATABASE_URL`。
- schema reset 只固定 `DEFAULT (now())`；应用 SQL 里显式 `now()`（尤其是 UPDATE 的 `updated_at`）仍必须由实现使用注入时钟，否则 strict diff 会失败。这是有意的真实信号，不在 runner 侧容忍。
- `TestGeneratedScenarioSeeds` 会把生成后的每个 HTTP 场景 `given.db` 在真实 schema 上 reset/seed 一遍，提前拦截约束错误；它不启动 API。
- 不验证事件（暂）与 UI 视觉（永远）。
- 不把时间/ID 注入写进生产逻辑；只在 test 模式识别注入头。

## 后果

- 契约场景第一次有了可执行边界；失败会给出步骤、状态码和 DB diff。
- 在 API/前端实现完成前，两个 gate 保持 non-blocking；实现完成后分别改为 blocking。
- 页面覆盖先从账号 CRUD 开始；认证页需要非确定列断言能力后再补。
