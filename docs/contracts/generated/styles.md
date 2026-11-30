# 样式契约

> 本文件由 `contracts/_meta/_styles.yaml` 全量生成；禁止手改。生成命令：`make gen-styles`。

**ID**: `meta.styles` · **默认主题**: `light` · **默认品牌**: `blue`

前端设计样式契约：基础值（primitives）、语义颜色（semantics）、品牌配色（brands）、主题（themes）、配方属性词汇、组件配方与可计算的无障碍约束。

## 1. 基础值（primitives）

| 路径 | 类型 | 值 |
|---|---|---|
| `primitives.border.style.dashed` | `strokeStyle` | `dashed` |
| `primitives.border.style.solid` | `strokeStyle` | `solid` |
| `primitives.border.width.0` | `dimension` | `0px` |
| `primitives.border.width.1` | `dimension` | `1px` |
| `primitives.border.width.2` | `dimension` | `2px` |
| `primitives.border.width.4` | `dimension` | `4px` |
| `primitives.breakpoint.2xl` | `dimension` | `1536px` |
| `primitives.breakpoint.lg` | `dimension` | `1024px` |
| `primitives.breakpoint.md` | `dimension` | `768px` |
| `primitives.breakpoint.sm` | `dimension` | `640px` |
| `primitives.breakpoint.xl` | `dimension` | `1280px` |
| `primitives.color.amber.100` | `color` | `#fef3c7` |
| `primitives.color.amber.200` | `color` | `#fde68a` |
| `primitives.color.amber.300` | `color` | `#fcd34d` |
| `primitives.color.amber.400` | `color` | `#fbbf24` |
| `primitives.color.amber.50` | `color` | `#fffbeb` |
| `primitives.color.amber.500` | `color` | `#f59e0b` |
| `primitives.color.amber.600` | `color` | `#d97706` |
| `primitives.color.amber.700` | `color` | `#b45309` |
| `primitives.color.amber.800` | `color` | `#92400e` |
| `primitives.color.amber.900` | `color` | `#78350f` |
| `primitives.color.amber.950` | `color` | `#451a03` |
| `primitives.color.chart.cyan.400` | `color` | `#22d3ee` |
| `primitives.color.chart.cyan.600` | `color` | `#0891b2` |
| `primitives.color.chart.gray.400` | `color` | `#9ca3af` |
| `primitives.color.chart.gray.600` | `color` | `#4b5563` |
| `primitives.color.chart.green.400` | `color` | `#4ade80` |
| `primitives.color.chart.green.600` | `color` | `#16a34a` |
| `primitives.color.chart.pink.400` | `color` | `#f472b6` |
| `primitives.color.chart.pink.600` | `color` | `#db2777` |
| `primitives.color.chart.violet.400` | `color` | `#a78bfa` |
| `primitives.color.chart.violet.600` | `color` | `#7c3aed` |
| `primitives.color.green.100` | `color` | `#dcfce7` |
| `primitives.color.green.200` | `color` | `#bbf7d0` |
| `primitives.color.green.300` | `color` | `#86efac` |
| `primitives.color.green.400` | `color` | `#4ade80` |
| `primitives.color.green.50` | `color` | `#f0fdf4` |
| `primitives.color.green.500` | `color` | `#22c55e` |
| `primitives.color.green.600` | `color` | `#16a34a` |
| `primitives.color.green.700` | `color` | `#15803d` |
| `primitives.color.green.800` | `color` | `#166534` |
| `primitives.color.green.900` | `color` | `#14532d` |
| `primitives.color.green.950` | `color` | `#052e16` |
| `primitives.color.neutral.0` | `color` | `#ffffff` |
| `primitives.color.neutral.100` | `color` | `#f1f5f9` |
| `primitives.color.neutral.200` | `color` | `#e2e8f0` |
| `primitives.color.neutral.300` | `color` | `#cbd5e1` |
| `primitives.color.neutral.400` | `color` | `#94a3b8` |
| `primitives.color.neutral.50` | `color` | `#f8fafc` |
| `primitives.color.neutral.500` | `color` | `#64748b` |
| `primitives.color.neutral.600` | `color` | `#475569` |
| `primitives.color.neutral.700` | `color` | `#334155` |
| `primitives.color.neutral.800` | `color` | `#1e293b` |
| `primitives.color.neutral.900` | `color` | `#0f172a` |
| `primitives.color.neutral.950` | `color` | `#020617` |
| `primitives.color.red.100` | `color` | `#fee2e2` |
| `primitives.color.red.200` | `color` | `#fecaca` |
| `primitives.color.red.300` | `color` | `#fca5a5` |
| `primitives.color.red.400` | `color` | `#f87171` |
| `primitives.color.red.50` | `color` | `#fef2f2` |
| `primitives.color.red.500` | `color` | `#ef4444` |
| `primitives.color.red.600` | `color` | `#dc2626` |
| `primitives.color.red.700` | `color` | `#b91c1c` |
| `primitives.color.red.800` | `color` | `#991b1b` |
| `primitives.color.red.900` | `color` | `#7f1d1d` |
| `primitives.color.red.950` | `color` | `#450a0a` |
| `primitives.color.scrim` | `color` | `#000000cc` |
| `primitives.color.sky.100` | `color` | `#e0f2fe` |
| `primitives.color.sky.200` | `color` | `#bae6fd` |
| `primitives.color.sky.300` | `color` | `#7dd3fc` |
| `primitives.color.sky.400` | `color` | `#38bdf8` |
| `primitives.color.sky.50` | `color` | `#f0f9ff` |
| `primitives.color.sky.500` | `color` | `#0ea5e9` |
| `primitives.color.sky.600` | `color` | `#0284c7` |
| `primitives.color.sky.700` | `color` | `#0369a1` |
| `primitives.color.sky.800` | `color` | `#075985` |
| `primitives.color.sky.900` | `color` | `#0c4a6e` |
| `primitives.color.sky.950` | `color` | `#082f49` |
| `primitives.color.transparent` | `color` | `#00000000` |
| `primitives.focus.offset` | `dimension` | `2px` |
| `primitives.focus.width` | `dimension` | `2px` |
| `primitives.font.family.mono` | `fontFamily` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` |
| `primitives.font.family.sans` | `fontFamily` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` |
| `primitives.font.leading.loose` | `number` | `2` |
| `primitives.font.leading.none` | `number` | `1` |
| `primitives.font.leading.normal` | `number` | `1.5` |
| `primitives.font.leading.relaxed` | `number` | `1.625` |
| `primitives.font.leading.snug` | `number` | `1.375` |
| `primitives.font.leading.tight` | `number` | `1.25` |
| `primitives.font.size.2xl` | `dimension` | `1.5rem` |
| `primitives.font.size.3xl` | `dimension` | `1.875rem` |
| `primitives.font.size.4xl` | `dimension` | `2.25rem` |
| `primitives.font.size.5xl` | `dimension` | `3rem` |
| `primitives.font.size.base` | `dimension` | `1rem` |
| `primitives.font.size.lg` | `dimension` | `1.125rem` |
| `primitives.font.size.sm` | `dimension` | `0.875rem` |
| `primitives.font.size.xl` | `dimension` | `1.25rem` |
| `primitives.font.size.xs` | `dimension` | `0.75rem` |
| `primitives.font.tracking.normal` | `dimension` | `0em` |
| `primitives.font.tracking.tight` | `dimension` | `-0.025em` |
| `primitives.font.tracking.wide` | `dimension` | `0.025em` |
| `primitives.font.weight.bold` | `fontWeight` | `700` |
| `primitives.font.weight.medium` | `fontWeight` | `500` |
| `primitives.font.weight.regular` | `fontWeight` | `400` |
| `primitives.font.weight.semibold` | `fontWeight` | `600` |
| `primitives.motion.duration.base` | `duration` | `150ms` |
| `primitives.motion.duration.fast` | `duration` | `100ms` |
| `primitives.motion.duration.instant` | `duration` | `0ms` |
| `primitives.motion.duration.moderate` | `duration` | `200ms` |
| `primitives.motion.duration.slow` | `duration` | `300ms` |
| `primitives.motion.duration.slower` | `duration` | `400ms` |
| `primitives.motion.easing.accelerate` | `cubicBezier` | `cubic-bezier(0.4, 0, 1, 1)` |
| `primitives.motion.easing.decelerate` | `cubicBezier` | `cubic-bezier(0, 0, 0.2, 1)` |
| `primitives.motion.easing.emphasized` | `cubicBezier` | `cubic-bezier(0.05, 0.7, 0.1, 1)` |
| `primitives.motion.easing.linear` | `cubicBezier` | `cubic-bezier(0, 0, 1, 1)` |
| `primitives.motion.easing.standard` | `cubicBezier` | `cubic-bezier(0.2, 0, 0, 1)` |
| `primitives.opacity.disabled` | `number` | `0.5` |
| `primitives.opacity.ghost` | `number` | `0.4` |
| `primitives.opacity.loading` | `number` | `0.6` |
| `primitives.opacity.muted` | `number` | `0.6` |
| `primitives.opacity.overlay` | `number` | `0.5` |
| `primitives.radius.2xl` | `dimension` | `1rem` |
| `primitives.radius.full` | `dimension` | `9999px` |
| `primitives.radius.lg` | `dimension` | `0.5rem` |
| `primitives.radius.md` | `dimension` | `0.375rem` |
| `primitives.radius.none` | `dimension` | `0px` |
| `primitives.radius.sm` | `dimension` | `0.25rem` |
| `primitives.radius.xl` | `dimension` | `0.75rem` |
| `primitives.radius.xs` | `dimension` | `0.125rem` |
| `primitives.ratio.photo` | `ratio` | `4 / 3` |
| `primitives.ratio.square` | `ratio` | `1 / 1` |
| `primitives.ratio.video` | `ratio` | `16 / 9` |
| `primitives.ratio.wide` | `ratio` | `21 / 9` |
| `primitives.shadow.lg` | `shadow` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` |
| `primitives.shadow.md` | `shadow` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` |
| `primitives.shadow.sm` | `shadow` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` |
| `primitives.shadow.xl` | `shadow` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` |
| `primitives.shadow.xs` | `shadow` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` |
| `primitives.size.avatar.lg` | `dimension` | `2.5rem` |
| `primitives.size.avatar.md` | `dimension` | `2rem` |
| `primitives.size.avatar.sm` | `dimension` | `1.5rem` |
| `primitives.size.chart.lg` | `dimension` | `28rem` |
| `primitives.size.chart.md` | `dimension` | `20rem` |
| `primitives.size.chart.sm` | `dimension` | `12rem` |
| `primitives.size.container.dialog` | `dimension` | `35rem` |
| `primitives.size.container.form` | `dimension` | `30rem` |
| `primitives.size.container.page` | `dimension` | `75rem` |
| `primitives.size.container.toast` | `dimension` | `22.5rem` |
| `primitives.size.container.wide` | `dimension` | `90rem` |
| `primitives.size.control.lg` | `dimension` | `2.5rem` |
| `primitives.size.control.md` | `dimension` | `2rem` |
| `primitives.size.control.sm` | `dimension` | `1.75rem` |
| `primitives.size.control.xl` | `dimension` | `3rem` |
| `primitives.size.control.xs` | `dimension` | `1.5rem` |
| `primitives.size.full` | `dimension` | `100%` |
| `primitives.size.grid.min` | `dimension` | `10rem` |
| `primitives.size.icon.lg` | `dimension` | `1.5rem` |
| `primitives.size.icon.md` | `dimension` | `1.25rem` |
| `primitives.size.icon.sm` | `dimension` | `1rem` |
| `primitives.size.measure` | `dimension` | `65ch` |
| `primitives.size.row.lg` | `dimension` | `3rem` |
| `primitives.size.row.md` | `dimension` | `2.5rem` |
| `primitives.size.row.sm` | `dimension` | `2rem` |
| `primitives.size.screen` | `dimension` | `100vh` |
| `primitives.size.select.max-height` | `dimension` | `16rem` |
| `primitives.size.select.min-width` | `dimension` | `8rem` |
| `primitives.size.sidebar` | `dimension` | `15rem` |
| `primitives.size.skeleton.block` | `dimension` | `6rem` |
| `primitives.size.skeleton.button` | `dimension` | `6rem` |
| `primitives.size.skeleton.row` | `dimension` | `2.5rem` |
| `primitives.size.switch.thumb` | `dimension` | `1.25rem` |
| `primitives.size.switch.travel` | `dimension` | `0.75rem` |
| `primitives.size.target.min` | `dimension` | `1.5rem` |
| `primitives.size.textarea.min` | `dimension` | `6rem` |
| `primitives.size.topbar` | `dimension` | `3.5rem` |
| `primitives.space.0` | `dimension` | `0px` |
| `primitives.space.1` | `dimension` | `0.25rem` |
| `primitives.space.1-5` | `dimension` | `0.375rem` |
| `primitives.space.10` | `dimension` | `2.5rem` |
| `primitives.space.12` | `dimension` | `3rem` |
| `primitives.space.16` | `dimension` | `4rem` |
| `primitives.space.2` | `dimension` | `0.5rem` |
| `primitives.space.20` | `dimension` | `5rem` |
| `primitives.space.24` | `dimension` | `6rem` |
| `primitives.space.3` | `dimension` | `0.75rem` |
| `primitives.space.4` | `dimension` | `1rem` |
| `primitives.space.5` | `dimension` | `1.25rem` |
| `primitives.space.6` | `dimension` | `1.5rem` |
| `primitives.space.8` | `dimension` | `2rem` |
| `primitives.z.base` | `number` | `0` |
| `primitives.z.dropdown` | `number` | `1000` |
| `primitives.z.modal` | `number` | `1300` |
| `primitives.z.overlay` | `number` | `1200` |
| `primitives.z.popover` | `number` | `1400` |
| `primitives.z.sticky` | `number` | `1100` |
| `primitives.z.toast` | `number` | `1500` |
| `primitives.z.tooltip` | `number` | `1600` |

## 2. 品牌配色方案（brands）

每个品牌提供 primary/secondary/accent 三组 50-950 档位；只有 `semantics.color.*` 可以引用 `brand.<槽位>.<档位>`，运行时设置 `data-brand` 即可整体换色。`on` / `on-hover` / `on-active` 是派生值，由 solid/hover/active 档位自动选择黑/白。

| 品牌 | 槽位 | 50 | 100 | 200 | 300 | 400 | 500 | 600 | 700 | 800 | 900 | 950 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| `amber` | `primary` | `#fffbeb` | `#fef3c7` | `#fde68a` | `#fcd34d` | `#fbbf24` | `#f59e0b` | `#d97706` | `#b45309` | `#92400e` | `#78350f` | `#451a03` |
| `amber` | `secondary` | `#fefce8` | `#fef9c3` | `#fef08a` | `#fde047` | `#facc15` | `#eab308` | `#ca8a04` | `#a16207` | `#854d0e` | `#713f12` | `#422006` |
| `amber` | `accent` | `#eef2ff` | `#e0e7ff` | `#c7d2fe` | `#a5b4fc` | `#818cf8` | `#6366f1` | `#4f46e5` | `#4338ca` | `#3730a3` | `#312e81` | `#1e1b4b` |
| `blue` | `primary` | `#eff6ff` | `#dbeafe` | `#bfdbfe` | `#93c5fd` | `#60a5fa` | `#3b82f6` | `#2563eb` | `#1d4ed8` | `#1e40af` | `#1e3a8a` | `#172554` |
| `blue` | `secondary` | `#f0f9ff` | `#e0f2fe` | `#bae6fd` | `#7dd3fc` | `#38bdf8` | `#0ea5e9` | `#0284c7` | `#0369a1` | `#075985` | `#0c4a6e` | `#082f49` |
| `blue` | `accent` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#c2410c` | `#9a3412` | `#7c2d12` | `#5c1f0a` | `#431407` |
| `cyan` | `primary` | `#ecfeff` | `#cffafe` | `#a5f3fc` | `#67e8f9` | `#22d3ee` | `#06b6d4` | `#0891b2` | `#0e7490` | `#155e75` | `#164e63` | `#083344` |
| `cyan` | `secondary` | `#f0f9ff` | `#e0f2fe` | `#bae6fd` | `#7dd3fc` | `#38bdf8` | `#0ea5e9` | `#0284c7` | `#0369a1` | `#075985` | `#0c4a6e` | `#082f49` |
| `cyan` | `accent` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#ea580c` | `#c2410c` | `#9a3412` | `#7c2d12` | `#431407` |
| `emerald` | `primary` | `#ecfdf5` | `#d1fae5` | `#a7f3d0` | `#6ee7b7` | `#34d399` | `#10b981` | `#059669` | `#047857` | `#065f46` | `#064e3b` | `#022c22` |
| `emerald` | `secondary` | `#ecfeff` | `#cffafe` | `#a5f3fc` | `#67e8f9` | `#22d3ee` | `#06b6d4` | `#0891b2` | `#0e7490` | `#155e75` | `#164e63` | `#083344` |
| `emerald` | `accent` | `#fff1f2` | `#ffe4e6` | `#fecdd3` | `#fda4af` | `#fb7185` | `#f43f5e` | `#e11d48` | `#be123c` | `#9f1239` | `#881337` | `#4c0519` |
| `fuchsia` | `primary` | `#fdf4ff` | `#fae8ff` | `#f5d0fe` | `#f0abfc` | `#e879f9` | `#d946ef` | `#c026d3` | `#a21caf` | `#86198f` | `#701a75` | `#4a044e` |
| `fuchsia` | `secondary` | `#eef2ff` | `#e0e7ff` | `#c7d2fe` | `#a5b4fc` | `#818cf8` | `#6366f1` | `#4f46e5` | `#4338ca` | `#3730a3` | `#312e81` | `#1e1b4b` |
| `fuchsia` | `accent` | `#ecfeff` | `#cffafe` | `#a5f3fc` | `#67e8f9` | `#22d3ee` | `#06b6d4` | `#0891b2` | `#0e7490` | `#155e75` | `#164e63` | `#083344` |
| `green` | `primary` | `#f0fdf4` | `#dcfce7` | `#bbf7d0` | `#86efac` | `#4ade80` | `#22c55e` | `#16a34a` | `#15803d` | `#166534` | `#14532d` | `#052e16` |
| `green` | `secondary` | `#f0fdfa` | `#ccfbf1` | `#99f6e4` | `#5eead4` | `#2dd4bf` | `#14b8a6` | `#0d9488` | `#0f766e` | `#115e59` | `#134e4a` | `#042f2e` |
| `green` | `accent` | `#fffbeb` | `#fef3c7` | `#fde68a` | `#fcd34d` | `#fbbf24` | `#f59e0b` | `#d97706` | `#b45309` | `#92400e` | `#78350f` | `#451a03` |
| `indigo` | `primary` | `#eef2ff` | `#e0e7ff` | `#c7d2fe` | `#a5b4fc` | `#818cf8` | `#6366f1` | `#4f46e5` | `#4338ca` | `#3730a3` | `#312e81` | `#1e1b4b` |
| `indigo` | `secondary` | `#ecfeff` | `#cffafe` | `#a5f3fc` | `#67e8f9` | `#22d3ee` | `#06b6d4` | `#0891b2` | `#0e7490` | `#155e75` | `#164e63` | `#083344` |
| `indigo` | `accent` | `#fdf2f8` | `#fce7f3` | `#fbcfe8` | `#f9a8d4` | `#f472b6` | `#ec4899` | `#db2777` | `#be185d` | `#9d174d` | `#831843` | `#500724` |
| `lime` | `primary` | `#f7fee7` | `#ecfccb` | `#d9f99d` | `#bef264` | `#a3e635` | `#84cc16` | `#65a30d` | `#4d7c0f` | `#3f6212` | `#365314` | `#1a2e05` |
| `lime` | `secondary` | `#f0fdf4` | `#dcfce7` | `#bbf7d0` | `#86efac` | `#4ade80` | `#22c55e` | `#16a34a` | `#15803d` | `#166534` | `#14532d` | `#052e16` |
| `lime` | `accent` | `#faf5ff` | `#f3e8ff` | `#e9d5ff` | `#d8b4fe` | `#c084fc` | `#a855f7` | `#9333ea` | `#7e22ce` | `#6b21a8` | `#581c87` | `#3b0764` |
| `orange` | `primary` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#c2410c` | `#9a3412` | `#7c2d12` | `#5c1f0a` | `#431407` |
| `orange` | `secondary` | `#eff6ff` | `#dbeafe` | `#bfdbfe` | `#93c5fd` | `#60a5fa` | `#3b82f6` | `#2563eb` | `#1d4ed8` | `#1e40af` | `#1e3a8a` | `#172554` |
| `orange` | `accent` | `#f0fdfa` | `#ccfbf1` | `#99f6e4` | `#5eead4` | `#2dd4bf` | `#14b8a6` | `#0f766e` | `#115e59` | `#134e4a` | `#0b3b37` | `#042f2e` |
| `pink` | `primary` | `#fdf2f8` | `#fce7f3` | `#fbcfe8` | `#f9a8d4` | `#f472b6` | `#ec4899` | `#db2777` | `#be185d` | `#9d174d` | `#831843` | `#500724` |
| `pink` | `secondary` | `#f5f3ff` | `#ede9fe` | `#ddd6fe` | `#c4b5fd` | `#a78bfa` | `#8b5cf6` | `#7c3aed` | `#6d28d9` | `#5b21b6` | `#4c1d95` | `#2e1065` |
| `pink` | `accent` | `#f0f9ff` | `#e0f2fe` | `#bae6fd` | `#7dd3fc` | `#38bdf8` | `#0ea5e9` | `#0284c7` | `#0369a1` | `#075985` | `#0c4a6e` | `#082f49` |
| `purple` | `primary` | `#faf5ff` | `#f3e8ff` | `#e9d5ff` | `#d8b4fe` | `#c084fc` | `#a855f7` | `#9333ea` | `#7e22ce` | `#6b21a8` | `#581c87` | `#3b0764` |
| `purple` | `secondary` | `#f0fdfa` | `#ccfbf1` | `#99f6e4` | `#5eead4` | `#2dd4bf` | `#14b8a6` | `#0f766e` | `#115e59` | `#134e4a` | `#0b3b37` | `#042f2e` |
| `purple` | `accent` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#c2410c` | `#9a3412` | `#7c2d12` | `#5c1f0a` | `#431407` |
| `red` | `primary` | `#fef2f2` | `#fee2e2` | `#fecaca` | `#fca5a5` | `#f87171` | `#ef4444` | `#dc2626` | `#b91c1c` | `#991b1b` | `#7f1d1d` | `#450a0a` |
| `red` | `secondary` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#ea580c` | `#c2410c` | `#9a3412` | `#7c2d12` | `#431407` |
| `red` | `accent` | `#f8fafc` | `#f1f5f9` | `#e2e8f0` | `#cbd5e1` | `#94a3b8` | `#64748b` | `#475569` | `#334155` | `#1e293b` | `#0f172a` | `#020617` |
| `rose` | `primary` | `#fff1f2` | `#ffe4e6` | `#fecdd3` | `#fda4af` | `#fb7185` | `#f43f5e` | `#be123c` | `#9f1239` | `#881337` | `#5f0d24` | `#4c0519` |
| `rose` | `secondary` | `#eff6ff` | `#dbeafe` | `#bfdbfe` | `#93c5fd` | `#60a5fa` | `#3b82f6` | `#2563eb` | `#1d4ed8` | `#1e40af` | `#1e3a8a` | `#172554` |
| `rose` | `accent` | `#fffbeb` | `#fef3c7` | `#fde68a` | `#fcd34d` | `#fbbf24` | `#f59e0b` | `#d97706` | `#b45309` | `#92400e` | `#78350f` | `#451a03` |
| `sky` | `primary` | `#f0f9ff` | `#e0f2fe` | `#bae6fd` | `#7dd3fc` | `#38bdf8` | `#0ea5e9` | `#0284c7` | `#0369a1` | `#075985` | `#0c4a6e` | `#082f49` |
| `sky` | `secondary` | `#eff6ff` | `#dbeafe` | `#bfdbfe` | `#93c5fd` | `#60a5fa` | `#3b82f6` | `#2563eb` | `#1d4ed8` | `#1e40af` | `#1e3a8a` | `#172554` |
| `sky` | `accent` | `#fff1f2` | `#ffe4e6` | `#fecdd3` | `#fda4af` | `#fb7185` | `#f43f5e` | `#e11d48` | `#be123c` | `#9f1239` | `#881337` | `#4c0519` |
| `slate` | `primary` | `#f8fafc` | `#f1f5f9` | `#e2e8f0` | `#cbd5e1` | `#94a3b8` | `#64748b` | `#475569` | `#334155` | `#1e293b` | `#0f172a` | `#020617` |
| `slate` | `secondary` | `#eef2ff` | `#e0e7ff` | `#c7d2fe` | `#a5b4fc` | `#818cf8` | `#6366f1` | `#4f46e5` | `#4338ca` | `#3730a3` | `#312e81` | `#1e1b4b` |
| `slate` | `accent` | `#fffbeb` | `#fef3c7` | `#fde68a` | `#fcd34d` | `#fbbf24` | `#f59e0b` | `#d97706` | `#b45309` | `#92400e` | `#78350f` | `#451a03` |
| `stone` | `primary` | `#fafaf9` | `#f5f5f4` | `#e7e5e4` | `#d6d3d1` | `#a8a29e` | `#78716c` | `#57534e` | `#44403c` | `#292524` | `#1c1917` | `#0c0a09` |
| `stone` | `secondary` | `#ecfdf5` | `#d1fae5` | `#a7f3d0` | `#6ee7b7` | `#34d399` | `#10b981` | `#059669` | `#047857` | `#065f46` | `#064e3b` | `#022c22` |
| `stone` | `accent` | `#fff7ed` | `#ffedd5` | `#fed7aa` | `#fdba74` | `#fb923c` | `#f97316` | `#ea580c` | `#c2410c` | `#9a3412` | `#7c2d12` | `#431407` |
| `teal` | `primary` | `#f0fdfa` | `#ccfbf1` | `#99f6e4` | `#5eead4` | `#2dd4bf` | `#14b8a6` | `#0f766e` | `#115e59` | `#134e4a` | `#0b3b37` | `#042f2e` |
| `teal` | `secondary` | `#eff6ff` | `#dbeafe` | `#bfdbfe` | `#93c5fd` | `#60a5fa` | `#3b82f6` | `#2563eb` | `#1d4ed8` | `#1e40af` | `#1e3a8a` | `#172554` |
| `teal` | `accent` | `#fff1f2` | `#ffe4e6` | `#fecdd3` | `#fda4af` | `#fb7185` | `#f43f5e` | `#be123c` | `#9f1239` | `#881337` | `#5f0d24` | `#4c0519` |
| `violet` | `primary` | `#f5f3ff` | `#ede9fe` | `#ddd6fe` | `#c4b5fd` | `#a78bfa` | `#8b5cf6` | `#7c3aed` | `#6d28d9` | `#5b21b6` | `#4c1d95` | `#2e1065` |
| `violet` | `secondary` | `#fdf4ff` | `#fae8ff` | `#f5d0fe` | `#f0abfc` | `#e879f9` | `#d946ef` | `#c026d3` | `#a21caf` | `#86198f` | `#701a75` | `#4a044e` |
| `violet` | `accent` | `#f7fee7` | `#ecfccb` | `#d9f99d` | `#bef264` | `#a3e635` | `#84cc16` | `#65a30d` | `#4d7c0f` | `#3f6212` | `#365314` | `#1a2e05` |
| `yellow` | `primary` | `#fefce8` | `#fef9c3` | `#fef08a` | `#fde047` | `#facc15` | `#eab308` | `#ca8a04` | `#a16207` | `#854d0e` | `#713f12` | `#422006` |
| `yellow` | `secondary` | `#fffbeb` | `#fef3c7` | `#fde68a` | `#fcd34d` | `#fbbf24` | `#f59e0b` | `#d97706` | `#b45309` | `#92400e` | `#78350f` | `#451a03` |
| `yellow` | `accent` | `#f5f3ff` | `#ede9fe` | `#ddd6fe` | `#c4b5fd` | `#a78bfa` | `#8b5cf6` | `#7c3aed` | `#6d28d9` | `#5b21b6` | `#4c1d95` | `#2e1065` |
| `zinc` | `primary` | `#fafafa` | `#f4f4f5` | `#e4e4e7` | `#d4d4d8` | `#a1a1aa` | `#71717a` | `#52525b` | `#3f3f46` | `#27272a` | `#18181b` | `#09090b` |
| `zinc` | `secondary` | `#f5f3ff` | `#ede9fe` | `#ddd6fe` | `#c4b5fd` | `#a78bfa` | `#8b5cf6` | `#7c3aed` | `#6d28d9` | `#5b21b6` | `#4c1d95` | `#2e1065` |
| `zinc` | `accent` | `#f7fee7` | `#ecfccb` | `#d9f99d` | `#bef264` | `#a3e635` | `#84cc16` | `#65a30d` | `#4d7c0f` | `#3f6212` | `#365314` | `#1a2e05` |

