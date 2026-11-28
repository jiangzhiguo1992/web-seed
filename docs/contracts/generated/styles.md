# 样式契约

> 本文件由 `contracts/_meta/_styles.yaml` 全量生成；禁止手改。生成命令：`make gen-styles`。

**ID**: `meta.styles` · **默认主题**: `light`

前端设计样式契约：原始值（primitive tokens）、语义角色、主题、组件配方、输入控件与无障碍约束。

## 1. 原始值（primitives）

| 路径 | 类型 | 值 |
|---|---|---|
| `border.style.dashed` | `strokeStyle` | `dashed` |
| `border.style.solid` | `strokeStyle` | `solid` |
| `border.width.0` | `dimension` | `0px` |
| `border.width.1` | `dimension` | `1px` |
| `border.width.2` | `dimension` | `2px` |
| `border.width.4` | `dimension` | `4px` |
| `breakpoint.2xl` | `dimension` | `1536px` |
| `breakpoint.lg` | `dimension` | `1024px` |
| `breakpoint.md` | `dimension` | `768px` |
| `breakpoint.sm` | `dimension` | `640px` |
| `breakpoint.xl` | `dimension` | `1280px` |
| `color.amber.100` | `color` | `#fef3c7` |
| `color.amber.200` | `color` | `#fde68a` |
| `color.amber.300` | `color` | `#fcd34d` |
| `color.amber.400` | `color` | `#fbbf24` |
| `color.amber.50` | `color` | `#fffbeb` |
| `color.amber.500` | `color` | `#f59e0b` |
| `color.amber.600` | `color` | `#d97706` |
| `color.amber.700` | `color` | `#b45309` |
| `color.amber.800` | `color` | `#92400e` |
| `color.amber.900` | `color` | `#78350f` |
| `color.amber.950` | `color` | `#451a03` |
| `color.brand.100` | `color` | `#dbeafe` |
| `color.brand.200` | `color` | `#bfdbfe` |
| `color.brand.300` | `color` | `#93c5fd` |
| `color.brand.400` | `color` | `#60a5fa` |
| `color.brand.50` | `color` | `#eff6ff` |
| `color.brand.500` | `color` | `#3b82f6` |
| `color.brand.600` | `color` | `#2563eb` |
| `color.brand.700` | `color` | `#1d4ed8` |
| `color.brand.800` | `color` | `#1e40af` |
| `color.brand.900` | `color` | `#1e3a8a` |
| `color.brand.950` | `color` | `#172554` |
| `color.cyan.400` | `color` | `#22d3ee` |
| `color.cyan.600` | `color` | `#0891b2` |
| `color.gray.400` | `color` | `#9ca3af` |
| `color.gray.600` | `color` | `#4b5563` |
| `color.green.100` | `color` | `#dcfce7` |
| `color.green.200` | `color` | `#bbf7d0` |
| `color.green.300` | `color` | `#86efac` |
| `color.green.400` | `color` | `#4ade80` |
| `color.green.50` | `color` | `#f0fdf4` |
| `color.green.500` | `color` | `#22c55e` |
| `color.green.600` | `color` | `#16a34a` |
| `color.green.700` | `color` | `#15803d` |
| `color.green.800` | `color` | `#166534` |
| `color.green.900` | `color` | `#14532d` |
| `color.green.950` | `color` | `#052e16` |
| `color.neutral.0` | `color` | `#ffffff` |
| `color.neutral.100` | `color` | `#f1f5f9` |
| `color.neutral.200` | `color` | `#e2e8f0` |
| `color.neutral.300` | `color` | `#cbd5e1` |
| `color.neutral.400` | `color` | `#94a3b8` |
| `color.neutral.50` | `color` | `#f8fafc` |
| `color.neutral.500` | `color` | `#64748b` |
| `color.neutral.600` | `color` | `#475569` |
| `color.neutral.700` | `color` | `#334155` |
| `color.neutral.800` | `color` | `#1e293b` |
| `color.neutral.900` | `color` | `#0f172a` |
| `color.neutral.950` | `color` | `#020617` |
| `color.pink.400` | `color` | `#f472b6` |
| `color.pink.600` | `color` | `#db2777` |
| `color.red.100` | `color` | `#fee2e2` |
| `color.red.200` | `color` | `#fecaca` |
| `color.red.300` | `color` | `#fca5a5` |
| `color.red.400` | `color` | `#f87171` |
| `color.red.50` | `color` | `#fef2f2` |
| `color.red.500` | `color` | `#ef4444` |
| `color.red.600` | `color` | `#dc2626` |
| `color.red.700` | `color` | `#b91c1c` |
| `color.red.800` | `color` | `#991b1b` |
| `color.red.900` | `color` | `#7f1d1d` |
| `color.red.950` | `color` | `#450a0a` |
| `color.scrim` | `color` | `#000000cc` |
| `color.sky.100` | `color` | `#e0f2fe` |
| `color.sky.200` | `color` | `#bae6fd` |
| `color.sky.300` | `color` | `#7dd3fc` |
| `color.sky.400` | `color` | `#38bdf8` |
| `color.sky.50` | `color` | `#f0f9ff` |
| `color.sky.500` | `color` | `#0ea5e9` |
| `color.sky.600` | `color` | `#0284c7` |
| `color.sky.700` | `color` | `#0369a1` |
| `color.sky.800` | `color` | `#075985` |
| `color.sky.900` | `color` | `#0c4a6e` |
| `color.sky.950` | `color` | `#082f49` |
| `color.transparent` | `color` | `#00000000` |
| `color.violet.400` | `color` | `#a78bfa` |
| `color.violet.600` | `color` | `#7c3aed` |
| `focus.offset` | `dimension` | `2px` |
| `focus.width` | `dimension` | `2px` |
| `font.family.mono` | `fontFamily` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` |
| `font.family.sans` | `fontFamily` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` |
| `font.leading.loose` | `number` | `2` |
| `font.leading.none` | `number` | `1` |
| `font.leading.normal` | `number` | `1.5` |
| `font.leading.relaxed` | `number` | `1.625` |
| `font.leading.snug` | `number` | `1.375` |
| `font.leading.tight` | `number` | `1.25` |
| `font.size.2xl` | `dimension` | `1.5rem` |
| `font.size.3xl` | `dimension` | `1.875rem` |
| `font.size.4xl` | `dimension` | `2.25rem` |
| `font.size.5xl` | `dimension` | `3rem` |
| `font.size.base` | `dimension` | `1rem` |
| `font.size.lg` | `dimension` | `1.125rem` |
| `font.size.sm` | `dimension` | `0.875rem` |
| `font.size.xl` | `dimension` | `1.25rem` |
| `font.size.xs` | `dimension` | `0.75rem` |
| `font.tracking.normal` | `dimension` | `0em` |
| `font.tracking.tight` | `dimension` | `-0.025em` |
| `font.tracking.wide` | `dimension` | `0.025em` |
| `font.weight.bold` | `fontWeight` | `700` |
| `font.weight.medium` | `fontWeight` | `500` |
| `font.weight.regular` | `fontWeight` | `400` |
| `font.weight.semibold` | `fontWeight` | `600` |
| `motion.duration.base` | `duration` | `150ms` |
| `motion.duration.fast` | `duration` | `100ms` |
| `motion.duration.instant` | `duration` | `0ms` |
| `motion.duration.moderate` | `duration` | `200ms` |
| `motion.duration.slow` | `duration` | `300ms` |
| `motion.duration.slower` | `duration` | `400ms` |
| `motion.easing.accelerate` | `cubicBezier` | `cubic-bezier(0.4, 0, 1, 1)` |
| `motion.easing.decelerate` | `cubicBezier` | `cubic-bezier(0, 0, 0.2, 1)` |
| `motion.easing.emphasized` | `cubicBezier` | `cubic-bezier(0.05, 0.7, 0.1, 1)` |
| `motion.easing.linear` | `cubicBezier` | `cubic-bezier(0, 0, 1, 1)` |
| `motion.easing.standard` | `cubicBezier` | `cubic-bezier(0.2, 0, 0, 1)` |
| `opacity.disabled` | `number` | `0.5` |
| `opacity.ghost` | `number` | `0.4` |
| `opacity.loading` | `number` | `0.6` |
| `opacity.muted` | `number` | `0.6` |
| `opacity.overlay` | `number` | `0.5` |
| `radius.2xl` | `dimension` | `16px` |
| `radius.badge` | `dimension` | `9999px` |
| `radius.card` | `dimension` | `12px` |
| `radius.control` | `dimension` | `8px` |
| `radius.dialog` | `dimension` | `16px` |
| `radius.full` | `dimension` | `9999px` |
| `radius.input` | `dimension` | `8px` |
| `radius.lg` | `dimension` | `8px` |
| `radius.md` | `dimension` | `6px` |
| `radius.none` | `dimension` | `0px` |
| `radius.sm` | `dimension` | `4px` |
| `radius.xl` | `dimension` | `12px` |
| `radius.xs` | `dimension` | `2px` |
| `shadow.lg` | `shadow` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` |
| `shadow.md` | `shadow` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` |
| `shadow.sm` | `shadow` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` |
| `shadow.xl` | `shadow` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` |
| `shadow.xs` | `shadow` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` |
| `size.avatar.lg` | `dimension` | `40px` |
| `size.avatar.md` | `dimension` | `32px` |
| `size.avatar.sm` | `dimension` | `24px` |
| `size.chart.height` | `dimension` | `320px` |
| `size.container.dialog` | `dimension` | `560px` |
| `size.container.form` | `dimension` | `480px` |
| `size.container.page` | `dimension` | `1200px` |
| `size.container.toast` | `dimension` | `360px` |
| `size.container.wide` | `dimension` | `1440px` |
| `size.control.lg` | `dimension` | `40px` |
| `size.control.md` | `dimension` | `32px` |
| `size.control.sm` | `dimension` | `28px` |
| `size.control.xl` | `dimension` | `48px` |
| `size.control.xs` | `dimension` | `24px` |
| `size.full` | `dimension` | `100%` |
| `size.grid.min` | `dimension` | `160px` |
| `size.icon.lg` | `dimension` | `24px` |
| `size.icon.md` | `dimension` | `20px` |
| `size.icon.sm` | `dimension` | `16px` |
| `size.row.lg` | `dimension` | `48px` |
| `size.row.md` | `dimension` | `40px` |
| `size.row.sm` | `dimension` | `32px` |
| `size.sidebar` | `dimension` | `240px` |
| `size.skeleton.block` | `dimension` | `96px` |
| `size.skeleton.button` | `dimension` | `96px` |
| `size.skeleton.row` | `dimension` | `40px` |
| `size.target.min` | `dimension` | `24px` |
| `size.textarea.min` | `dimension` | `96px` |
| `size.topbar` | `dimension` | `56px` |
| `space.0` | `dimension` | `0px` |
| `space.1` | `dimension` | `4px` |
| `space.10` | `dimension` | `40px` |
| `space.12` | `dimension` | `48px` |
| `space.16` | `dimension` | `64px` |
| `space.2` | `dimension` | `8px` |
| `space.20` | `dimension` | `80px` |
| `space.24` | `dimension` | `96px` |
| `space.3` | `dimension` | `12px` |
| `space.4` | `dimension` | `16px` |
| `space.5` | `dimension` | `20px` |
| `space.6` | `dimension` | `24px` |
| `space.8` | `dimension` | `32px` |
| `space.card` | `dimension` | `16px` |
| `space.field-gap` | `dimension` | `6px` |
| `space.form-gap` | `dimension` | `16px` |
| `space.inline` | `dimension` | `8px` |
| `space.page-x` | `dimension` | `24px` |
| `space.page-y` | `dimension` | `24px` |
| `space.section` | `dimension` | `32px` |
| `space.stack-md` | `dimension` | `16px` |
| `space.stack-sm` | `dimension` | `8px` |
| `z.base` | `number` | `0` |
| `z.dropdown` | `number` | `1000` |
| `z.modal` | `number` | `1300` |
| `z.overlay` | `number` | `1200` |
| `z.popover` | `number` | `1400` |
| `z.sticky` | `number` | `1100` |
| `z.toast` | `number` | `1500` |
| `z.tooltip` | `number` | `1600` |

## 2. 语义角色（按主题）

| 路径 | 类型 | dark | high-contrast | high-contrast-dark | light |
|---|---|---|---|---|---|
| `semantic.color.action.danger.bg` | `color` | `#dc2626` | `#7f1d1d` | `#991b1b` | `#dc2626` |
| `semantic.color.action.danger.bg-active` | `color` | `#991b1b` | `#450a0a` | `#dc2626` | `#991b1b` |
| `semantic.color.action.danger.bg-hover` | `color` | `#b91c1c` | `#450a0a` | `#b91c1c` | `#b91c1c` |
| `semantic.color.action.danger.border` | `color` | `#dc2626` | `#7f1d1d` | `#991b1b` | `#dc2626` |
| `semantic.color.action.danger.fg` | `color` | `#ffffff` | `#ffffff` | `#ffffff` | `#ffffff` |
| `semantic.color.action.disabled.bg` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantic.color.action.disabled.border` | `color` | `#334155` | `#64748b` | `#475569` | `#e2e8f0` |
| `semantic.color.action.disabled.fg` | `color` | `#475569` | `#475569` | `#64748b` | `#94a3b8` |
| `semantic.color.action.ghost.bg` | `color` | `#00000000` | `#00000000` | `#00000000` | `#00000000` |
| `semantic.color.action.ghost.border` | `color` | `#00000000` | `#00000000` | `#00000000` | `#00000000` |
| `semantic.color.action.ghost.fg` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#1d4ed8` |
| `semantic.color.action.primary.bg` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantic.color.action.primary.bg-active` | `color` | `#bfdbfe` | `#172554` | `#dbeafe` | `#1e40af` |
| `semantic.color.action.primary.bg-hover` | `color` | `#93c5fd` | `#1e3a8a` | `#bfdbfe` | `#1d4ed8` |
| `semantic.color.action.primary.border` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantic.color.action.primary.fg` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantic.color.action.secondary.bg` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantic.color.action.secondary.bg-active` | `color` | `#475569` | `#94a3b8` | `#475569` | `#cbd5e1` |
| `semantic.color.action.secondary.bg-hover` | `color` | `#334155` | `#cbd5e1` | `#334155` | `#e2e8f0` |
| `semantic.color.action.secondary.border` | `color` | `#334155` | `#020617` | `#ffffff` | `#e2e8f0` |
| `semantic.color.action.secondary.fg` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantic.color.border.danger` | `color` | `#f87171` | `#7f1d1d` | `#fca5a5` | `#dc2626` |
| `semantic.color.border.default` | `color` | `#334155` | `#020617` | `#cbd5e1` | `#e2e8f0` |
| `semantic.color.border.focus` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantic.color.border.strong` | `color` | `#64748b` | `#020617` | `#ffffff` | `#64748b` |
| `semantic.color.border.subtle` | `color` | `#1e293b` | `#64748b` | `#334155` | `#f1f5f9` |
| `semantic.color.border.success` | `color` | `#4ade80` | `#14532d` | `#86efac` | `#16a34a` |
| `semantic.color.chart.1` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantic.color.chart.2` | `color` | `#4ade80` | `#14532d` | `#86efac` | `#16a34a` |
| `semantic.color.chart.3` | `color` | `#fbbf24` | `#78350f` | `#fcd34d` | `#d97706` |
| `semantic.color.chart.4` | `color` | `#f87171` | `#7f1d1d` | `#fca5a5` | `#dc2626` |
| `semantic.color.chart.5` | `color` | `#a78bfa` | `#7c3aed` | `#a78bfa` | `#7c3aed` |
| `semantic.color.chart.6` | `color` | `#22d3ee` | `#0891b2` | `#22d3ee` | `#0891b2` |
| `semantic.color.chart.7` | `color` | `#f472b6` | `#db2777` | `#f472b6` | `#db2777` |
| `semantic.color.chart.8` | `color` | `#9ca3af` | `#4b5563` | `#9ca3af` | `#4b5563` |
| `semantic.color.feedback.danger.bg` | `color` | `#450a0a` | `#fef2f2` | `#450a0a` | `#fef2f2` |
| `semantic.color.feedback.danger.border` | `color` | `#991b1b` | `#b91c1c` | `#b91c1c` | `#fecaca` |
| `semantic.color.feedback.danger.fg` | `color` | `#fca5a5` | `#7f1d1d` | `#fca5a5` | `#b91c1c` |
| `semantic.color.feedback.info.bg` | `color` | `#082f49` | `#f0f9ff` | `#082f49` | `#f0f9ff` |
| `semantic.color.feedback.info.border` | `color` | `#075985` | `#0369a1` | `#0369a1` | `#bae6fd` |
| `semantic.color.feedback.info.fg` | `color` | `#7dd3fc` | `#0c4a6e` | `#7dd3fc` | `#0369a1` |
| `semantic.color.feedback.success.bg` | `color` | `#052e16` | `#f0fdf4` | `#052e16` | `#f0fdf4` |
| `semantic.color.feedback.success.border` | `color` | `#166534` | `#15803d` | `#15803d` | `#bbf7d0` |
| `semantic.color.feedback.success.fg` | `color` | `#86efac` | `#14532d` | `#86efac` | `#15803d` |
| `semantic.color.feedback.warning.bg` | `color` | `#451a03` | `#fffbeb` | `#451a03` | `#fffbeb` |
| `semantic.color.feedback.warning.border` | `color` | `#92400e` | `#b45309` | `#b45309` | `#fde68a` |
| `semantic.color.feedback.warning.fg` | `color` | `#fcd34d` | `#78350f` | `#fcd34d` | `#b45309` |
| `semantic.color.focus.ring` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantic.color.focus.ring-offset` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantic.color.overlay.scrim` | `color` | `#000000cc` | `#000000cc` | `#000000cc` | `#000000cc` |
| `semantic.color.selection.bg` | `color` | `#1e3a8a` | `#bfdbfe` | `#1e3a8a` | `#dbeafe` |
| `semantic.color.selection.fg` | `color` | `#dbeafe` | `#172554` | `#dbeafe` | `#1e3a8a` |
| `semantic.color.skeleton.base` | `color` | `#1e293b` | `#cbd5e1` | `#1e293b` | `#e2e8f0` |
| `semantic.color.skeleton.highlight` | `color` | `#334155` | `#e2e8f0` | `#334155` | `#f1f5f9` |
| `semantic.color.surface.canvas` | `color` | `#020617` | `#ffffff` | `#020617` | `#f8fafc` |
| `semantic.color.surface.default` | `color` | `#0f172a` | `#ffffff` | `#020617` | `#ffffff` |
| `semantic.color.surface.disabled` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantic.color.surface.inverse` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantic.color.surface.overlay` | `color` | `#1e293b` | `#ffffff` | `#0f172a` | `#ffffff` |
| `semantic.color.surface.raised` | `color` | `#1e293b` | `#ffffff` | `#0f172a` | `#ffffff` |
| `semantic.color.surface.selected` | `color` | `#172554` | `#dbeafe` | `#172554` | `#eff6ff` |
| `semantic.color.surface.subtle` | `color` | `#1e293b` | `#f1f5f9` | `#0f172a` | `#f1f5f9` |
| `semantic.color.surface.transparent` | `color` | `#00000000` | `#00000000` | `#00000000` | `#00000000` |
| `semantic.color.text.danger` | `color` | `#f87171` | `#7f1d1d` | `#fca5a5` | `#b91c1c` |
| `semantic.color.text.default` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantic.color.text.disabled` | `color` | `#475569` | `#475569` | `#64748b` | `#94a3b8` |
| `semantic.color.text.info` | `color` | `#38bdf8` | `#0c4a6e` | `#7dd3fc` | `#0369a1` |
| `semantic.color.text.inverse` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantic.color.text.link` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#1d4ed8` |
| `semantic.color.text.muted` | `color` | `#94a3b8` | `#1e293b` | `#cbd5e1` | `#475569` |
| `semantic.color.text.on-action` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantic.color.text.subtle` | `color` | `#94a3b8` | `#334155` | `#e2e8f0` | `#64748b` |
| `semantic.color.text.success` | `color` | `#4ade80` | `#14532d` | `#86efac` | `#15803d` |
| `semantic.color.text.warning` | `color` | `#fbbf24` | `#78350f` | `#fcd34d` | `#b45309` |

