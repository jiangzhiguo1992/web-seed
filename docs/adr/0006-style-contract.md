# ADR 0006：样式契约——内部原始值、唯一语义层、字段/组件配方

- 状态：已采纳；组件配方的归属由 ADR 0011 修订（widget recipes 移入 `_widgets.yaml`）
> 状态说明：本 ADR 的 `commons` 分区已由 ADR 0012 移除；字段控件/展示现在位于 `_widgets.yaml` 的 `input`/`display` 分组。
- 日期：2026-11-27（2026-11-30 修订）
- 关联：`contracts/_meta/_styles.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`apps/web/packages/design-system`、`docs/playbooks/design-styles.md`

## 背景

样式文件必须回答五个问题：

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

## 决策 2：primitives 内部、semantics 唯一公共值层、配方只消费 semantics

```text
[内部原始值：primitives；semantics 与内部配方可引用，外部不可]
  primitives.color.*      唯一允许十六进制色值的地方
  primitives.<scale>.*    字号/间距/尺寸/圆角/边框/阴影/动效/断点/层级/透明度/焦点

[唯一公共值层：semantics]
  semantics.color.*       颜色角色：固定角色引用 primitives.color.*，品牌角色引用 brand.*
  semantics.text.*        文本角色：family/size/weight/leading/tracking/measure
  semantics.typography.*  复合排版角色：组合 semantics.text.* 或 primitives.font.*，生成 ui-text-* 类
  semantics.space.*       页面/区块/表单的语义间距
  semantics.radius.*      组件语义圆角
  semantics.control/container/select/switch/...  组件尺寸与层级角色
  semantics.border/focus/motion/opacity/elevation/layer/ratio/...  其余语义角色

[配方层：契约内部，可引用 semantics/primitives/brands]
  commons.controls.*      字段输入控件配方；applies_to 映射 ui.fields[].widget
  commons.renders.*       字段展示配方；映射 ui.fields[].render
  widgets.*               组件配方；与 _widgets.groups 一一对应

[解析上下文]
  themes.*                只覆盖固定 semantics.color.*，并通过 brand_stops 选择品牌档位