## 3. 语义值（按主题，默认品牌 `blue`）

| 路径 | 类型 | dark | high-contrast | high-contrast-dark | light |
|---|---|---|---|---|---|
| `semantics.border.style.dashed` | `strokeStyle` | `dashed` | `dashed` | `dashed` | `dashed` |
| `semantics.border.style.solid` | `strokeStyle` | `solid` | `solid` | `solid` | `solid` |
| `semantics.border.width.0` | `dimension` | `0px` | `0px` | `0px` | `0px` |
| `semantics.border.width.1` | `dimension` | `1px` | `1px` | `1px` | `1px` |
| `semantics.border.width.2` | `dimension` | `2px` | `2px` | `2px` | `2px` |
| `semantics.border.width.4` | `dimension` | `4px` | `4px` | `4px` | `4px` |
| `semantics.breakpoint.2xl` | `dimension` | `1536px` | `1536px` | `1536px` | `1536px` |
| `semantics.breakpoint.lg` | `dimension` | `1024px` | `1024px` | `1024px` | `1024px` |
| `semantics.breakpoint.md` | `dimension` | `768px` | `768px` | `768px` | `768px` |
| `semantics.breakpoint.sm` | `dimension` | `640px` | `640px` | `640px` | `640px` |
| `semantics.breakpoint.xl` | `dimension` | `1280px` | `1280px` | `1280px` | `1280px` |
| `semantics.color.action.accent.bg` | `color` | `#fb923c` | `#7c2d12` | `#fdba74` | `#c2410c` |
| `semantics.color.action.accent.bg-active` | `color` | `#fed7aa` | `#431407` | `#ffedd5` | `#7c2d12` |
| `semantics.color.action.accent.bg-hover` | `color` | `#fdba74` | `#5c1f0a` | `#fed7aa` | `#9a3412` |
| `semantics.color.action.accent.border` | `color` | `#fb923c` | `#7c2d12` | `#fdba74` | `#c2410c` |
| `semantics.color.action.accent.fg` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.accent.fg-active` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.accent.fg-hover` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.danger.bg` | `color` | `#dc2626` | `#7f1d1d` | `#991b1b` | `#dc2626` |
| `semantics.color.action.danger.bg-active` | `color` | `#991b1b` | `#450a0a` | `#dc2626` | `#991b1b` |
| `semantics.color.action.danger.bg-hover` | `color` | `#b91c1c` | `#450a0a` | `#b91c1c` | `#b91c1c` |
| `semantics.color.action.danger.border` | `color` | `#dc2626` | `#7f1d1d` | `#991b1b` | `#dc2626` |
| `semantics.color.action.danger.fg` | `color` | `#ffffff` | `#ffffff` | `#ffffff` | `#ffffff` |
| `semantics.color.action.disabled.bg` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantics.color.action.disabled.border` | `color` | `#334155` | `#64748b` | `#475569` | `#e2e8f0` |
| `semantics.color.action.disabled.fg` | `color` | `#475569` | `#475569` | `#64748b` | `#94a3b8` |
| `semantics.color.action.ghost.fg` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#1e40af` |
| `semantics.color.action.primary.bg` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantics.color.action.primary.bg-active` | `color` | `#bfdbfe` | `#172554` | `#dbeafe` | `#1e40af` |
| `semantics.color.action.primary.bg-hover` | `color` | `#93c5fd` | `#1e3a8a` | `#bfdbfe` | `#1d4ed8` |
| `semantics.color.action.primary.border` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantics.color.action.primary.fg` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.primary.fg-active` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.primary.fg-hover` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.secondary.bg` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantics.color.action.secondary.bg-active` | `color` | `#475569` | `#94a3b8` | `#475569` | `#cbd5e1` |
| `semantics.color.action.secondary.bg-hover` | `color` | `#334155` | `#cbd5e1` | `#334155` | `#e2e8f0` |
| `semantics.color.action.secondary.border` | `color` | `#334155` | `#020617` | `#ffffff` | `#e2e8f0` |
| `semantics.color.action.secondary.fg` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantics.color.action.support.bg` | `color` | `#38bdf8` | `#075985` | `#7dd3fc` | `#0284c7` |
| `semantics.color.action.support.bg-active` | `color` | `#bae6fd` | `#082f49` | `#e0f2fe` | `#075985` |
| `semantics.color.action.support.bg-hover` | `color` | `#7dd3fc` | `#0c4a6e` | `#bae6fd` | `#0369a1` |
| `semantics.color.action.support.border` | `color` | `#38bdf8` | `#075985` | `#7dd3fc` | `#0284c7` |
| `semantics.color.action.support.fg` | `color` | `#020617` | `#ffffff` | `#020617` | `#020617` |
| `semantics.color.action.support.fg-active` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.action.support.fg-hover` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.badge.accent.bg` | `color` | `#431407` | `#ffedd5` | `#431407` | `#fff7ed` |
| `semantics.color.badge.accent.fg` | `color` | `#fb923c` | `#7c2d12` | `#fdba74` | `#7c2d12` |
| `semantics.color.badge.primary.bg` | `color` | `#172554` | `#dbeafe` | `#172554` | `#eff6ff` |
| `semantics.color.badge.primary.fg` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#1e40af` |
| `semantics.color.badge.secondary.bg` | `color` | `#082f49` | `#e0f2fe` | `#082f49` | `#f0f9ff` |
| `semantics.color.badge.secondary.fg` | `color` | `#38bdf8` | `#075985` | `#7dd3fc` | `#075985` |
| `semantics.color.border.danger` | `color` | `#f87171` | `#7f1d1d` | `#fca5a5` | `#dc2626` |
| `semantics.color.border.default` | `color` | `#334155` | `#020617` | `#cbd5e1` | `#e2e8f0` |
| `semantics.color.border.focus` | `color` | `#60a5fa` | `#1e3a8a` | `#93c5fd` | `#1d4ed8` |
| `semantics.color.border.strong` | `color` | `#64748b` | `#020617` | `#ffffff` | `#64748b` |
| `semantics.color.border.subtle` | `color` | `#1e293b` | `#64748b` | `#334155` | `#f1f5f9` |
| `semantics.color.border.success` | `color` | `#4ade80` | `#14532d` | `#86efac` | `#16a34a` |
| `semantics.color.chart.1` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#2563eb` |
| `semantics.color.chart.2` | `color` | `#38bdf8` | `#075985` | `#7dd3fc` | `#0284c7` |
| `semantics.color.chart.3` | `color` | `#fb923c` | `#7c2d12` | `#fdba74` | `#c2410c` |
| `semantics.color.chart.4` | `color` | `#a78bfa` | `#7c3aed` | `#a78bfa` | `#7c3aed` |
| `semantics.color.chart.5` | `color` | `#22d3ee` | `#0891b2` | `#22d3ee` | `#0891b2` |
| `semantics.color.chart.6` | `color` | `#f472b6` | `#db2777` | `#f472b6` | `#db2777` |
| `semantics.color.chart.7` | `color` | `#9ca3af` | `#4b5563` | `#9ca3af` | `#4b5563` |
| `semantics.color.chart.8` | `color` | `#4ade80` | `#16a34a` | `#4ade80` | `#16a34a` |
| `semantics.color.feedback.danger.bg` | `color` | `#450a0a` | `#fef2f2` | `#450a0a` | `#fef2f2` |
| `semantics.color.feedback.danger.border` | `color` | `#991b1b` | `#b91c1c` | `#b91c1c` | `#fecaca` |
| `semantics.color.feedback.danger.fg` | `color` | `#fca5a5` | `#7f1d1d` | `#fca5a5` | `#b91c1c` |
| `semantics.color.feedback.info.bg` | `color` | `#082f49` | `#f0f9ff` | `#082f49` | `#f0f9ff` |
| `semantics.color.feedback.info.border` | `color` | `#075985` | `#0369a1` | `#0369a1` | `#bae6fd` |
| `semantics.color.feedback.info.fg` | `color` | `#7dd3fc` | `#0c4a6e` | `#7dd3fc` | `#0369a1` |
| `semantics.color.feedback.success.bg` | `color` | `#052e16` | `#f0fdf4` | `#052e16` | `#f0fdf4` |
| `semantics.color.feedback.success.border` | `color` | `#166534` | `#15803d` | `#15803d` | `#bbf7d0` |
| `semantics.color.feedback.success.fg` | `color` | `#86efac` | `#14532d` | `#86efac` | `#15803d` |
| `semantics.color.feedback.warning.bg` | `color` | `#451a03` | `#fffbeb` | `#451a03` | `#fffbeb` |
| `semantics.color.feedback.warning.border` | `color` | `#92400e` | `#b45309` | `#b45309` | `#fde68a` |
| `semantics.color.feedback.warning.fg` | `color` | `#fcd34d` | `#78350f` | `#fcd34d` | `#b45309` |
| `semantics.color.focus.ring` | `color` | `#60a5fa` | `#1e3a8a` | `#93c5fd` | `#1d4ed8` |
| `semantics.color.focus.ring-offset` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.overlay.scrim` | `color` | `#000000cc` | `#000000cc` | `#000000cc` | `#000000cc` |
| `semantics.color.selection.bg` | `color` | `#082f49` | `#e0f2fe` | `#082f49` | `#f0f9ff` |
| `semantics.color.selection.fg` | `color` | `#38bdf8` | `#075985` | `#7dd3fc` | `#075985` |
| `semantics.color.skeleton.base` | `color` | `#1e293b` | `#cbd5e1` | `#1e293b` | `#e2e8f0` |
| `semantics.color.skeleton.highlight` | `color` | `#334155` | `#e2e8f0` | `#334155` | `#f1f5f9` |
| `semantics.color.surface.canvas` | `color` | `#020617` | `#ffffff` | `#020617` | `#f8fafc` |
| `semantics.color.surface.default` | `color` | `#0f172a` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.surface.disabled` | `color` | `#1e293b` | `#e2e8f0` | `#1e293b` | `#f1f5f9` |
| `semantics.color.surface.inverse` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantics.color.surface.overlay` | `color` | `#1e293b` | `#ffffff` | `#0f172a` | `#ffffff` |
| `semantics.color.surface.raised` | `color` | `#1e293b` | `#ffffff` | `#0f172a` | `#ffffff` |
| `semantics.color.surface.selected` | `color` | `#082f49` | `#e0f2fe` | `#082f49` | `#f0f9ff` |
| `semantics.color.surface.subtle` | `color` | `#1e293b` | `#f1f5f9` | `#0f172a` | `#f1f5f9` |
| `semantics.color.surface.transparent` | `color` | `#00000000` | `#00000000` | `#00000000` | `#00000000` |
| `semantics.color.text.danger` | `color` | `#f87171` | `#7f1d1d` | `#fca5a5` | `#b91c1c` |
| `semantics.color.text.default` | `color` | `#f1f5f9` | `#020617` | `#ffffff` | `#0f172a` |
| `semantics.color.text.disabled` | `color` | `#475569` | `#475569` | `#64748b` | `#94a3b8` |
| `semantics.color.text.info` | `color` | `#38bdf8` | `#0c4a6e` | `#7dd3fc` | `#0369a1` |
| `semantics.color.text.inverse` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.text.link` | `color` | `#60a5fa` | `#1e40af` | `#93c5fd` | `#1e40af` |
| `semantics.color.text.muted` | `color` | `#94a3b8` | `#1e293b` | `#cbd5e1` | `#475569` |
| `semantics.color.text.on-solid` | `color` | `#020617` | `#ffffff` | `#020617` | `#ffffff` |
| `semantics.color.text.placeholder` | `color` | `#94a3b8` | `#334155` | `#cbd5e1` | `#64748b` |
| `semantics.color.text.subtle` | `color` | `#94a3b8` | `#334155` | `#e2e8f0` | `#64748b` |
| `semantics.color.text.success` | `color` | `#4ade80` | `#14532d` | `#86efac` | `#15803d` |
| `semantics.color.text.warning` | `color` | `#fbbf24` | `#78350f` | `#fcd34d` | `#b45309` |
| `semantics.focus.offset` | `dimension` | `2px` | `2px` | `2px` | `2px` |
| `semantics.focus.width` | `dimension` | `2px` | `2px` | `2px` | `2px` |
| `semantics.font.family.mono` | `fontFamily` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` | `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace` |
| `semantics.font.family.sans` | `fontFamily` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` | `Inter, ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif` |
| `semantics.font.leading.loose` | `number` | `2` | `2` | `2` | `2` |
| `semantics.font.leading.none` | `number` | `1` | `1` | `1` | `1` |
| `semantics.font.leading.normal` | `number` | `1.5` | `1.5` | `1.5` | `1.5` |
| `semantics.font.leading.relaxed` | `number` | `1.625` | `1.625` | `1.625` | `1.625` |
| `semantics.font.leading.snug` | `number` | `1.375` | `1.375` | `1.375` | `1.375` |
| `semantics.font.leading.tight` | `number` | `1.25` | `1.25` | `1.25` | `1.25` |
| `semantics.font.size.2xl` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.font.size.3xl` | `dimension` | `1.875rem` | `1.875rem` | `1.875rem` | `1.875rem` |
| `semantics.font.size.4xl` | `dimension` | `2.25rem` | `2.25rem` | `2.25rem` | `2.25rem` |
| `semantics.font.size.5xl` | `dimension` | `3rem` | `3rem` | `3rem` | `3rem` |
| `semantics.font.size.base` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.font.size.lg` | `dimension` | `1.125rem` | `1.125rem` | `1.125rem` | `1.125rem` |
| `semantics.font.size.sm` | `dimension` | `0.875rem` | `0.875rem` | `0.875rem` | `0.875rem` |
| `semantics.font.size.xl` | `dimension` | `1.25rem` | `1.25rem` | `1.25rem` | `1.25rem` |
| `semantics.font.size.xs` | `dimension` | `0.75rem` | `0.75rem` | `0.75rem` | `0.75rem` |
| `semantics.font.tracking.normal` | `dimension` | `0em` | `0em` | `0em` | `0em` |
| `semantics.font.tracking.tight` | `dimension` | `-0.025em` | `-0.025em` | `-0.025em` | `-0.025em` |
| `semantics.font.tracking.wide` | `dimension` | `0.025em` | `0.025em` | `0.025em` | `0.025em` |
| `semantics.font.weight.bold` | `fontWeight` | `700` | `700` | `700` | `700` |
| `semantics.font.weight.medium` | `fontWeight` | `500` | `500` | `500` | `500` |
| `semantics.font.weight.regular` | `fontWeight` | `400` | `400` | `400` | `400` |
| `semantics.font.weight.semibold` | `fontWeight` | `600` | `600` | `600` | `600` |
| `semantics.motion.duration.base` | `duration` | `150ms` | `150ms` | `150ms` | `150ms` |
| `semantics.motion.duration.fast` | `duration` | `100ms` | `100ms` | `100ms` | `100ms` |
| `semantics.motion.duration.instant` | `duration` | `0ms` | `0ms` | `0ms` | `0ms` |
| `semantics.motion.duration.moderate` | `duration` | `200ms` | `200ms` | `200ms` | `200ms` |
| `semantics.motion.duration.slow` | `duration` | `300ms` | `300ms` | `300ms` | `300ms` |
| `semantics.motion.duration.slower` | `duration` | `400ms` | `400ms` | `400ms` | `400ms` |
| `semantics.motion.easing.accelerate` | `cubicBezier` | `cubic-bezier(0.4, 0, 1, 1)` | `cubic-bezier(0.4, 0, 1, 1)` | `cubic-bezier(0.4, 0, 1, 1)` | `cubic-bezier(0.4, 0, 1, 1)` |
| `semantics.motion.easing.decelerate` | `cubicBezier` | `cubic-bezier(0, 0, 0.2, 1)` | `cubic-bezier(0, 0, 0.2, 1)` | `cubic-bezier(0, 0, 0.2, 1)` | `cubic-bezier(0, 0, 0.2, 1)` |
| `semantics.motion.easing.emphasized` | `cubicBezier` | `cubic-bezier(0.05, 0.7, 0.1, 1)` | `cubic-bezier(0.05, 0.7, 0.1, 1)` | `cubic-bezier(0.05, 0.7, 0.1, 1)` | `cubic-bezier(0.05, 0.7, 0.1, 1)` |
| `semantics.motion.easing.linear` | `cubicBezier` | `cubic-bezier(0, 0, 1, 1)` | `cubic-bezier(0, 0, 1, 1)` | `cubic-bezier(0, 0, 1, 1)` | `cubic-bezier(0, 0, 1, 1)` |
| `semantics.motion.easing.standard` | `cubicBezier` | `cubic-bezier(0.2, 0, 0, 1)` | `cubic-bezier(0.2, 0, 0, 1)` | `cubic-bezier(0.2, 0, 0, 1)` | `cubic-bezier(0.2, 0, 0, 1)` |
| `semantics.opacity.disabled` | `number` | `0.5` | `0.5` | `0.5` | `0.5` |
| `semantics.opacity.ghost` | `number` | `0.4` | `0.4` | `0.4` | `0.4` |
| `semantics.opacity.loading` | `number` | `0.6` | `0.6` | `0.6` | `0.6` |
| `semantics.opacity.muted` | `number` | `0.6` | `0.6` | `0.6` | `0.6` |
| `semantics.opacity.overlay` | `number` | `0.5` | `0.5` | `0.5` | `0.5` |
| `semantics.radius.2xl` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.radius.badge` | `dimension` | `9999px` | `9999px` | `9999px` | `9999px` |
| `semantics.radius.card` | `dimension` | `0.75rem` | `0.75rem` | `0.75rem` | `0.75rem` |
| `semantics.radius.control` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.radius.dialog` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.radius.full` | `dimension` | `9999px` | `9999px` | `9999px` | `9999px` |
| `semantics.radius.input` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.radius.lg` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.radius.md` | `dimension` | `0.375rem` | `0.375rem` | `0.375rem` | `0.375rem` |
| `semantics.radius.none` | `dimension` | `0px` | `0px` | `0px` | `0px` |
| `semantics.radius.sm` | `dimension` | `0.25rem` | `0.25rem` | `0.25rem` | `0.25rem` |
| `semantics.radius.xl` | `dimension` | `0.75rem` | `0.75rem` | `0.75rem` | `0.75rem` |
| `semantics.radius.xs` | `dimension` | `0.125rem` | `0.125rem` | `0.125rem` | `0.125rem` |
| `semantics.ratio.photo` | `ratio` | `4 / 3` | `4 / 3` | `4 / 3` | `4 / 3` |
| `semantics.ratio.square` | `ratio` | `1 / 1` | `1 / 1` | `1 / 1` | `1 / 1` |
| `semantics.ratio.video` | `ratio` | `16 / 9` | `16 / 9` | `16 / 9` | `16 / 9` |
| `semantics.ratio.wide` | `ratio` | `21 / 9` | `21 / 9` | `21 / 9` | `21 / 9` |
| `semantics.shadow.lg` | `shadow` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` | `0 10px 15px -3px rgb(0 0 0 / 0.10), 0 4px 6px -4px rgb(0 0 0 / 0.10)` |
| `semantics.shadow.md` | `shadow` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` | `0 4px 6px -1px rgb(0 0 0 / 0.10), 0 2px 4px -2px rgb(0 0 0 / 0.10)` |
| `semantics.shadow.sm` | `shadow` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` | `0 1px 3px 0 rgb(0 0 0 / 0.10), 0 1px 2px -1px rgb(0 0 0 / 0.10)` |
| `semantics.shadow.xl` | `shadow` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` | `0 20px 25px -5px rgb(0 0 0 / 0.10), 0 8px 10px -6px rgb(0 0 0 / 0.10)` |
| `semantics.shadow.xs` | `shadow` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` | `0 1px 2px 0 rgb(0 0 0 / 0.05)` |
| `semantics.size.avatar.lg` | `dimension` | `2.5rem` | `2.5rem` | `2.5rem` | `2.5rem` |
| `semantics.size.avatar.md` | `dimension` | `2rem` | `2rem` | `2rem` | `2rem` |
| `semantics.size.avatar.sm` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.size.chart.lg` | `dimension` | `28rem` | `28rem` | `28rem` | `28rem` |
| `semantics.size.chart.md` | `dimension` | `20rem` | `20rem` | `20rem` | `20rem` |
| `semantics.size.chart.sm` | `dimension` | `12rem` | `12rem` | `12rem` | `12rem` |
| `semantics.size.container.dialog` | `dimension` | `35rem` | `35rem` | `35rem` | `35rem` |
| `semantics.size.container.form` | `dimension` | `30rem` | `30rem` | `30rem` | `30rem` |
| `semantics.size.container.page` | `dimension` | `75rem` | `75rem` | `75rem` | `75rem` |
| `semantics.size.container.toast` | `dimension` | `22.5rem` | `22.5rem` | `22.5rem` | `22.5rem` |
| `semantics.size.container.wide` | `dimension` | `90rem` | `90rem` | `90rem` | `90rem` |
| `semantics.size.control.lg` | `dimension` | `2.5rem` | `2.5rem` | `2.5rem` | `2.5rem` |
| `semantics.size.control.md` | `dimension` | `2rem` | `2rem` | `2rem` | `2rem` |
| `semantics.size.control.sm` | `dimension` | `1.75rem` | `1.75rem` | `1.75rem` | `1.75rem` |
| `semantics.size.control.xl` | `dimension` | `3rem` | `3rem` | `3rem` | `3rem` |
| `semantics.size.control.xs` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.size.full` | `dimension` | `100%` | `100%` | `100%` | `100%` |
| `semantics.size.grid.min` | `dimension` | `10rem` | `10rem` | `10rem` | `10rem` |
| `semantics.size.icon.lg` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.size.icon.md` | `dimension` | `1.25rem` | `1.25rem` | `1.25rem` | `1.25rem` |
| `semantics.size.icon.sm` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.size.measure` | `dimension` | `65ch` | `65ch` | `65ch` | `65ch` |
| `semantics.size.row.lg` | `dimension` | `3rem` | `3rem` | `3rem` | `3rem` |
| `semantics.size.row.md` | `dimension` | `2.5rem` | `2.5rem` | `2.5rem` | `2.5rem` |
| `semantics.size.row.sm` | `dimension` | `2rem` | `2rem` | `2rem` | `2rem` |
| `semantics.size.screen` | `dimension` | `100vh` | `100vh` | `100vh` | `100vh` |
| `semantics.size.select.max-height` | `dimension` | `16rem` | `16rem` | `16rem` | `16rem` |
| `semantics.size.select.min-width` | `dimension` | `8rem` | `8rem` | `8rem` | `8rem` |
| `semantics.size.sidebar` | `dimension` | `15rem` | `15rem` | `15rem` | `15rem` |
| `semantics.size.skeleton.block` | `dimension` | `6rem` | `6rem` | `6rem` | `6rem` |
| `semantics.size.skeleton.button` | `dimension` | `6rem` | `6rem` | `6rem` | `6rem` |
| `semantics.size.skeleton.row` | `dimension` | `2.5rem` | `2.5rem` | `2.5rem` | `2.5rem` |
| `semantics.size.switch.thumb` | `dimension` | `1.25rem` | `1.25rem` | `1.25rem` | `1.25rem` |
| `semantics.size.switch.travel` | `dimension` | `0.75rem` | `0.75rem` | `0.75rem` | `0.75rem` |
| `semantics.size.target.min` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.size.textarea.min` | `dimension` | `6rem` | `6rem` | `6rem` | `6rem` |
| `semantics.size.topbar` | `dimension` | `3.5rem` | `3.5rem` | `3.5rem` | `3.5rem` |
| `semantics.space.0` | `dimension` | `0px` | `0px` | `0px` | `0px` |
| `semantics.space.1` | `dimension` | `0.25rem` | `0.25rem` | `0.25rem` | `0.25rem` |
| `semantics.space.1-5` | `dimension` | `0.375rem` | `0.375rem` | `0.375rem` | `0.375rem` |
| `semantics.space.10` | `dimension` | `2.5rem` | `2.5rem` | `2.5rem` | `2.5rem` |
| `semantics.space.12` | `dimension` | `3rem` | `3rem` | `3rem` | `3rem` |
| `semantics.space.16` | `dimension` | `4rem` | `4rem` | `4rem` | `4rem` |
| `semantics.space.2` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.space.20` | `dimension` | `5rem` | `5rem` | `5rem` | `5rem` |
| `semantics.space.24` | `dimension` | `6rem` | `6rem` | `6rem` | `6rem` |
| `semantics.space.3` | `dimension` | `0.75rem` | `0.75rem` | `0.75rem` | `0.75rem` |
| `semantics.space.4` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.space.5` | `dimension` | `1.25rem` | `1.25rem` | `1.25rem` | `1.25rem` |
| `semantics.space.6` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.space.8` | `dimension` | `2rem` | `2rem` | `2rem` | `2rem` |
| `semantics.space.card` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.space.field-gap` | `dimension` | `0.375rem` | `0.375rem` | `0.375rem` | `0.375rem` |
| `semantics.space.form-gap` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.space.inline` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.space.page-x` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.space.page-y` | `dimension` | `1.5rem` | `1.5rem` | `1.5rem` | `1.5rem` |
| `semantics.space.section` | `dimension` | `2rem` | `2rem` | `2rem` | `2rem` |
| `semantics.space.stack-md` | `dimension` | `1rem` | `1rem` | `1rem` | `1rem` |
| `semantics.space.stack-sm` | `dimension` | `0.5rem` | `0.5rem` | `0.5rem` | `0.5rem` |
| `semantics.z.base` | `number` | `0` | `0` | `0` | `0` |
| `semantics.z.dropdown` | `number` | `1000` | `1000` | `1000` | `1000` |
| `semantics.z.modal` | `number` | `1300` | `1300` | `1300` | `1300` |
| `semantics.z.overlay` | `number` | `1200` | `1200` | `1200` | `1200` |
| `semantics.z.popover` | `number` | `1400` | `1400` | `1400` | `1400` |
| `semantics.z.sticky` | `number` | `1100` | `1100` | `1100` | `1100` |
| `semantics.z.toast` | `number` | `1500` | `1500` | `1500` | `1500` |
| `semantics.z.tooltip` | `number` | `1600` | `1600` | `1600` | `1600` |