## 3. 对比度实测

| 名称 | 类型 | 最低要求 | dark | high-contrast | high-contrast-dark | light |
|---|---|---|---|---|---|---|
| `body-on-canvas` | text | 4.5 | 18.41 | 20.17 | 20.17 | 17.06 |
| `body-on-surface` | text | 4.5 | 16.30 | 20.17 | 20.17 | 17.85 |
| `muted-on-surface` | text | 4.5 | 6.96 | 14.63 | 13.59 | 7.58 |
| `body-on-subtle` | text | 4.5 | 13.35 | 18.41 | 17.85 | 16.30 |
| `body-on-selected` | text | 4.5 | 13.41 | 16.53 | 14.69 | 16.40 |
| `subtle-on-surface` | text | 4.5 | 6.96 | 10.35 | 16.36 | 4.76 |
| `inverse-on-inverse` | text | 4.5 | 18.41 | 20.17 | 20.17 | 17.85 |
| `link-on-surface` | text | 4.5 | 7.02 | 8.72 | 11.19 | 6.70 |
| `primary-action` | text | 4.5 | 7.93 | 8.72 | 11.19 | 5.17 |
| `primary-action-hover` | text | 4.5 | 11.19 | 10.36 | 14.20 | 6.70 |
| `primary-action-active` | text | 4.5 | 14.20 | 14.69 | 16.53 | 8.72 |
| `secondary-action` | text | 4.5 | 13.35 | 16.36 | 14.63 | 16.30 |
| `secondary-action-hover` | text | 4.5 | 9.45 | 13.59 | 10.35 | 14.48 |
| `secondary-action-active` | text | 4.5 | 6.92 | 7.87 | 7.58 | 12.02 |
| `danger-action` | text | 4.5 | 4.83 | 10.02 | 8.31 | 4.83 |
| `danger-action-hover` | text | 4.5 | 6.47 | 16.14 | 6.47 | 6.47 |
| `danger-action-active` | text | 4.5 | 8.31 | 16.14 | 4.83 | 8.31 |
| `ghost-action` | text | 4.5 | 7.02 | 8.72 | 11.19 | 6.70 |
| `ghost-action-hover` | text | 4.5 | 5.75 | 7.96 | 9.90 | 6.12 |
| `success-alert` | text | 4.5 | 10.62 | 8.70 | 10.62 | 4.79 |
| `warning-alert` | text | 4.5 | 10.39 | 8.75 | 10.39 | 4.84 |
| `danger-alert` | text | 4.5 | 8.51 | 9.16 | 8.51 | 5.91 |
| `info-alert` | text | 4.5 | 8.32 | 8.87 | 8.32 | 5.57 |
| `border-strong` | ui | 3.0 | 3.75 | 20.17 | 20.17 | 4.76 |
| `focus-on-canvas` | ui | 3.0 | 7.93 | 8.72 | 11.19 | 4.94 |
| `focus-on-surface` | ui | 3.0 | 7.02 | 8.72 | 11.19 | 5.17 |

