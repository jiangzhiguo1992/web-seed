# ADR 0006：样式契约——primitives、semantics、brands、组件配方与可计算的无障碍闸门

- 状态：已采纳
- 日期：2026-11-27（2026-11-30 修订）
- 关联：`contracts/_meta/_styles.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`apps/web/packages/design-system`、`docs/playbooks/design-styles.md`

## 背景

旧的样式文件只有少量颜色和圆角，`enforcement` 是 `review-only`。它无法回答五个问题：

1. 页面里哪些视觉属性必须来自契约，哪些可以自由发挥？
2. 暗色、高对比度、品牌配色组合后，语义色是否仍然正确？
3. 按钮的 hover / active / focus-visible / disabled / loading 是否被统一定义？
4. 对比度、焦点可见性、点击目标尺寸能否在 CI 里被证明？
5. AI 新增一个配方属性时，能否只读契约就知道完整取值域，而不是猜 checker 的白名单？

## 决策 1：样式词汇放在 `_meta`，与 widget 注册表同级

`contracts/_meta/_styles.yaml` 是样式的唯一真相源，和 `_widgets.yaml` 一样属于元层词汇表，不登记 `contracts/index.yaml`，不按页面拆成业务实例。

理由：

- 页面契约引用 widget，而不是复制 widget 定义；同理，页面引用 variant，而不是复制样式。
- 样式是跨页面的全局词汇，按页面拆文件会产生大量重复和漂移。
- `_meta` 已经承载“所有页面共享的词汇”，不需要再引入一层 `platform.design.styles` 实例。

## 决策 2：primitives / semantics / brands 三层，品牌与明暗正交

```text
[定义期：字面量 → 公共角色]
  primitives.color.* ─┬─→ semantics.color.*（固定角色）
  brands.<name>.*  ───┤
  primitives.<scale>.*└─→ semantics.<scale>.*

[解析期：角色 + 上下文 → 每个主题 × 品牌的最终值]
  semantics.color.*（固定角色基线）
    + themes.<name>.semantics_overrides（非默认主题的固定角色覆盖）
    + themes.<name>.brand_stops（品牌虚拟档位）
    + data-brand（品牌 ramp）
    → [data-theme][data-brand] 的最终语义值

[消费期：只读公共层]
  semantics.* → widgets / commons / a11y → 生成物 / 外部实现