## 4. 对比度实测

每个单元格是全部品牌中的最低值；checker 对每个主题×品牌组合分别校验。

| 名称 | 类型 | 最低要求 | dark | high-contrast | high-contrast-dark | light |
|---|---|---|---|---|---|---|
| `body-on-canvas` | text | 4.5 | 18.41 | 20.17 | 20.17 | 17.06 |
| `body-on-surface` | text | 4.5 | 16.30 | 20.17 | 20.17 | 17.85 |
| `muted-on-surface` | text | 4.5 | 6.96 | 14.63 | 13.59 | 7.58 |
| `body-on-subtle` | text | 4.5 | 13.35 | 18.41 | 17.85 | 16.30 |
| `body-on-selected` | text | 4.5 | 12.23 | 16.37 | 13.40 | 15.97 |
| `subtle-on-surface` | text | 4.5 | 6.96 | 10.35 | 16.36 | 4.76 |
| `placeholder-on-surface` | text | 4.5 | 6.96 | 10.35 | 13.59 | 4.76 |
| `selection-on-secondary` | text | 4.5 | 5.36 | 6.37 | 8.02 | 6.62 |
| `accent-badge` | text | 4.5 | 5.36 | 6.37 | 8.02 | 6.84 |
| `primary-badge` | text | 4.5 | 5.36 | 6.37 | 8.02 | 6.62 |
| `secondary-badge` | text | 4.5 | 5.36 | 6.37 | 8.02 | 6.62 |
| `inverse-on-inverse` | text | 4.5 | 18.41 | 20.17 | 20.17 | 17.85 |
| `link-on-surface` | text | 4.5 | 5.98 | 6.85 | 10.12 | 6.85 |
| `primary-action` | text | 4.5 | 6.76 | 6.85 | 10.12 | 4.60 |
| `primary-action-hover` | text | 4.5 | 10.12 | 8.67 | 13.52 | 4.92 |
| `primary-action-active` | text | 4.5 | 13.52 | 13.40 | 16.37 | 6.85 |
| `secondary-action` | text | 4.5 | 13.35 | 16.36 | 14.63 | 16.30 |
| `secondary-action-hover` | text | 4.5 | 9.45 | 13.59 | 10.35 | 14.48 |
| `secondary-action-active` | text | 4.5 | 6.92 | 7.87 | 7.58 | 12.02 |
| `support-action` | text | 4.5 | 6.76 | 6.85 | 10.12 | 4.71 |
| `support-action-hover` | text | 4.5 | 10.12 | 8.67 | 13.52 | 4.92 |
| `support-action-active` | text | 4.5 | 13.52 | 13.40 | 16.37 | 6.85 |
| `accent-action` | text | 4.5 | 6.76 | 7.08 | 10.12 | 4.60 |
| `accent-action-hover` | text | 4.5 | 10.12 | 8.73 | 13.52 | 4.99 |
| `accent-action-active` | text | 4.5 | 13.52 | 13.40 | 16.37 | 7.08 |
| `danger-action` | text | 4.5 | 4.83 | 10.02 | 8.31 | 4.83 |
| `danger-action-hover` | text | 4.5 | 6.47 | 16.14 | 6.47 | 6.47 |
| `danger-action-active` | text | 4.5 | 8.31 | 16.14 | 4.83 | 8.31 |
| `ghost-action` | text | 4.5 | 5.98 | 6.85 | 10.12 | 6.85 |
| `ghost-action-hover` | text | 4.5 | 4.90 | 6.25 | 8.96 | 6.25 |
| `success-alert` | text | 4.5 | 10.62 | 8.70 | 10.62 | 4.79 |
| `warning-alert` | text | 4.5 | 10.39 | 8.75 | 10.39 | 4.84 |
| `danger-alert` | text | 4.5 | 8.51 | 9.16 | 8.51 | 5.91 |
| `info-alert` | text | 4.5 | 8.32 | 8.87 | 8.32 | 5.57 |
| `border-strong` | ui | 3.0 | 3.75 | 20.17 | 20.17 | 4.76 |
| `focus-on-canvas` | ui | 3.0 | 6.76 | 8.67 | 10.12 | 4.71 |
| `focus-on-surface` | ui | 3.0 | 5.98 | 8.67 | 10.12 | 4.92 |

