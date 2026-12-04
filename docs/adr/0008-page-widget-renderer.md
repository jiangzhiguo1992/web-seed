# ADR 0008：页面由契约生成 render function

- 状态：已实施（2026-11-30 修订）；2026-12-01 输入形状由 ADR 0013 修订（顶层 widget + regions，移除 page 根）
- 日期：2026-11-28
- 关联：`contracts/_meta/feature.pages.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/features/pages/*.yaml`、`apps/web/packages/ui-kit`、`apps/web/admin/src`

## 背景

页面契约 `feature.pages.ui.widgets` 已经完整描述页面树、字段、事件、状态与 `props`。早期实现让 `gen_pages` 生成 `pages.ts` 元数据，再由手写 `PageRenderer.vue` / `WidgetRenderer.vue` 在运行时解释。这个方案把约束留在了手写解释器里：

- 页面可以绕过 renderer 手写 widget 树；
- 解释器内部可以把 `row` 映射成 `col`；
- `WidgetRenderer` 的分支与契约形成第二真相源；
- 生成元数据本身不产生类型或结构约束。

因此本 ADR 改为：**页面入口只消费 `gen_pages` 生成的 render function，不再维护通用运行时 renderer。**

## 决策

`scripts/cmd/gen_pages` 对已有本地入口的页面（`apps/web/admin/src/pages/<Page>.vue` 存在）生成：

```
apps/web/admin/src/generated/<Page>Page.generated.ts
```

生成物直接使用 Vue `h()` 构造页面：

- `feature.pages.layout.regions` 决定 `main > section` 结构与顺序；
- `ui.widgets[].widget` 决定组件（`ButtonWidget`、`Tabs`、`CommandPalette`、`DatePicker`、`Progress`、`Spinner`、`Switch`、`Badge`、`Toast` 等）；
- `ui.widgets[].variant` / `variants` 直接成为生成组件的字面量；table 消费 `fields`/`data`/`row_actions`，flex/drawer 只渲染自身；
- `ui.fields` 决定详情字段与 render 类型；
- `ui.view_states` / widget `states` 决定可见性；
- `actions` 决定按钮与命令面板的 label 和 `emit('action', name)`。

页面本地文件只保留数据注入与动作处理：

```vue
<script setup lang="ts">
import CurrentAccountPage from '../generated/CurrentAccountPage.generated'
import { useAccountActions } from '../shared/useAccountActions'
// data + onAction
</script>

<template>
  <CurrentAccountPage :data="data" @action="onAction" />
</template>
```

## 约束如何成立

| 层 | 机制 |
|---|---|
| 生成 | 页面结构、字段、状态、动作 label 只来自 `feature.pages` |
| 类型 | 生成文件直接调用 `h(Component, props)`，组件 props 由 `vue-tsc` 校验 |
| 结构变量 | `gen_widgets` 把 direction/shape/width/view/side 生成固定组件；页面没有结构 variant 可传 |
| 入口 | `lint_web_boundaries` 扫描页面及其传递依赖：非 generated 文件不得 import `ui-kit`、不得写 `class`/`style`/原生 UI 标签/`h()`/`ui-*` 类 |
| 生成物 | `make gen-pages` / `make gen-pages-check` 与 `make gen-check` 保证生成物最新 |

`lint_web_boundaries` 允许页面依赖非 UI 的 action adapter（当前为 `shared/useAccountActions.ts`）；adapter 不得渲染结构。

## 被否决的方案

- **运行时通用 renderer**：解释器是手写代码，结构化 variant、默认值、事件分派都会在解释器里形成第二真相源；已删除 `PageRenderer.vue` / `WidgetRenderer.vue`。
- **手写页面 + 组件默认值**：无法保证契约被消费，否决。
- **每个 widget 都手写 Vue 模板**：页面仍可绕过契约选择结构；否决。

## 范围与后续

- 2026-12-01 修订：`gen_pages` 为所有 `feature.pages` 生成 render function，不再以本地 Vue 入口为开关；本地入口只负责挂载。
- `gen_pages` 遇到尚未支持的 widget 会直接失败，而不是生成空分支；新增页面类型时需要扩展生成器并补生成测试。
- widget 不支持嵌套；所有 widget 都是 layout region 的顶层实例，`gen_pages` 不再生成 child slot。

> 2026-12-04 修订：ADR 0017 通过 `contractspec` 的 `node_ref` 与 flex 的 `widgets` 恢复了受限递归嵌套；其余 widget 仍不嵌套。
- 页面 schema 不再声明 `parent`/`slot`；所有 widget 都是顶层 layout 实例。
- `gen_widgets` 当前覆盖 flex、button、table、drawer 的结构性轴；其他 widget 没有本地组件时不生成，避免死代码。

## 验证

```bash
make gen-pages-check
make gen-widgets-check
make lint-web-boundaries
make lint
pnpm -C apps/web --filter @webseed/admin typecheck
pnpm -C apps/web/admin exec playwright test e2e/ui.spec.ts e2e/a11y.spec.ts e2e/widgets.generated.spec.ts
```
