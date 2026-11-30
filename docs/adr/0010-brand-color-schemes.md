# ADR 0010：品牌配色——primary/secondary/accent 与固定色分离

- 状态：已采纳（已实施）
- 日期：2026-11-30
- 关联：`contracts/_meta/_styles.yaml`、`docs/adr/0006-style-contract.md`、`apps/web/packages/design-system`

## 背景

旧的 `accents` 只有一组 50-950 色阶，暴露出四个问题：

1. 名字不准确：一个方案不只是“强调色”，它包含主色、辅色、点缀色。
2. 结构太单薄：每个方案只有一组 ramp，无法表达 primary / secondary / accent。
3. 文本色与明暗主题耦合：同一组 ramp 在亮色用 600、暗色用 400；写死的 `on` 色无法同时满足两种亮度。
4. 色板边界混乱：`violet/cyan/pink/gray` 与状态色 `sky` 同级；图表系列又复用状态色。

## 决策

### 1. `primitives.color` 固定，新增 `color.chart`

`primitives.color` 是固定色板：`neutral`、`green`、`amber`、`red`、`sky`、`chart`、`transparent`、`scrim`。品牌切换不重写 `primitives.color`，否则背景、警告、危险等语义会跟着品牌漂移。

`primitives.color.chart` 是数据可视化专用色，与状态色分离；`semantics.color.chart.4-8` 只消费这一组。

### 2. `accents` 重命名为 `brands`

```yaml
brands:
  default: blue
  blue:
    primary:   { "on": auto, "50": ..., "950": ... }
    secondary: { "on": auto, "50": ..., "950": ... }
    accent:    { "on": auto, "50": ..., "950": ... }
```

- 每个品牌必须提供 `primary` / `secondary` / `accent` 三组 50-950 全档位。
- `on` / `on-hover` / `on-active` 不手写；始终在黑白中选择与对应 `solid` / `hover` / `active` 档位对比度更高者。
- 运行时属性是 `data-brand`。

### 3. 主题声明 `brand_stops`

```yaml
themes:
  light:
    color_scheme: light
    brand_stops: { soft: "50", soft_fg: "800", solid: "600", hover: "700", active: "800", border: "600", focus: "700" }
  dark:
    color_scheme: dark
    brand_stops: { soft: "950", soft_fg: "400", solid: "400", hover: "300", active: "200", border: "400", focus: "400" }
```

颜色角色引用虚拟档位：

```yaml
color.action.primary.bg: "{brand.primary.solid}"
color.action.primary.fg: "{brand.primary.on}"
color.surface.selected: "{brand.secondary.soft}"
color.badge.accent.fg: "{brand.accent.soft_fg}"
```

品牌只负责 ramp；`on` 是派生角色，主题是解析上下文（不是值层），负责“这个明暗模式用哪一档”。

### 4. 品牌角色收进 semantics

`semantics` 是唯一公共值层；品牌角色不再单独分层，而是与固定角色同住 `semantics.color.*`。

| 角色 | 来源 | 是否随品牌变化 |
|---|---|---|
| `semantics.color.action.primary.*` / `action.support.*` / `action.accent.*` / `action.ghost.*` | 品牌三色 | 是 |
| `semantics.color.surface.selected` / `selection.*` | `brand.secondary` | 是 |
| `semantics.color.badge.accent.*` | `brand.accent` | 是 |
| `semantics.color.chart.1-3` | `brand.primary` / `secondary` / `accent` | 是 |
| `semantics.color.surface.*` / `text.*` / `border.*` | `primitives.color.neutral` | 否 |
| `semantics.color.feedback.success/warning/danger/info` | `primitives.color.green/amber/red/sky` | 否 |
| `semantics.color.action.danger` | `primitives.color.red` | 否 |
| `semantics.color.action.secondary` | `primitives.color.neutral` | 否 |
| `semantics.color.chart.4-8` | `primitives.color.chart` | 否 |

品牌辅色（secondary）不等于次要按钮（secondary button）。次要按钮保持中性，避免“取消/返回”被染成品牌色；品牌辅色通过 `button--support` 显式使用，点缀色通过 `button--accent` / `badge--accent` 使用。

### 5. 扩展的是品牌角色，不是未使用的色相

`primary` / `secondary` / `accent` 各是 11 档 ramp，不是单个颜色；`on` / `on-hover` / `on-active` 是派生角色，分别对应当前状态的 solid / hover / active 背景。

收进 `semantics.color` 的品牌角色：

- `action.primary` / `action.support` / `action.accent` / `action.ghost`
- `text.link` / `border.focus` / `focus.ring`
- `surface.selected` / `selection.*`
- `badge.primary` / `badge.secondary` / `badge.accent`
- `chart.1-3`

`neutral`、`success`、`warning`、`danger`、`info`、`surface`、`text`、`border` 属于 `semantics`，固定从 `primitives.color` 取值，不随品牌变化。把它们加进 `brands` 会让状态语义随品牌漂移，因此不扩展为品牌色相。

### 6. 校验与生成

- 每个品牌三组 50-950 全档位；`on` 不存储，由对比度计算。
- 每个主题声明完整 `brand_stops`；档位必须存在于每个品牌。
- `on` 与当前主题 `solid` 的对比度必须 ≥ 4.5；所有主题×品牌的全组合都参与对比度闸门。
- `theme.css` 输出 `--brand-<slot>-<stop>`、`--brand-<slot>-on`、虚拟档位 `--brand-<slot>-solid|soft|...`、`[data-brand]` 覆盖块与主题×品牌组合块；`semantics` 品牌角色引用虚拟档位，不预解析成十六进制。
- `design-system.json` 输出 brands、`semantics_overrides`、`brand_stops` 与解析规则；消费端按 `$meta.resolution` 自行解析，不再预展开每个主题×品牌的完整取值。
- 预览提供品牌下拉框。

### 7. 品牌数量评估（2026-11-30）

20 个品牌全量生成的实际成本：`theme.css` gzip 约 15.6KB，`design-system.json` gzip 约 21.4KB。这个量级不值得引入“采用清单”或按需拆包；品牌是设计词汇表的一部分，保留全部 20 个。若派生项目确实需要裁剪，应在 derive 阶段生成子集，而不是在契约里维护第二套采用清单。

## 后果

- 品牌切换只改 `--brand-*`，不改 `--primitive-color-*`。
- 新增品牌必须补齐三组 ramp，否则 `contract-check` 失败；`on` 自动计算。
- 任意取色器仍不在静态契约范围；必须先生成完整 ramp 并重跑对比度闸门。
- 2026-11-30 修订：品牌族扩展到 20 个；亮色主题 `soft_fg` 提升到 800，新增 `focus` 档位（light 700 / dark 400 / 高对比 900 与 300）。焦点环与焦点边框引用 `brand.<slot>.focus`，保证亮色品牌在浅色表面仍达到 3:1。