## 5. 配方属性词汇（vocabularies）

| 属性 | CSS | 约束 |
|---|---|---|
| `accent-color` | `accent-color` | 引用 color |
| `align-items` | `align-items` | 关键字：stretch / flex-start / center / flex-end / baseline |
| `animation` | `animation` | 取值：fade-in / slide-in-bottom / slide-in-left / slide-in-right / spin |
| `appearance` | `appearance` | 关键字：none / auto |
| `aspect-ratio` | `aspect-ratio` | 引用 ratio |
| `background` | `background-color` | 引用 color |
| `border-bottom-color` | `border-bottom-color` | 引用 color |
| `border-bottom-width` | `border-bottom-width` | 引用 dimension |
| `border-collapse` | `border-collapse` | 关键字：collapse / separate |
| `border-color` | `border-color` | 引用 color |
| `border-left-color` | `border-left-color` | 引用 color |
| `border-left-width` | `border-left-width` | 引用 dimension |
| `border-right-color` | `border-right-color` | 引用 color |
| `border-right-width` | `border-right-width` | 引用 dimension |
| `border-style` | `border-style` | 引用 strokeStyle |
| `border-top-color` | `border-top-color` | 引用 color |
| `border-top-width` | `border-top-width` | 引用 dimension |
| `border-width` | `border-width` | 引用 dimension |
| `caret-color` | `caret-color` | 引用 color |
| `cursor` | `cursor` | 关键字：auto / default / pointer / not-allowed / text / grab / grabbing / col-resize / row-resize / move / progress / wait / help |
| `display` | `display` | 关键字：block / inline-block / flex / inline-flex / grid / table / none |
| `flex-basis` | `flex-basis` | 引用 dimension |
| `flex-direction` | `flex-direction` | 关键字：row / column |
| `flex-grow` | `flex-grow` | 引用 number |
| `flex-shrink` | `flex-shrink` | 引用 number |
| `flex-wrap` | `flex-wrap` | 关键字：nowrap / wrap / wrap-reverse |
| `font-family` | `font-family` | 引用 fontFamily；可用于文本样式 |
| `font-size` | `font-size` | 引用 dimension；可用于文本样式 |
| `font-variant-numeric` | `font-variant-numeric` | 关键字：normal / tabular-nums / proportional-nums / lining-nums / oldstyle-nums；可用于文本样式 |
| `font-weight` | `font-weight` | 引用 fontWeight；可用于文本样式 |
| `foreground` | `color` | 引用 color |
| `gap` | `gap` | 引用 dimension |
| `grid-column` | `grid-column` | 取值：1 / 1 / -1 / 2 / 3 / 4 / auto / span-2 / span-3 |
| `grid-columns` | `grid-template-columns` | 取值：1 / 2 / 3 / 4 / auto |
| `grid-row` | `grid-row` | 取值：1 / 1 / -1 / 2 / 3 / 4 / auto / span-2 / span-3 |
| `height` | `height` | 引用 dimension |
| `hyphens` | `hyphens` | 关键字：none / manual / auto；可用于文本样式 |
| `inset` | `inset` | 引用 dimension |
| `inset-block-end` | `inset-block-end` | 引用 dimension |
| `inset-block-start` | `inset-block-start` | 引用 dimension |
| `inset-inline-end` | `inset-inline-end` | 引用 dimension |
| `inset-inline-start` | `inset-inline-start` | 引用 dimension |
| `justify-content` | `justify-content` | 关键字：flex-start / center / flex-end / space-between / space-around |
| `letter-spacing` | `letter-spacing` | 引用 dimension；可用于文本样式 |
| `line-clamp` | `-webkit-line-clamp` | 关键字：1 / 2 / 3 / 4 |
| `line-height` | `line-height` | 引用 number；可用于文本样式 |
| `margin-bottom` | `margin-bottom` | 引用 dimension |
| `margin-top` | `margin-top` | 引用 dimension |
| `margin-x` | `margin-inline` | 引用 dimension |
| `margin-y` | `margin-block` | 引用 dimension |
| `max-height` | `max-height` | 引用 dimension |
| `max-inline-size` | `max-inline-size` | 引用 dimension |
| `max-width` | `max-width` | 引用 dimension |
| `min-height` | `min-height` | 引用 dimension |
| `min-inline-size` | `min-inline-size` | 引用 dimension |
| `min-width` | `min-width` | 引用 dimension |
| `object-fit` | `object-fit` | 关键字：fill / contain / cover / none / scale-down |
| `opacity` | `opacity` | 引用 number |
| `outline-color` | `outline-color` | 引用 color |
| `outline-offset` | `outline-offset` | 引用 dimension |
| `outline-style` | `outline-style` | 关键字：solid / dashed / dotted / double / none |
| `outline-width` | `outline-width` | 引用 dimension |
| `overflow` | `overflow` | 关键字：visible / hidden / auto / scroll |
| `overflow-wrap` | `overflow-wrap` | 关键字：normal / anywhere / break-word |
| `overflow-x` | `overflow-x` | 关键字：visible / hidden / auto / scroll / clip |
| `overflow-y` | `overflow-y` | 关键字：visible / hidden / auto / scroll / clip |
| `padding-x` | `padding-inline` | 引用 dimension |
| `padding-y` | `padding-block` | 引用 dimension |
| `place-content` | `place-content` | 关键字：start / center / end / space-between / space-around / space-evenly / stretch |
| `place-items` | `place-items` | 关键字：start / center / end / stretch / baseline |
| `position` | `position` | 关键字：static / relative / absolute / fixed / sticky |
| `radius` | `border-radius` | 引用 dimension |
| `resize` | `resize` | 关键字：none / both / horizontal / vertical |
| `shadow` | `box-shadow` | 引用 shadow |
| `text-align` | `text-align` | 关键字：left / center / right |
| `text-decoration` | `text-decoration` | 关键字：none / underline / line-through；可用于文本样式 |
| `text-decoration-color` | `text-decoration-color` | 引用 color；可用于文本样式 |
| `text-decoration-thickness` | `text-decoration-thickness` | 引用 dimension；可用于文本样式 |
| `text-overflow` | `text-overflow` | 关键字：clip / ellipsis |
| `text-transform` | `text-transform` | 关键字：none / uppercase / lowercase / capitalize；可用于文本样式 |
| `text-wrap` | `text-wrap` | 关键字：wrap / nowrap / balance / pretty |
| `transform` | `transform` | 取值：-translate-x-full / none / scale-100 / scale-95 / translate-x-0 / translate-x-full / translate-y-0 / translate-y-full |
| `transition-duration` | `transition-duration` | 引用 duration |
| `transition-property` | `transition-property` | 关键字：all / none / color / background-color / border-color / opacity / transform / box-shadow |
| `transition-timing-function` | `transition-timing-function` | 引用 cubicBezier |
| `user-select` | `user-select` | 关键字：none / text / all / auto |
| `vertical-align` | `vertical-align` | 关键字：baseline / top / middle / bottom / text-top / text-bottom |
| `white-space` | `white-space` | 关键字：normal / nowrap / pre / pre-wrap / pre-line / break-spaces |
| `width` | `width` | 引用 dimension |
| `z-index` | `z-index` | 引用 number |

