# @webseed/ui-kit

共享 UI 组件层。视觉不在这里定义。

## 分层

- **视觉**：`contracts/_meta/_styles.yaml` → `apps/web/packages/design-system/theme.css` 的 `ui-*` recipe 类。
- **行为/无障碍**：`reka-ui` 无头原语（Dialog 的焦点陷阱、Escape 关闭、ARIA 关联等）。
- **组合**：组件只负责语义结构、variant 选择和 slot 投影。

## 已实现

| 组件 | 行为来源 | 视觉来源 |
|---|---|---|
| `Button` | 原生 `<button>` + `cva` | `widgets.action.button` |
| `Dialog` | Reka UI `DialogRoot/Trigger/Portal/Overlay/Content/Title/Description/Close` | `widgets.feedback.dialog` + `ui-kit/styles.css` 的 portal 结构样式 |
| `Table` | 原生语义 `<table>` | `widgets.display.table` + `widgets.display.table.parts` |
| `DataGrid` | 原生 `<table role="grid">` + checkbox 选择；Arrow/Home/End 移动，Space 切换，Shift+Space 范围选择，Ctrl/Cmd+A 全选，Escape 清空 | `widgets.display.table` + `widgets.display.table.parts` 的 `selected` 状态 |
| `Select` | Reka UI `SelectRoot/Trigger/Content/Item` | `controls.select` + `ui-kit/styles.css` 的弹出层结构样式 |
| `Tabs` | Reka UI `TabsRoot/List/Trigger` | `ui-kit/styles.css` 的 `ui-tabs-*` 结构样式 |
| `Toast` | 本地 `useToast` 状态（默认 5s，hover/focus 暂停） | `widgets.feedback.toast` + `ui-toast-viewport` |
| `Chart` | Chart.js canvas + `sr-only` 数据表回退 | `widgets.display.chart` + `semantic.color.chart.*` |

## shadcn-vue 配置

`components.json` 已放在本包根目录，使用标准 `@/components` / `@/components/ui` / `@/lib/utils` 别名，`tsconfig.json` 的 `@/*` 指向 `src/*`。CLI 只做源码分发，不是运行时依赖：

```bash
pnpm dlx shadcn-vue@latest add select tabs sonner -c apps/web/packages/ui-kit
```

生成后必须把 shadcn 的 `@/lib/utils` 导入改成包内相对路径，并把 shadcn 自带 CSS 变量替换为 `@webseed/design-system` 的 `--color-*`；不要同时保留两套主题变量。

## API 取舍：high-level vs shadcn family API

CLI 生成版是 **family API**：`Select` + `SelectTrigger` + `SelectContent` + `SelectItem` 等 12 个文件，`Tabs` + `TabsList` + `TabsTrigger` + `TabsContent` 5 个文件，Sonner 2 个文件；组件内部使用 `bg-popover`、`border-input`、`ring-ring/50`、`min-w-[8rem]`、`z-50` 等 shadcn 变量/任意值。

本包保留 **high-level API**：

- `Select` 接收 `options`，一次完成 trigger + portal + item 渲染；`Tabs` 接收 `tabs` 与 `#panel-*` slot；`Toast` 使用 `useToast` 状态。
- 页面契约以 widget + variant 为粒度，high-level API 与 `_widgets.yaml` 的映射更直接，消费者不需要知道 Reka 的子组件层级。
- family API 会暴露 19 个文件、内部状态和 shadcn token 名称，增加维护面并制造第二套视觉入口；当前不引入。
- 需要自定义 trigger/item 时，再给 high-level 组件加 slot，而不是复制整套 family。

因此 CLI 生成物只作为 API/布局参考，不直接替换本包实现。


## 新增组件

1. 在 `src/` 实现组件（或由 `gen_widgets` 生成）并从 `src/index.ts` 公开导出；checker 与 `gen_widgets` 会从公开导出自动推导组件的 `name → kind/path`，不再维护独立组件清单契约。
2. 在 `contracts/_meta/_widgets.yaml` 的对应 group 注册 widget / variants。
3. 在 `contracts/_meta/_styles.yaml` 的 `widgets.<group>` 补同名配方，variant 集合必须完全一致。
4. 运行 `make contract-check && make gen-styles`。
5. 组件只使用生成的 `ui-*` 类、token 工具类或 `cn` 合并；禁止裸色值、任意 Tailwind 值和内联 px/rem（`make lint-web-styles`）。
