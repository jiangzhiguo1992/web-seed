# ADR 0051：删除 platform.components，由 ui-kit 导出自动推导组件
> 2026-12-16 后续变更：[ADR 0052](0052-platform-architecture-tree-contract.md) 将架构契约合并为单例 `platform.architecture`（全量 tree + relations + dependencies）；本文涉及的旧 layout/dependencies 路径与字段仅作历史记录。


- 状态：已采纳（取代 [ADR 0048](0048-architecture-contract-consolidation.md) 中 `platform.components` 归 platform 的决定，以及 [ADR 0022](0022-widget-usage-registry.md) 第 8 节的手工组件清单约束）
- 日期：2026-12-16
- 关联：`contracts/_meta/_widgets.yaml`、`apps/web/packages/ui-kit/src/index.ts`、`scripts/cmd/internal/uikit/`、`scripts/cmd/internal/check/widget_renderers.go`、`scripts/cmd/gen_widgets/main.go`

## 背景

`contracts/platform/components.yaml` 手工列出 ui-kit 的每个组件：

```yaml
- { name: Button, kind: sfc, path: apps/web/packages/ui-kit/src/Button.vue }
- { name: ButtonWidget, kind: generated, path: apps/web/packages/ui-kit/src/generated/button.ts }
```

这些条目没有独立于实现的事实：`name` 是 ui-kit 的公开导出名，`kind` 由源文件类型决定，`path` 由公开导出指向的源模块决定。checker 的 `component-registry` 规则又把这些条目逐项与实际文件、导出比对；也就是说，契约不是约束的真相源，而是 ui-kit 源码的手抄投影。新增/删除组件时必须改代码和契约两处，忘记同步就产生纯机械漂移。

同时，`contracts/platform/architecture/` 的 `layout.yaml` 约束仓库边界、固定路径、目录增长与派生关系，`dependencies.yaml` 约束源码分层、层间依赖与库白名单；组件清单既不约束目录归属，也不约束依赖方向，放入 architecture 只会把“实际文件清单”混入结构约束。

## 决策

### 1. 删除组件清单契约，不兼容旧 ID

删除 `contracts/platform/components.yaml`、`contracts/_meta/platform.components.yaml`、`platform.components` 在 `contracts/index.yaml` 的登记与 `component-registry` 规则、checker 文件与测试；不保留旧 ID、别名或兼容解析。

### 2. 从 ui-kit 公开索引导出 name → kind/path

新增 `scripts/cmd/internal/uikit`，直接解析 `apps/web/packages/ui-kit/src/index.ts` 的显式再导出语句：

- `export { default as Button } from './Button.vue'` → `{Name: Button, Kind: sfc, Path: .../src/Button.vue}`；
- `export { ButtonWidget } from './generated/button'` → `{Name: ButtonWidget, Kind: generated, Path: .../src/generated/button.ts}`；
- `export type { ... }` 与非 PascalCase 的辅助导出不进入组件集合；
- 校验源模块可解析、命名值导出存在、SFC 使用 default 导出、组件名唯一；`export *` 与 index 直接声明组件不支持。

`scripts/cmd/internal/check/widget_renderers.go` 使用派生结果校验 `_widgets.renders.component` 与 `renders.variants`；`gen_widgets` 使用同一个派生结果生成具体组件的 import；`widget_interface.go` 也按派生出的 `Path` 读取组件接口。规则 `page-widget-renderer` 的约束因此保持不变，只是不再依赖手抄清单。

### 3. 不改成按 widget 名或单文件名推导

widget 名是业务词汇（`table`、`date_picker`），一个 widget 可映射到组件包装器（`TableWidget`）及多个 variant 组件（`TableDefault`/`TableList`/`TableTree`）；反过来 `GenericWidget` 被多个 widget 共享。`_widgets.renders` 的语义映射必须保留。

组件名也不能简单按 `name.vue` 推导：generated 组件由 `gen_widgets` 生成在 `generated/flex.ts`、`generated/button.ts` 等模块中，一个文件导出多个组件（如 `ButtonWidget` 与 `TextButton`），不存在一一对应的文件名约定。`index.ts` 的公开再导出图才是“组件名 → 实现文件/类型”的唯一现有事实来源，且它本来就是包对外的 API 边界。

## 后果

- 新增/删除 ui-kit 组件只改真实实现与 `index.ts` 导出，不再改契约；`checkWidgetRenderers` 与 `gen_widgets` 自动跟随。
- 不再要求“未被 widget 引用也必须登记”的纯库存约束；这不会削弱页面渲染校验：页面使用的组件仍必须被 ui-kit 公开导出，且 props/slots 仍由 `widget-render-interface` 对账。
- `components.yaml` 不再出现在 `contracts/index.yaml`、`check-docs.sh` 与 `_meta/README.md` 的必需清单中；旧规则 `component-registry` 从 `rule_ids_gen.go`、生成规则测试映射中删除。
- 新增单测 `scripts/cmd/internal/uikit/uikit_test.go` 覆盖真实仓库推导、缺失模块/导出、重复导出、非法 `export *`、类型与辅助导出过滤、import 生成；widget checker 单测改为构造真实 index 导出夹具。

## 否决方案

- **把组件清单迁入 architecture**：不是目录/依赖约束，只是实现镜像；迁入后仍要维护两份事实。
- **按 name/path 约定推导并移除 index 校验**：generated 多导出模块与共享 `GenericWidget` 没有一一对应约定，生成文件布局会被迫服从命名，增加耦合；且无法区分内部 helper（如 `TableCore`）与公开组件。
- **保留清单但由脚本自动生成写回**：仍需提交一份可漂移的生成物，且在 `contracts/` 中伪装成契约；校验直接读取源导出即可得到同一结果。