## 6. 组件配方

| group | widget | 交互 | variants | sizes | required states | parts |
|---|---|---|---|---|---|---|
| `display` | `accordion` | false | default, separated |  |  |  |
| `feedback` | `alert` | false | default, error, forbidden, info, success, warning |  |  |  |
| `navigation` | `anchor` | false | default, horizontal |  |  | item |
| `display` | `avatar` | false | default | lg, md, sm |  | image |
| `navigation` | `back_top` | true | circle, default |  |  |  |
| `display` | `badge` | false | accent, danger, default, info, primary, secondary, success, warning |  |  |  |
| `navigation` | `breadcrumb` | false | default |  |  | item |
| `action` | `button` | true | accent, block, danger, default, ghost, icon, link, primary, secondary, support | lg, md, sm, xl | hover, active, focus-visible, disabled, loading |  |
| `action` | `button_group` | false | attached, default, segmented |  |  |  |
| `display` | `carousel` | false | default, fade |  |  |  |
| `display` | `chart` | false | area, bar, default, line, pie | fill, lg, md, screen, sm |  |  |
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
| `navigation` | `menu` | true | default, horizontal |  | hover, focus-visible, selected | item, submenu |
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

### 6.1 组件内部部件

| widget | part | selector |
|---|---|---|
| `anchor` | `item` | `a` |
| `avatar` | `image` | `img` |
| `breadcrumb` | `item` | `li` |
| `command_palette` | `input` | `input` |
| `command_palette` | `item` | `button` |
| `date_picker` | `day` | `[role=gridcell] button` |
| `dialog` | `footer` | `footer` |
| `dialog` | `header` | `header` |
| `dropdown_menu` | `item` | `[role=menuitem]` |
| `menu` | `item` | `[role=menuitem]` |
| `menu` | `submenu` | `[role=group] [role=menuitem]` |
| `pagination` | `item` | `a, button` |
| `steps` | `item` | `li` |
| `table` | `cell` | `th, td` |
| `table` | `header` | `thead th` |
| `table` | `row` | `tbody tr` |
| `tabs` | `trigger` | `[role=tab]` |