## 4. 组件配方

| group | widget | 交互 | variants | sizes | required states | parts |
|---|---|---|---|---|---|---|
| `display` | `accordion` | false | default, separated |  |  |  |
| `feedback` | `alert` | false | default, error, forbidden, info, success, warning |  |  |  |
| `navigation` | `anchor` | false | default, horizontal |  |  | item |
| `display` | `avatar` | false | default | lg, md, sm |  |  |
| `navigation` | `back_top` | true | circle, default |  |  |  |
| `display` | `badge` | false | danger, default, info, success, warning |  |  |  |
| `navigation` | `breadcrumb` | false | default |  |  | item |
| `action` | `button` | true | block, danger, default, ghost, icon, link, primary, secondary | lg, md, sm, xl |  |  |
| `action` | `button_group` | false | attached, default, segmented |  |  |  |
| `display` | `carousel` | false | default, fade |  |  |  |
| `display` | `chart` | false | area, bar, default, line, pie |  |  |  |
| `navigation` | `command_palette` | false | default |  |  | input, item |
| `display` | `copy` | false | default, muted |  |  |  |
| `input` | `date_picker` | false | calendar, default, range |  |  | day |
| `display` | `detail` | false | card, default, stat |  |  |  |
| `feedback` | `dialog` | false | alert, confirm, default, modal |  |  | footer, header |
| `layout` | `divider` | false | dashed, default, vertical |  |  |  |
| `feedback` | `drawer` | false | bottom, default, left, right |  |  |  |
| `navigation` | `dropdown_menu` | false | default |  |  | item |
| `feedback` | `empty_state` | false | default, error, forbidden, not_found, success |  |  |  |
| `input` | `field` | false | default, inline |  |  |  |
| `input` | `filters` | false | default |  |  |  |
| `layout` | `flex` | false | between, center, col, column, default, end, row, start, wrap |  |  |  |
| `input` | `form` | false | default, dialog, inline |  |  |  |
| `layout` | `grid` | false | default, four, three, two |  |  |  |
| `feedback` | `hover_card` | false | default |  |  |  |
| `navigation` | `navbar` | false | default |  |  |  |
| `feedback` | `notification` | false | default, error, info, success, warning |  |  |  |
| `page` | `page` | false | default |  |  |  |
| `navigation` | `page_header` | false | default |  |  |  |
| `navigation` | `pagination` | true | default |  | hover, focus-visible, disabled, selected | item |
| `feedback` | `popover` | false | confirm, default |  |  |  |
| `feedback` | `progress` | false | danger, default, success |  |  |  |
| `layout` | `section` | false | aside, card, default, footer, header, toolbar |  |  |  |
| `feedback` | `sheet` | false | bottom, default, left, right |  |  |  |
| `navigation` | `sidebar` | false | default |  |  |  |
| `feedback` | `skeleton` | false | button, default, detail, table |  |  |  |
| `feedback` | `spinner` | false | default | lg, md, sm |  |  |
| `layout` | `splitter` | false | default, vertical |  |  |  |
| `navigation` | `steps` | false | default, dot, vertical |  |  | item |
| `input` | `switch` | true | default |  |  |  |
| `display` | `table` | true | compact, default, list, tree |  | hover, focus-visible | cell, header, row |
| `navigation` | `tabs` | true | default, pills |  |  | trigger |
| `display` | `timeline` | false | alternate, default |  |  |  |
| `feedback` | `toast` | false | default, error, info, success, warning |  |  |  |
| `action` | `toggle` | true | default, outline |  |  |  |
| `action` | `toggle_group` | false | default, segmented |  |  |  |
| `feedback` | `tooltip` | false | default |  |  |  |

