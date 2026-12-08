# 0021. 页面契约 v10：on_refreshed 刷新钩子

- 状态：accepted
- 日期：2026-12-08
- 关联：0020

## 背景

`views.kind=refresh` 原先只把 widget 全路径隐式映射到 source，契约本身无法声明“这个 widget 如何刷新”，也无法要求目标 widget 具备刷新能力。新增 widget 或 widget 不绑定 source 时，运行期没有可执行的刷新处理器。

## 决策

- `page_widget` 新增可选 `on_refreshed`，与 `on_created`/`on_destroyed` 并列，值为本页 action 完整 ID。
- `views.kind=refresh` 的 widget 目标必须声明 `on_refreshed`；checker 以 `page-action-effects` 拒绝缺失。
- `on_refreshed` 是刷新处理器引用，不参与“每个 action 恰好一个 trigger/inits/topic/on_created/on_destroyed 绑定”的唯一计数，允许直接复用 source loader（如 `load_detail`），与 `info.inits` 共存。
- `PageShell` 执行 refresh 时运行目标 widget 的 `on_refreshed`；宿主提供 `refresh` prop 时仍由宿主接管并按 widget 解析 sources；refresh target 只能是 widget 全路径，source key 目标已删除。

## 影响

- `account_detail`、`attachment_detail`、`attachment_list`、`dictionary_detail` 的 6 个 refresh 目标 widget 声明 `on_refreshed`。
- `gen_pages` 把 `refreshed` 写入 `widgetLifecycle`，`PageShell` 与 e2e 断言同步。