## 7. 输入控件映射

| `ui.fields[].widget` | control |
|---|---|
| `autocomplete` | `commons.controls.combobox` |
| `cascader` | `commons.controls.select` |
| `checkbox` | `commons.controls.checkbox` |
| `checkbox-group` | `commons.controls.checkbox` |
| `color` | `commons.controls.color` |
| `combobox` | `commons.controls.combobox` |
| `date` | `commons.controls.input` |
| `datetime-local` | `commons.controls.input` |
| `email` | `commons.controls.input` |
| `hidden` | `none` |
| `integer` | `commons.controls.input` |
| `number` | `commons.controls.input` |
| `otp` | `commons.controls.otp` |
| `password` | `commons.controls.input` |
| `radio` | `commons.controls.radio` |
| `radio-group` | `commons.controls.radio` |
| `rate` | `commons.controls.rate` |
| `search` | `commons.controls.input` |
| `select` | `commons.controls.select` |
| `slider` | `commons.controls.slider` |
| `string` | `commons.controls.input` |
| `tel` | `commons.controls.input` |
| `text` | `commons.controls.input` |
| `textarea` | `commons.controls.textarea` |
| `time` | `commons.controls.input` |
| `transfer` | `commons.controls.transfer` |
| `tree-select` | `commons.controls.select` |
| `upload` | `commons.controls.upload` |
| `url` | `commons.controls.input` |