### 4.1 组件内部部件

| widget | part | selector |
|---|---|---|
| `anchor` | `item` | `a` |
| `breadcrumb` | `item` | `li` |
| `command_palette` | `input` | `input` |
| `command_palette` | `item` | `button` |
| `date_picker` | `day` | `[role=gridcell] button` |
| `dialog` | `footer` | `footer` |
| `dialog` | `header` | `header` |
| `dropdown_menu` | `item` | `[role=menuitem]` |
| `pagination` | `item` | `a, button` |
| `steps` | `item` | `li` |
| `table` | `cell` | `th, td` |
| `table` | `header` | `thead th` |
| `table` | `row` | `tbody tr` |
| `tabs` | `trigger` | `[role=tab]` |

## 5. 输入控件映射

| `ui.fields[].widget` | control |
|---|---|
| `hidden` | `none` |

## 6. 字段渲染

| `ui.fields[].render` | 属性 |
|---|---|
| `badge` | align-items=center; background={semantic.color.surface.subtle}; display=inline-flex; font-size={font.size.xs}; font-weight={font.weight.medium}; foreground={semantic.color.text.default}; padding-x={space.2}; padding-y={space.1}; radius={radius.badge} |
| `boolean` | align-items=center; display=inline-flex; font-size={font.size.sm}; foreground={semantic.color.text.default}; gap={space.1} |
| `code` | background={semantic.color.surface.subtle}; display=inline-block; font-family={font.family.mono}; font-size={font.size.sm}; foreground={semantic.color.text.default}; padding-x={space.1}; padding-y={space.0}; radius={radius.xs} |
| `date` | font-size={font.size.xs}; foreground={semantic.color.text.muted} |
| `heading` | font-size={font.size.xl}; font-weight={font.weight.semibold}; foreground={semantic.color.text.default}; line-height={font.leading.snug} |
| `image` | display=inline-block; height={size.avatar.lg}; overflow=hidden; radius={radius.md}; width={size.avatar.lg} |
| `link` | cursor=pointer; font-size={font.size.sm}; foreground={semantic.color.text.link}; text-decoration=underline |
| `relative_time` | font-size={font.size.xs}; foreground={semantic.color.text.muted} |
| `text` | font-size={font.size.sm}; foreground={semantic.color.text.default} |