```

关键点：

- **`primitives` 是内部原始值层。** 它保存颜色与尺度；`semantics` 与契约内部配方（`commons` / `widgets` / `a11y`）可以引用，外部实现不得直接引用。外部实现只消费 `semantics` 变量与 `ui-*` 类。
- **没有单独的 `scales` 层。** 曾评估把非颜色尺度拆成 public `scales`，但它会让“对外只有 semantics/widgets”的边界多出第三个公开值层；因此否决。尺度与颜色同住 `primitives`，由“只有契约内部层能引用”这一条规则隔离。
- **`semantics` 只放语义角色，不镜像原始尺度。** 旧设计的 `semantics.font.size.xs → primitives.font.size.xs` 只是把同一个尺度换位置；现在文本用 `semantics.text.size.caption/control/body/...`，组件用 `semantics.control.height.*`、`semantics.layer.*`、`semantics.elevation.*` 这类真实角色。
- **`commons` 是字段级配方区，不是文本容器。** `commons.controls` / `commons.renders` 是字段控件与字段展示配方；文本排版角色在 `semantics.typography`。`commons` 与 `widgets` 同级，都是“长什么样”的配方，不是值层。
- **`widgets` 不合并进 `semantics`，也不删除。** 组件配方是状态 × 变体的组合契约；删除后 `required_states`、variant 对账、part 状态覆盖率都无处落地，实现会重新散落。`_widgets.yaml` 是结构注册表，`_styles.widgets` 是视觉配方。
- **`themes` 不是值层。** 它不定义新的语义名，只覆盖固定 `semantics.color.*` 并选择品牌档位；没有 `{themes.*}` 引用。

层级规则：

| 区域 | 可以引用 | 不得引用 |
|---|---|---|
| `primitives` | 字面量 | 任何层 |
| `semantics` | `primitives.*`、`semantics.text.*`、`brand.*`（仅 color） | `themes.*`、配方 |
| `commons` / `widgets` / `a11y` | `semantics.*`、`primitives.*`、`brands.*`、`vocabularies` 关键字 | `themes.*`；外部实现不得消费契约内部层 |
| 外部实现 | `semantics` 变量、`ui-*` 类 | `--primitive-*`、`--brand-*`、`--theme-*` |

### 品牌角色与固定角色

| 角色 | 来源 | 是否随品牌变化 |
|---|---|---|
| `semantics.color.action.primary` / `support` / `accent` / `ghost` | `brand.primary` / `secondary` / `accent` | 是 |
| `semantics.color.text.link` / `semantics.color.border.focus` / `semantics.color.focus.ring` | `brand.primary` | 是 |
| `semantics.color.surface.selected` / `selection.*` | `brand.secondary` | 是 |
| `semantics.color.badge.primary` / `secondary` / `accent` | 品牌三色 | 是 |
| `semantics.color.chart.1-3` | 品牌三色 | 是 |
| `semantics.color.surface.*` / `semantics.color.text.*` / `semantics.color.border.*` | `primitives.color.neutral` | 否 |
| `semantics.color.feedback.success` / `warning` / `danger` / `info` | `primitives.color.green` / `amber` / `red` / `sky` | 否 |
| `semantics.color.action.secondary` / `action.danger` | `primitives.color.neutral/red` | 否 |
| `semantics.color.chart.4-8` | `primitives.color.chart` | 否 |

品牌辅色（secondary）不等于次要按钮（secondary button）。次要按钮保持中性，避免“取消/返回”被染成品牌色；品牌辅色通过 `button--support` 显式使用。品牌点缀色通过 `button--accent` 与 `badge--accent` 使用。

**否决**：保留 `semantics` 内的 1:1 尺度别名。它不增加语义，只增加一层需要同步维护的镜像；checker 还必须强制每个 primitive 都有同名别名。

**否决**：单独拆出 public `scales` 层。它会多出一个对外值层，违背“外部只消费 semantics/widgets/commons”的边界。

**保留**：契约内部配方可以引用 `primitives`/`brands`；它们是内部实现层，不是外部消费面。`themes` 只做解析上下文，不参与路径引用。外部实现仍只能引用 `semantics` 与 `ui-*`，边界由 `make lint-web-styles` 保证。

**否决**：把 `widgets` 合并进 `semantics` 或删除 `widgets` 配方。`widgets` 是状态 × 变体的组件契约；删除后 `required_states`、variant 对账、part 状态覆盖率都无处落地。

**否决**：允许 recipe 直接写原始值。这样暗色主题必须复制整套 recipe，必然漂移。

## 决策 3：视觉约束必须是可计算的

`contract-check` 新增以下硬闸门：

| 闸门 | 规则 |
|---|---|
| 值层形状 | `primitives` 的路径语法、`$type` 继承、按类型校验值（color / dimension / duration / cubicBezier / fontWeight / fontFamily / shadow / strokeStyle / ratio）；叶子只能是字面量 |
| 语义层 | `semantics.color.*` 只能引用 `primitives.color.*` 或 `brand.*`；`semantics.typography.*` 引用 `semantics.text.*` 或 `primitives.font.*`；其余角色只能引用对应的 `primitives.*` |
| 配方层 | `commons` / `widgets` / `a11y` 是契约内部层，可以引用 `semantics.*`、`primitives.*`、`brands.*` 或 `vocabularies` 关键字；`themes` 不得作为路径引用；外部实现（`apps/web`）只能引用 `semantics` 变量与 `ui-*` 类 |
| 品牌配色 | `brands.default` 存在；每个品牌提供 primary/secondary/accent 三组 50-950 全档位；`on` 不存储，由对比度自动计算；`brand.*` 允许被 `semantics` 与契约内部配方引用；外部实现不得引用 |
| 主题档位 | themes 依赖 `primitives.color.*`（覆盖值）与 `brands` 的 ramp 档位（`brand_stops`）；每个主题声明完整 `brand_stops`，档位必须存在于每个品牌 |
| 属性词汇 | 每个属性有单个合法 `css` 属性名；`keywords`/`values` 不得同时出现且不得包含 `; { } @` 或换行；状态 selector 是含 `{base}` 的简单选择器列表；默认必需状态已声明 |
| 响应式 | `responsive.<breakpoint>` 必须命中 `semantics.breakpoint.*`（由 `primitives.breakpoint.*` 充当角色） |
| 尺寸 | 配方 `sizes` 是尺寸唯一来源（ADR 0011 后从 `props.size.enum` 对账改为 recipe 自身） |
| 引用 | 全部可解析、无环；`primitives` 叶子只能是字面量；`semantics` 角色叶子只能是引用；配方层级边界见上表 |
| 主题 | `default` 存在；每个主题有 `color_scheme=light|dark`；每个覆盖键必须是固定语义颜色角色，品牌角色不得覆盖 |
| 对比度 | 正文 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG 2.2 AA）；按每个主题 × 品牌组合重算 |
| 无障碍 | 目标尺寸 ≥ 24px；焦点可见；`prefers-reduced-motion` 时动效为 0ms |
| 覆盖率 | 每个 widget 有 recipe 且 variant 完全一致；每个输入控件枚举有 control 或 `none`；每个 `render` 枚举有 `commons.renders.*` |
| 部件 | `widgets.*.parts` 必须有 selector；selector 不允许逃逸成全局选择器；part 状态参与 required_states 覆盖 |
| 状态覆盖 | interactive recipe 必须覆盖声明的 `required_states`；共享 focus / disabled / loading 可替代逐 variant 声明 |
| 实现层 | `apps/web` 源码禁止裸色值、任意 Tailwind 值与 `--primitive-*` / `--brand-*`；`theme.css` 的 `@theme` 只声明 semantics，内部值在 `:root`；`make lint-web-styles` 扫描 |

**否决**：把像素坐标、任意 CSS 属性、页面级样式写进契约。它们不可验证，属于实现细节；ADR 0002 的“假精度”判断仍然成立。

**否决**：只生成一份 CSS 而不校验。没有 checker 的生成物只是另一份手写文件。

## 决策 4：生成物与消费方式

`make gen-styles` 从 `_styles.yaml` 生成：

| 产物 | 用途 |
|---|---|
| `apps/web/packages/design-system/theme.css` | Tailwind v4 `@theme` 变量（`--primitive-*` 内部原始值 + `--color-*` / `--spacing-*` / `--radius-*` 等 semantics 公共变量）、`[data-brand]` 品牌块、`[data-theme]` 主题块（含 `color-scheme`）、`ui-*` 组件/部件类、`ui-text-*` / `ui-render-*` |
| `apps/web/packages/design-system/design-system.json` | 工具/第三方框架消费的 `semantics`、`typography`、`widgets`、`commons`、主题 `brand_stops`、品牌 ramp、`semantics_overrides` 与字段映射；消费端按 `$meta.resolution` 解析。`$meta.reference_layers` 声明 public/internal/context，`primitives`/`brands` 收进 `$internal` 仅作为内部输入保留 |
| `docs/contracts/generated/styles.md` | 人读样式指南：内部原始值、品牌配色、语义角色、对比度最低值、属性词汇、配方覆盖 |
| `docs/contracts/generated/style-preview.html` | 由契约生成的组件画廊与页面原型，单文件可打开；带主题与品牌切换 |

运行时接口是硬约定：主题切换写 `data-theme`，品牌切换写 `data-brand`；默认值来自 `themes.default` / `brands.default`。`data-theme`/`data-brand` 必须挂在 `documentElement` 上，保证 Reka UI `Teleport` 到 body 的浮层继承同一组变量。

`gen-styles-check` 加入 `make gen-check-core`，生成物过期即 CI 失败。

## 决策 5：Vue 3 的 UI 框架选择

样式契约要求“视觉值由我们拥有”。因此优先选择**无样式 / CSS 变量优先**的组件层：

- **已采用**：`shadcn-vue` 的源码分发模式 + `Reka UI` 无头原语 + Tailwind v4。`apps/web/packages/ui-kit` 已有 `Button` / `Dialog` / `Table` / `DataGrid` / `Select` / `Tabs` / `Toast`；`components.json` 放在该包根目录，行为与焦点管理由 Reka UI 提供，视觉来自 `ui-*` recipe 类或 semantics 变量。
- **状态词汇跟随 Reka UI**：`data-state=open|checked|indeterminate`、`data-highlighted`、`data-disabled`、`data-placeholder`、`aria-selected`、`aria-invalid` 都是实际组件会输出的状态；`vocabularies.states` 必须覆盖它们，否则 recipe 无法命中真实 DOM。
- **Teleport 边界**：Reka UI 的弹层通过 `Teleport` 渲染到 body；`parts` 的 descendant selector 只有在 portal 根保留 base 类时才命中。当前 `dropdown_menu`/`dialog`/`popover` 满足；`select` 的 trigger 与 content 是不同根，必须在实现层补一个显式的 portal 根类，或在后续引入 `scope: portaled` 的部件作用域。该边界不能靠“看起来在 DOM 里”假设。
- **原生控件**：`color-scheme` 负责原生滚动条/表单控件的明暗；`accent-color` 负责原生 checkbox/radio；`::placeholder` 与 `[data-placeholder]` 同时声明，兼容原生 input 与 Reka SelectValue。
- **不推荐作为主视觉层**：Element Plus、Ant Design Vue、Vuetify、Quasar、Naive UI。它们各自携带完整的视觉语言与内部变量，映射成本高，且容易绕过契约。
- **无头原语**：`Reka UI`、`Ark UI Vue`、`Headless UI Vue`。只提供行为与可访问性，不提供视觉。

**否决**：让某个 UI 框架的样式系统成为唯一真相源。那会把项目视觉锁死在框架升级节奏上，并让契约变成框架配置的转述。

## 后果

- 改颜色 / 圆角 / 动效必须先改契约，再生成；不能直接在页面里写样式。
- 新增 widget variant 必须同时补 recipe，否则 `contract-check` 失败。
- 新增配方属性必须先写 `vocabularies.properties`，否则 checker 直接拒绝。
- 新增品牌必须补 primary/secondary/accent 三组 50-950 档位；`on` 由对比度自动计算，并自动进入所有主题的对比度校验。
- 亮色 / 暗色 / 高对比度与所有品牌的组合是 CI 可证明的，不依赖人工目测。
- 代价：一次性视觉调整需要多一步生成；页面作者的可自由发挥空间被压缩到 layout 与 variant 选择。这是有意的。
- 尚未覆盖：字体文件加载策略、图标集、portaled 部件的显式作用域模型、阴影的性能降级。它们不属于当前契约的可验证范围，出现真实需求时再扩展。

## 复核记录

- `parts` 保留：Table 的表头/单元格/行、Pagination 的页码项、Dialog 的头尾都在真实组件中消费；删掉会把状态样式重新散落到组件 CSS。
- `commons.renders.*` 保留：9 个键与 `feature.pages.ui.fields[].render` 枚举一一对应，删除会破坏覆盖率对账。
- 对比度按主题 × 品牌全量计算；文档展示每个主题的最低值，checker 不允许用平均值掩盖单点失败。
- `chart.1-3` 跟随品牌，`chart.4-8` 使用固定 `primitives.color.chart.*`；状态色不再兼任图表系列色。
- 精简掉的是**无引用的重复层**：`semantics` 内的数值尺度别名、独立的 public `scales` 层；保留完整色板、字号、间距、圆角、阴影、断点与 z-index 等原始值。
- **未消费的语义角色不删除**：`semantics.space/radius/avatar/row/chart/...` 等是公共词汇表，当前没有 `ui-kit` 或 recipe 消费不代表永远不用；只有重复层、无法解析或与外部契约冲突的角色才删除。
- `semantics.color.*` 的角色消费检查保留；`primitives` 是内部原始值词汇表，不要求逐项被 recipe 消费。