## 8. 字段渲染

| `ui.fields[].render` | 属性 |
|---|---|
| `badge` | align-items=center; background={semantics.color.surface.subtle}; display=inline-flex; font-size={semantics.font.size.xs}; font-weight={semantics.font.weight.medium}; foreground={semantics.color.text.default}; padding-x={semantics.space.2}; padding-y={semantics.space.1}; radius={semantics.radius.badge} |
| `boolean` | align-items=center; display=inline-flex; font-size={semantics.font.size.sm}; foreground={semantics.color.text.default}; gap={semantics.space.1} |
| `code` | background={semantics.color.surface.subtle}; display=inline-block; font-family={semantics.font.family.mono}; font-size={semantics.font.size.sm}; foreground={semantics.color.text.default}; padding-x={semantics.space.1}; padding-y={semantics.space.0}; radius={semantics.radius.xs}; user-select=all |
| `date` | font-size={semantics.font.size.xs}; foreground={semantics.color.text.muted} |
| `heading` | font-size={semantics.font.size.xl}; font-weight={semantics.font.weight.semibold}; foreground={semantics.color.text.default}; line-height={semantics.font.leading.snug} |
| `image` | display=inline-block; height={semantics.size.avatar.lg}; object-fit=cover; overflow=hidden; radius={semantics.radius.md}; width={semantics.size.avatar.lg} |
| `link` | cursor=pointer; font-size={semantics.font.size.sm}; foreground={semantics.color.text.link}; text-decoration=underline |
| `relative_time` | font-size={semantics.font.size.xs}; foreground={semantics.color.text.muted} |
| `text` | font-size={semantics.font.size.sm}; foreground={semantics.color.text.default} |