```

`themes` 不是值层：它不定义新的语义名，只覆盖固定 `semantics.color.*` 并选择品牌档位；因此依赖图里没有“themes → semantics”的定义箭头，也没有 `{themes.*}` 引用。

- `primitives.*`：内部技术值与基础尺度，只存字面量；色值只允许出现在 `primitives.color.*` 和 `brands.*`。只允许 `semantics` 引用。
- `brands.<name>`：每个品牌提供 `primary` / `secondary` / `accent` 三组 50-950 全档位，`on` 不手写，由 `solid` / `hover` / `active` 的对比度自动选择黑/白。只允许 `semantics` 引用，写法固定为 `brand.<槽位>.<虚拟档位>`，与具体品牌名无关。
- `semantics.*`：唯一公共值层。基础尺度组是 `primitives` 同名尺度的公共别名；`semantics.color.*` 同时容纳固定角色与品牌角色。
- `semantics.color.*`：固定角色（`surface` / `text` / `border` / `action.secondary` / `action.danger` / `action.disabled` / `feedback` / `focus.ring-offset` / `overlay` / `skeleton` / `chart.4-8`）引用 `primitives.color.*`；品牌角色（`action.primary|support|accent|ghost` / `text.link` / `border.focus` / `focus.ring` / `surface.selected` / `selection.*` / `badge.*` / `chart.1-3`）引用 `brand.*`。
- `themes` 是解析上下文，不是独立值层：它依赖 `primitives.color.*`（固定语义色覆盖值）与 `brands` 的 ramp 档位（`brand_stops`），不被任何 `{path}` 引用，由运行时 `data-theme` 选择；`themes.default` 是固定语义色基线。
- `themes.<name>.semantics_overrides`：非默认主题只覆盖固定 `semantics.color.*`，是解析期覆盖表，不是第二套语义定义。默认主题持有固定语义色基线，不写覆盖。品牌角色不写覆盖。
- `themes.<name>.brand_stops`：品牌虚拟档位（`soft` / `soft_fg` / `solid` / `hover` / `active` / `border` / `focus`）。`on` / `on-hover` / `on-active` 分别对当前 `solid` / `hover` / `active` 选择黑白中对比度更高者。
- `vocabularies.*`：配方属性、CSS 落点、封闭关键字/取值、状态选择器的唯一声明。checker 与生成器只接受这里声明的键；新增属性必须同时声明取值域。
- `widgets.*` / `commons.*` / `a11y.*`：组件配方与无障碍闸门。值只能引用 `semantics.*` 或 `vocabularies` 声明的关键字；不得引用 `primitives.*`、`brands.*` 或 `themes.*`。
- `widgets.*.responsive.*`：按 `semantics.breakpoint.*` 的 min-width 覆盖基础属性；目前只允许在 widget 配方层使用。
- `_widgets.yaml` 的 `props.size` 必须与配方 `sizes` 的键集合完全一致，避免尺寸成为不可选或悬空的实现细节。

### 品牌角色与固定角色

| 角色 | 来源 | 是否随品牌变化 |
|---|---|---|
| `semantics.color.action.primary|support|accent|ghost.*` | `brand.primary` / `secondary` / `accent` | 是 |
| `semantics.color.text.link` / `border.focus` / `focus.ring` | `brand.primary` | 是 |
| `semantics.color.surface.selected` / `selection.*` | `brand.secondary` | 是 |
| `semantics.color.badge.primary|secondary|accent` | 品牌三色 | 是 |
| `semantics.color.chart.1-3` | 品牌三色 | 是 |
| `semantics.color.surface.*` / `text.*` / `border.*` | `primitives.color.neutral` | 否 |
| `semantics.color.feedback.success/warning/danger/info` | `primitives.color.green/amber/red/sky` | 否 |
| `semantics.color.action.secondary` / `action.danger` | `primitives.color.neutral/red` | 否 |
| `semantics.color.chart.4-8` | `primitives.color.chart` | 否 |

品牌辅色（secondary）不等于次要按钮（secondary button）。次要按钮保持中性，避免“取消/返回”被染成品牌色；品牌辅色通过 `button--support` 显式使用。品牌点缀色通过 `button--accent` 与 `badge--accent` 使用。

**否决**：保留独立的 `brand_roles` 层。品牌角色仍然是语义角色；拆层会让 recipe 同时消费两套命名，并让主题覆盖与角色覆盖规则出现第二套例外。品牌角色统一收进 `semantics.color.*`，由 `brand_stops` 承担主题换档。

**否决**：继续扩展 `design-system.json` 并只靠 stylelint。stylelint 只能禁止裸色值，无法表达语义层、品牌方案、主题覆盖、组件状态覆盖率和对比度。

**否决**：允许 recipe 直接写原始值。这样暗色主题必须复制整套 recipe，必然漂移。

**否决**：换品牌时重写 `primitives.color`。背景、警告、危险等状态语义会跟着品牌漂移。

## 决策 3：视觉约束必须是可计算的

`contract-check` 新增以下硬闸门：

| 闸门 | 规则 |
|---|---|
| 基础值形状 | 路径语法、`$type` 继承、按类型校验值（color / dimension / duration / cubicBezier / fontWeight / fontFamily / shadow / strokeStyle / ratio） |
| 语义层 | `semantics` 只能引用 `primitives.*` 或 `brand.*`；固定颜色引用 `primitives.color.*`，品牌颜色引用 `brand.*`，非颜色组引用同名 `primitives.<组>.*`；非默认主题完整覆盖固定颜色角色 |
| 品牌配色 | `brands.default` 存在；每个品牌提供 primary/secondary/accent 三组 50-950 全档位；`on` 不存储，由对比度自动计算；`brand.*` 只允许被 `semantics` 引用 |
| 品牌角色 | `semantics.color.*` 的品牌角色只能引用 `brand.<槽位>.<虚拟档位>`；`on` / `on-hover` / `on-active` 与对应 solid / hover / active 的对比度 ≥ 4.5 |
| 别名完整性 | 每个非颜色 primitive 必须在 `semantics` 中有同名、同类型、直接指向它的别名；`primitives.color.*` 是内部色板，不做 1:1，只通过语义颜色角色暴露 |
| 主题档位 | themes 依赖 `primitives.color.*`（覆盖值）与 `brands` 的 ramp 档位（`brand_stops`）；每个主题声明完整 `brand_stops`，档位必须存在于每个品牌 |
| 属性词汇 | 每个属性有单个合法 `css` 属性名；`keywords`/`values` 不得同时出现且不得包含 `; { } @` 或换行；状态 selector 是含 `{base}` 的简单选择器列表，`{base}` 之外不得出现 `{} ; @`；默认必需状态已声明 |
| 响应式 | `responsive.<breakpoint>` 必须命中 `semantics.breakpoint.*`；属性走与基础配方相同的取值校验 |
| 尺寸 | 配方 `sizes` 与 `_widgets.yaml` 的 `props.size.enum` 必须一一对应 |
| 引用 | 全部可解析、无环；semantics 叶子只能是引用；widgets/commons/a11y 只能引用 `semantics.*` 或 vocabularies 声明的关键字 |
| 层级 | `primitives`/`brands` 只能被 `semantics` 引用；recipe 与 a11y 只能引用 `semantics.*`；外部实现只允许 semantics 变量与 recipe 类 |
| 主题 | `default` 存在；每个主题有 `color_scheme=light|dark`；每个覆盖键必须是固定语义颜色角色，品牌角色不得覆盖 |
| 对比度 | 正文 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG 2.2 AA）；按每个主题 × 品牌组合重算 |
| 无障碍 | 目标尺寸 ≥ 24px；焦点可见；`prefers-reduced-motion` 时动效为 0ms |
| 覆盖率 | 每个 widget 有 recipe 且 variant 完全一致；每个输入控件枚举有 control 或 `none`；每个 `render` 枚举有 `commons.renders.*` |
| 部件 | `widgets.*.parts` 必须有 selector；selector 不允许逃逸成全局选择器；part 状态参与 required_states 覆盖 |
| 状态覆盖 | interactive recipe 必须覆盖声明的 `required_states`；共享 focus / disabled / loading 可替代逐 variant 声明 |
| 实现层 | `apps/web` 的 Vue/TS/CSS 禁止裸色值、任意 Tailwind 值与 `--primitive-*` / `--brand-*` 内部变量；`theme.css` 的 `@theme` 只声明 semantics，内部值在 `:root`；`make lint-web-styles` 扫描 |

**否决**：把像素坐标、任意 CSS 属性、页面级样式写进契约。它们不可验证，属于实现细节；ADR 0002 的“假精度”判断仍然成立。

**否决**：只生成一份 CSS 而不校验。没有 checker 的生成物只是另一份手写文件。

## 复核记录

- `parts` 保留：Table 的表头/单元格/行、Pagination 的页码项、Dialog 的头尾都在真实组件中消费；删掉会把状态样式重新散落到组件 CSS。
- `commons.renders.*` 保留：9 个键与 `feature.pages.ui.fields[].render` 枚举一一对应，删除会破坏覆盖率对账。
- 对比度按主题 × 品牌全量计算；文档展示每个主题的最低值，checker 不允许用平均值掩盖单点失败。
- `chart.1-3` 跟随品牌，`chart.4-8` 使用固定 `primitives.color.chart.*`；状态色不再兼任图表系列色。
- 品牌扩展没有增加未使用的色相。真正需要扩展的是品牌派生角色：`button--support` / `button--accent`、三种徽标、chart 1-3。
- 精简掉的是**无引用的组件级/一次性值**：保留完整色板、字号、间距、圆角、阴影、断点与 z-index 等基础尺度。
- Table 保持只读；行选择交给独立的 `DataGrid`（`role="grid"` + checkbox 列 + `aria-selected`）。
- Dialog 的关闭按钮移到 DOM 首位，Tab 顺序变为“关闭 → 内容 → 操作”。

## 决策 4：生成物与消费方式

`make gen-styles` 从 `_styles.yaml` 生成：

| 产物 | 用途 |
|---|---|
| `apps/web/packages/design-system/theme.css` | Tailwind v4 `@theme` 变量（`--primitive-*` 原始值 + `--color-*` 语义/品牌角色）、`--brand-*` 色阶与 `on` 变量、`[data-brand]` 品牌块、`[data-theme]` 主题块（含 `color-scheme`）、`ui-*` 组件/部件类、`ui-text-*` / `ui-render-*` |
| `apps/web/packages/design-system/design-system.json` | 工具/第三方框架消费的 `semantics`、`widgets`、`commons`、主题 `brand_stops`、品牌 ramp、`semantics_overrides`、`brand_stops` 与字段映射；消费端按 `$meta.resolution` 解析，不再预展开每个主题×品牌的完整取值。`$meta.reference_layers` 声明 public/internal/context，`primitives`/`brands` 收进 `$internal` 仅作为内部输入保留，不是消费层 |
| `docs/contracts/generated/styles.md` | 人读样式指南：基础值、品牌配色、语义与品牌角色、对比度最低值、属性词汇、配方覆盖 |
| `docs/contracts/generated/style-preview.html` | 由契约生成的组件画廊与页面原型，单文件可打开；带主题与品牌切换 |

运行时接口是硬约定：主题切换写 `data-theme`，品牌切换写 `data-brand`；默认值来自 `themes.default` / `brands.default`。

`gen-styles-check` 加入 `make gen-check-core`，生成物过期即 CI 失败。

## 决策 5：Vue 3 的 UI 框架选择

样式契约要求“视觉值由我们拥有”。因此优先选择**无样式 / CSS 变量优先**的组件层：

- **已采用**：`shadcn-vue` 的源码分发模式 + `Reka UI` 无头原语 + Tailwind v4。`apps/web/packages/ui-kit` 已有 `Button` / `Dialog` / `Table` / `DataGrid` / `Select` / `Tabs` / `Toast`；`components.json` 放在该包根目录，行为与焦点管理由 Reka UI 提供，视觉来自 `ui-*` recipe 类或 CSS 变量。`shadcn-vue` 是 CLI/源码模板，不是运行时依赖；后续用 `pnpm dlx shadcn-vue@latest add ... -c apps/web/packages/ui-kit` 生成组件时，把 shadcn 的 CSS 变量替换为我们的 `--color-*`，不要保留两套主题系统。
- **备选**：`PrimeVue 4`（设计 presets + unstyled 模式）。组件面最全，但必须把它的 preset 映射到我们的 `--color-*` / `--radius-*`，否则会出现两套样式变量。
- **不推荐作为主视觉层**：Element Plus、Ant Design Vue、Vuetify、Quasar、Naive UI。它们各自携带完整的视觉语言与内部变量，映射成本高，且容易绕过契约。
- **无头原语**：`Reka UI`（Radix Vue 的继任者）、`Ark UI Vue`、`Headless UI Vue`。只提供行为与可访问性，不提供视觉，适合作为 recipe 的运行时骨架。

**否决**：让某个 UI 框架的样式系统成为唯一真相源。那会把项目视觉锁死在框架升级节奏上，并让契约变成框架配置的转述。

## 后果

- 改颜色 / 圆角 / 动效必须先改契约，再生成；不能直接在页面里写样式。
- 新增 widget variant 必须同时补 recipe，否则 `contract-check` 失败。
- 新增配方属性必须先写 `vocabularies.properties`，否则 checker 直接拒绝；生成器不再维护第二份属性白名单。
- 新增品牌必须补 primary/secondary/accent 三组 50-950 档位；`on` 由对比度自动计算，并自动进入所有主题的对比度校验。
- 亮色 / 暗色 / 高对比度与所有品牌的组合是 CI 可证明的，不依赖人工目测。
- 代价：一次性视觉调整需要多一步生成；页面作者的可自由发挥空间被压缩到 layout 与 variant 选择。这是有意的。
- 尚未覆盖：字体文件加载策略、图标集、响应式断点的配方级策略、阴影的性能降级。它们不属于当前契约的可验证范围，出现真实需求时再扩展。