## 7. 文本样式

| 名称 | 属性 |
|---|---|
| `body` | font-family={font.family.sans}; font-size={font.size.base}; font-weight={font.weight.regular}; letter-spacing={font.tracking.normal}; line-height={font.leading.normal} |
| `body-sm` | font-size={font.size.sm}; font-weight={font.weight.regular}; letter-spacing={font.tracking.normal}; line-height={font.leading.normal} |
| `button` | font-size={font.size.sm}; font-weight={font.weight.medium}; letter-spacing={font.tracking.normal}; line-height={font.leading.snug} |
| `caption` | font-size={font.size.xs}; font-weight={font.weight.regular}; letter-spacing={font.tracking.wide}; line-height={font.leading.normal} |
| `code` | font-family={font.family.mono}; font-size={font.size.sm}; font-weight={font.weight.regular}; letter-spacing={font.tracking.normal}; line-height={font.leading.normal} |
| `display` | font-size={font.size.4xl}; font-weight={font.weight.bold}; letter-spacing={font.tracking.tight}; line-height={font.leading.tight} |
| `heading-1` | font-size={font.size.3xl}; font-weight={font.weight.semibold}; letter-spacing={font.tracking.tight}; line-height={font.leading.tight} |
| `heading-2` | font-size={font.size.2xl}; font-weight={font.weight.semibold}; letter-spacing={font.tracking.normal}; line-height={font.leading.snug} |
| `heading-3` | font-size={font.size.xl}; font-weight={font.weight.semibold}; letter-spacing={font.tracking.normal}; line-height={font.leading.snug} |
| `label` | font-size={font.size.sm}; font-weight={font.weight.medium}; letter-spacing={font.tracking.normal}; line-height={font.leading.snug} |

## 8. 无障碍

- 目标尺寸：`{size.target.min}`
- 焦点：可见=true，ring=`{semantic.color.focus.ring}`，width=`{focus.width}`，offset=`{focus.offset}`
- 动效：respect_reduced_motion=true，reduced_duration=`{motion.duration.instant}`


## 9. 参考来源

- W3C Design Tokens Community Group: $type / $value / alias 语法
- GitHub Primer: 语义色层、焦点环、组件状态覆盖率
- Material Design 3: 角色化颜色、状态层、动效降级
- Apple Human Interface Guidelines: 目标尺寸、可读性、深色模式
- Ant Design: seed / map / alias token 分层与组件 token
- shadcn/ui + Tailwind CSS v4: CSS 变量驱动的组件配方