## 9. 文本样式

| 名称 | 属性 |
|---|---|
| `body` | font-family={semantics.font.family.sans}; font-size={semantics.font.size.base}; font-weight={semantics.font.weight.regular}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.normal} |
| `body-sm` | font-size={semantics.font.size.sm}; font-weight={semantics.font.weight.regular}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.normal} |
| `button` | font-size={semantics.font.size.sm}; font-weight={semantics.font.weight.medium}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.snug} |
| `caption` | font-size={semantics.font.size.xs}; font-weight={semantics.font.weight.regular}; letter-spacing={semantics.font.tracking.wide}; line-height={semantics.font.leading.normal} |
| `code` | font-family={semantics.font.family.mono}; font-size={semantics.font.size.sm}; font-weight={semantics.font.weight.regular}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.normal} |
| `display` | font-size={semantics.font.size.4xl}; font-weight={semantics.font.weight.bold}; letter-spacing={semantics.font.tracking.tight}; line-height={semantics.font.leading.tight} |
| `heading-1` | font-size={semantics.font.size.3xl}; font-weight={semantics.font.weight.semibold}; letter-spacing={semantics.font.tracking.tight}; line-height={semantics.font.leading.tight} |
| `heading-2` | font-size={semantics.font.size.2xl}; font-weight={semantics.font.weight.semibold}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.snug} |
| `heading-3` | font-size={semantics.font.size.xl}; font-weight={semantics.font.weight.semibold}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.snug} |
| `label` | font-size={semantics.font.size.sm}; font-weight={semantics.font.weight.medium}; letter-spacing={semantics.font.tracking.normal}; line-height={semantics.font.leading.snug} |

## 10. 无障碍

- 目标尺寸：`{semantics.size.target.min}`
- 焦点：可见=true，ring=`{semantics.color.focus.ring}`，width=`{semantics.focus.width}`，offset=`{semantics.focus.offset}`
- 动效：respect_reduced_motion=true，reduced_duration=`{semantics.motion.duration.instant}`


## 11. 参考来源

- W3C DTCG: $type / $value / alias 语法
- GitHub Primer: 语义色层、焦点环、组件状态覆盖率
- Material Design 3: 角色化颜色、状态层、动效降级
- Apple Human Interface Guidelines: 目标尺寸、可读性、深色模式
- Ant Design: seed / map / alias 分层与组件级变量
- shadcn/ui + Tailwind CSS v4: CSS 变量驱动的组件配方

