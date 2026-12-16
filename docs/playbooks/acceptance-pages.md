---
name: acceptance-pages
description: 用 Playwright 执行 scenario.pages，按页面槽位 widget id 稳定定位元素并断言页面/数据库变化
targets: [opencode, claude, cursor]
---

# 页面验收执行

> 适用：`contracts/scenarios/pages/*.yaml` 的落地验收。
> 前置：对应页面已按契约实现，并使用本文的 testid 约定。

## 0. testid 约定

页面实现必须使用 `apps/web/admin/src/shared/testing/testid.ts` 的函数；runner 不写 CSS 选择器。

| 目标 | testid |
|---|---|
| 页面根 | `page.<page>` |
| 字段输入/展示 | `page.<page>.field.<field>` |
| 动作触发 | `page.<page>.action.<action>` |
| 布局元素 / widget | `page.<page>.element.<widgetId>` |
| 表格行 | `page.<page>.row.<tableElementId>.<keyValue>` |
| 视图状态 | `page.<page>.state.<stateKey>` |

- `page` 取 `feature.pages.<name>` 的 `info.name`；`widgetId` 取 `ui.header/footer/nav/aside/body` 中 widget 的 `id`。
- 每个顶层 widget 都必须在根节点渲染 `page.<page>.element.<widgetId>`；`visible`/`hidden` 断言直接使用 widget ID。动作/字段可在其上再叠加 action/field testid。
- `row` 步骤用 `row.table`（table widget ID）与 `row.key` 定位；`keyValue` 优先取 `key.id`。
- 标记 `pending: true` 的页面场景默认跳过；设置 `E2E_INCLUDE_PENDING=1` 才执行。
- negative 步骤除了断言 `page.<page>.state.error` 可见，还要求该元素带 `data-error-code="<platform.errors.<module>.errors.<CODE>>"`；runner 会精确比对 `then.error`。
- `source: row` 的 form 的字段/动作必须放在该行 testid 的子树内（内联表单，或把行容器 testid 放在弹层根节点）；否则 runner 无法把弹层与行关联。
- 页面必须渲染 `page.<page>.state.<stateKey>` 容器；否则 `then.state` 断言无法定位。

## 0.1 注入头

runner 为浏览器上下文设置与 HTTP 验收相同的注入头：`X-Acceptance-Clock`、`X-Acceptance-Id-Seq`、`X-Acceptance-Anonymous`、`X-Acceptance-Account-ID`、`X-Acceptance-Role`、`X-Acceptance-Permissions`、`X-Acceptance-Request-IP`、`X-Acceptance-Device-ID`、`X-Acceptance-Request-Location`、`X-Acceptance-Operator`。API 必须识别这些头（仅 test 模式），页面通过 Vite proxy 发出的请求才会带确定性时钟/ID/actor/请求元数据。

## 1. 运行

首次安装浏览器：

```bash
pnpm -C apps/web/admin test:e2e:install
```

执行：

```bash
E2E_PAGES_READY=1 \
E2E_BASE_URL=http://127.0.0.1:5173 \
ACCEPTANCE_DATABASE_URL=postgres://webseed:webseed@localhost:5432/webseed_acceptance \
make test-e2e
```

- 未设置 `E2E_PAGES_READY=1` 时，`make test-e2e` 直接跳过；这是为了在页面实现前不伪造通过。
- `ACCEPTANCE_DATABASE_URL` 必须是包含 `acceptance`/`test` 的一次性库；否则 runner 拒绝执行。
- `E2E_DB_TIMEOUT_MS` 控制单步 DB diff 轮询超时，默认 `15000`；PG 会话 `statement_timeout=60s`。
- 不设置 `E2E_BASE_URL` 时，Playwright 会启动 `pnpm dev`（Vite）作为 webServer。

## 2. 执行语义

每个场景：

1. 重置 PG schema（`DEFAULT (now())` 固定为 `given.clock`）、写入 `given.db`、快照**全部物理表**（整库 diff）。
2. 每步：
   - 按页面 route + `path_params` 打开页面。
   - 若有 `row`，先定位行；所有字段/动作在该行范围内查找。
   - 按 `input` 填表单字段（select/checkbox 自动识别）。
   - 点击 `page.<page>.action.<action>`。
   - 若 step 声明 `dialog`，等待弹窗、按 `dialog.input` 填写弹窗字段、点击 `dialog.action`，再继续宿主动作。
   - 断言 `then.route`、`then.state`、`then.visible`、`then.hidden`；`dimension=negative` 时断言 `then.error`。
   - 轮询数据库直到 diff 与 `then.db` 一致；超过 15s 失败。
3. `then.events` 当前标记为 unverified warning（没有事件 sink）。

## 2.1 非确定列

与 HTTP 相同：`then.db.ignore_columns` 只允许本步骤动作写表上的 secret 列；页面 runner 在 diff 前剔除，expected 行不得包含这些列。详见 `docs/adr/0004-nondeterministic-column-assertions.md`。

## 3. 当前覆盖与缺口

- 已覆盖账号详情/列表的 update/activate/suspend/delete、新建账号。
- dialog/drawer 的 `open_page` → `close_self` 返回链（含多返回值、可选返回值、取消）由 `apps/web/admin/e2e/page-runtime.spec.ts` 覆盖；`scenario.pages` 的 `dialog` step 已支持宿主打开弹窗后填写并执行弹窗动作，返回链效果通过 `then` 的 route/state/db/sources 断言。
- 认证页（login / account_security / current_account）暂未覆盖：密码哈希、JWT、验证码等是非确定值；需要先给 `then.db` 增加 `ignore_columns` 或正则断言，不能靠猜哈希/令牌。
- 页面实现前 runner 只验证配置与清单，不启动浏览器；页面落地后设置 `E2E_PAGES_READY=1` 即开始真实回归。
