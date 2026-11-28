# ADR 0008：页面 widget 渲染器与 props.default

- 状态：提议（未实施）
- 日期：2026-11-28
- 关联：`contracts/_meta/feature.pages.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/features/pages/*.yaml`、`apps/web/packages/ui-kit`、`apps/web/admin/src`

## 背景

页面契约 `feature.pages.ui.widgets` 已经能完整描述页面树、字段、事件、状态与 `props`，但 `apps/web` 没有消费它的运行时：

- `apps/web/admin/src/pages/CurrentAccount.vue` 是手写页面，不读取 `ui.widgets`；
- `ui-kit` 只提供离散组件（`Table.vue`、`Chart.vue`、`Dialog.vue` 等），没有按 widget 名递归渲染的入口；
- `_widgets.yaml` 的 `props[].default`（当前只有 `form.source: page`）只在契约层存在，页面缺失该 prop 时没有运行时兜底。

因此“让 ui-kit 读取 props.default”不是给某个组件加一个 `withDefaults` 就能完成，而是缺少**契约 → 页面元数据 → 渲染器**这条链路。本 ADR 比较三条路径，给出建议，不直接实施。

## 方案 A：运行时渲染器 + 生成的页面元数据（推荐）

构建期从 `contracts/features/pages/*.yaml` 生成 `apps/web/admin/src/generated/pages.ts`（或 JSON），包含：

- 页面树：`widget`、`id`、`parent`、`slot`、`variant`、`props`、`events`、`states`；
- widget 注册表元数据：`_widgets.yaml` 的 `props` 规格，包括 `default`、`required`、`enum`、`item_fields`；
- 动作映射：页面 `actions` 的名字、HTTP operation、effects。

运行时 `WidgetRenderer.vue` 递归解析页面树：

1. `resolveWidgetProps(widget)` 先按注册表规格填 `props.default`，再交给具体组件；
2. `slot` 通过 `<component :is="..."><template #slot>` 递归渲染；
3. `events` 通过统一 `dispatchPageEvent(pageId, widgetId, event)` 调用动作；
4. `states` 由 `view_state` 驱动 `v-if`/`v-show`。

优点：

- 一套渲染器覆盖所有页面，契约变更不需要改页面代码；
- `props.default` 只有一处实现，避免每个 Vue 组件各自 `withDefaults` 漂移；
- 页面树、动作映射、默认值都由同一个生成器产出，类型与运行时一致。

缺点：

- 需要新增 `gen_pages` 生成器和 `WidgetRenderer`，属于新的前端架构；
- 递归渲染对性能、错误边界、可访问性提出更高要求；
- 复杂 widget（表格列模板、图表、命令面板）仍需要组件级插槽，纯通用渲染无法覆盖全部视觉细节。

## 方案 B：按页面生成 Vue SFC

构建期为每个 `feature.pages` 生成一个 `.vue` 文件，把 widget 直接编译成组件调用与 props 字面量。

优点：

- 类型最强，模板可被 Vue 编译器优化，无运行时 registry；
- `props.default` 在生成时直接内联，不需要运行时解析。

缺点：

- 生成器要理解每种 widget 的模板结构，复杂度高；
- 生成物难手工定制，视觉调整要回到生成器；
- 页面数量增长后生成代码重复，调试栈指向生成文件，排障成本高。

## 方案 C：继续手写页面，只补组件默认值

在 `ui-kit` 每个组件里手写 `withDefaults`，与 `_widgets.props.default` 人工对齐。

优点：改动最小。

缺点：无法解决“页面树不被消费”的根本问题；默认值会形成第二真相源，契约与实现必然漂移。**否决。**

## 建议

采用**方案 A 的分阶段版本**：

1. **元数据生成**：新增 `gen_pages`，只生成页面树与 widget props 规格，不生成动作执行代码；
2. **只读渲染**：先支持 `page/section/grid/flex/copy/badge/avatar/detail/timeline/empty_state` 等无副作用 widget；
3. **动作接入**：再接入 `button`、`form`、`table.row_actions`、`command_palette` 的事件与 HTTP operation；
4. **默认值收口**：`resolveWidgetProps` 成为唯一读取 `props.default` 的地方，`ui-kit` 组件不再重复声明同名默认值。

阶段 1 的验收标准：

- 生成的页面元数据与 `contracts/features/pages/*.yaml` 逐字段一致；
- 对缺失的非必填 prop，渲染器填入注册表 `default`；
- 对缺失的必填 prop，构建期生成失败，而不是运行时静默；
- 生成物与契约改动在同一个 PR 内更新。

## 未决问题

- 页面元数据用 TypeScript 常量还是 JSON？TS 常量类型更强，但生成器要处理转义与引用；JSON 更简单，但需要运行时类型校验。
- 动作执行放在渲染器还是独立 composable？如果放在渲染器，渲染器会同时承担布局与副作用，职责偏重。
- 复杂 widget 的插槽模板由谁提供？如果由页面契约提供 HTML/组件片段，会把 Vue 细节写回契约；如果由 `ui-kit` 预置，灵活性受限。
- 是否需要为 `props.default` 增加“运行时默认值”和“生成时默认值”的区分？当前只有 `form.source`，暂不需要。

## 结论

在页面渲染器落地前，`props.default` 保持契约层语义，不假装 `ui-kit` 已消费它。方案 A 是唯一能同时解决页面树消费、默认值收口与契约单源的方向；方案 B 适合极少量强类型页面，不适合作为默认架构；方案 C 会产生第二真相源，否决。
