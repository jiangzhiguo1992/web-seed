# ADR 0006：样式契约——内部原始值、语义角色、字段/组件配方

- 状态：已采纳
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

## 决策 2：原始值留在 primitives，语义层只放角色

```text
[原始值层：primitives；内部，外部不得直接引用]
  primitives.color.*        唯一允许十六进制色值的地方；只允许 semantics.color.* 引用
  primitives.<scale>.*      字号/间距/尺寸/圆角/边框/阴影/动效/断点/层级/透明度/焦点；
                            允许 semantics 与 fields/widgets/a11y 配方引用

[语义角色层：semantics；唯一公共值层]
  semantics.color.*         颜色角色：固定角色引用 primitives.color.*，品牌角色引用 brand.*
  semantics.typography.*    排版角色：font-family/size/weight/leading/tracking 的组合
  semantics.space.*         页面/区块/表单的语义间距；引用 primitives.space.*
  semantics.radius.*        组件语义圆角；引用 primitives.radius.*

[解析上下文]
  themes.*                  只覆盖固定 semantics.color.*，并通过 brand_stops 选择品牌档位

[配方层：对外可消费]
  fields.controls.*         字段输入控件配方；applies_to 映射 ui.fields[].widget
  fields.renders.*          字段展示配方；映射 ui.fields[].render
  widgets.*                 组件配方；与 _widgets.groups 一一对应
```

关键点：

- **`semantics` 不再镜像 `primitives` 的每一个数值。** 旧设计里的 `semantics.font.size.xs → primitives.font.size.xs` 只是把同一个尺度换了个位置，名字叫“语义”，实际没有语义。现在数值只住在 `primitives`，语义层只保留真正表达角色的条目：`semantics.space.card`、`semantics.radius.control`、`semantics.typography.body`、`semantics.color.text.default`。
- **没有单独的 `scales` 层。** 曾评估过把非颜色尺度拆成 public `scales`，但它会让“对外只有 semantics/widgets”的边界多出一个公开值层；因此否决。`primitives` 同时保存颜色与尺度，但它是内部层：外部实现不得直接引用，只有 `semantics` 与配方可以消费非颜色值。
- **`semantics` 只放角色。** `semantics.space/radius` 是组件/页面语义角色，不是数值刻度；`semantics.typography` 是复合排版角色；`semantics.color` 是颜色角色。
- **`fields` 与 `widgets` 是配方，不是语义层。** 它们回答“某个字段/组件在某个状态与变体下长什么样”，必须保留状态覆盖率与 variant 对账；把它们合并进 `semantics` 会让语义层同时承担值、角色和组件状态三种职责，并丢失可计算的覆盖率闸门。
- **`widgets` 不合并进 `semantics`，也不删除。** 组件配方是状态 × 变体的组合契约，不是单个值；`_widgets.yaml` 是结构注册表，`_styles.widgets` 是视觉配方，两者分离是页面契约不读取视觉值的前提。删除配方层会让每个实现重新拼装状态样式，回到契约要消除的漂移。
- **`commons` 已移除。** 文本排版是语义角色，归入 `semantics.typography`；输入控件与字段展示是字段级配方，归入 `fields.controls` / `fields.renders`。`commons` 这个名字不再承担任何一层。

`themes` 不是值层：它不定义新的语义名，只覆盖固定 `semantics.color.*` 并选择品牌档位；因此依赖图里没有“themes → semantics”的定义箭头，也没有 `{themes.*}` 引用。

- `primitives.color.*`：内部色板，只允许 `semantics.color.*` 引用。
- `primitives.<非颜色组>.*`：内部原始尺度；允许 `semantics` 角色与 `fields`/`widgets`/`a11y` 配方引用，外部实现不得直接引用。
- `brands.<name>`：每个品牌提供 `primary` / `secondary` / `accent` 三组 50-950 全档位，`on` 不手写，由 `solid` / `hover` / `active` 的对比度自动选择黑/白。只允许 `semantics.color.*` 引用，写法固定为 `brand.<槽位>.<虚拟档位>`。
- `semantics.*`：唯一语义角色层；颜色角色引用 `primitives.color.*` 或 `brand.*`，`space`/`radius` 角色引用 `primitives.*`，`typography` 是复合角色。
- `fields.*` / `widgets.*`：配方层；颜色属性只能引用 `semantics.color.*`；非颜色值可以引用 `semantics.*` 或 `primitives.<非颜色组>.*`；关键字来自 `vocabularies`；不得引用 `primitives.color.*`、`brands.*` 或 `themes.*`。
- `vocabularies.*`：配方属性、CSS 落点、封闭关键字/取值、状态选择器的唯一声明。checker 与生成器只接受这里声明的键。
- `a11y.*`：可计算闸门；对比度、焦点可见性、目标尺寸与动效降级。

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

**否决**：保留 `semantics` 内的 1:1 尺度别名。它不增加语义，只增加一层需要同步维护的镜像；checker 还必须强制每个 primitive 都有同名别名，删除或新增尺度时要改两处。

**否决**：单独拆出 public `scales` 层。它会多出一个对外值层，违背“外部只消费 semantics/widgets/fields”的边界；而且 `scales` 与 `primitives` 的差别只是“是否允许配方引用”，用一条引用规则就能表达，不需要第二套值表。

**否决**：把 `commons` 整体塞进 `semantics`。`commons.texts` 是语义角色，可以进 `semantics.typography`；`commons.controls`/`commons.renders` 是组件/字段配方，进入 `semantics` 会让语义层同时承担组件状态。按职责拆成 `semantics.typography` 与 `fields.controls`/`fields.renders`。

**否决**：把 `widgets` 合并进 `semantics` 或删除 `widgets` 配方。`widgets` 是状态 × 变体的组件契约；删除后 `required_states`、variant 对账、part 状态覆盖率都无处落地，实现会重新散落。`_widgets.yaml` 与 `_styles.widgets` 的分工是“结构与绑定”对“视觉配方”，不是重复层。

**否决**：允许 recipe 直接写原始值。这样暗色主题必须复制整套 recipe，必然漂移。

**否决**：换品牌时重写 `primitives.color`。背景、警告、危险等状态语义会跟着品牌漂移。

## 决策 3：视觉约束必须是可计算的

`contract-check` 新增以下硬闸门：

| 闸门 | 规则 |
|---|---|
| 值层形状 | `primitives` 的路径语法、`$type` 继承、按类型校验值（color / dimension / duration / cubicBezier / fontWeight / fontFamily / shadow / strokeStyle / ratio）；叶子只能是字面量 |
| 语义层 | `semantics.color.*` 只能引用 `primitives.color.*` 或 `brand.*`；`semantics.space/radius` 只能引用同名 `primitives.*`；`semantics.typography` 只引用 `primitives.font.*` |
| 品牌配色 | `brands.default` 存在；每个品牌提供 primary/secondary/accent 三组 50-950 全档位；`on` 不存储，由对比度自动计算；`brand.*` 只允许被 `semantics` 引用 |
| 品牌角色 | `semantics.color.*` 的品牌角色只能引用 `brand.<槽位>.<虚拟档位>`；`on` / `on-hover` / `on-active` 与对应 solid / hover / active 的对比度 ≥ 4.5 |
| 主题档位 | themes 依赖 `primitives.color.*`（覆盖值）与 `brands` 的 ramp 档位（`brand_stops`）；每个主题声明完整 `brand_stops`，档位必须存在于每个品牌 |
| 属性词汇 | 每个属性有单个合法 `css` 属性名；`keywords`/`values` 不得同时出现且不得包含 `; { } @` 或换行；状态 selector 是含 `{base}` 的简单选择器列表，`{base}` 之外不得出现 `{} ; @`；默认必需状态已声明 |
| 响应式 | `responsive.<breakpoint>` 必须命中 `primitives.breakpoint.*`；属性走与基础配方相同的取值校验 |
| 尺寸 | 配方 `sizes` 与 `_widgets.yaml` 的 `props.size.enum` 必须一一对应 |
| 引用 | 全部可解析、无环；`primitives` 叶子只能是字面量；`semantics` 角色叶子只能是引用；`fields`/`widgets`/`a11y` 的颜色属性只能引用 `semantics.color.*`，非颜色值可以引用 `semantics.*` 或 `primitives.<非颜色组>.*` |
| 层级 | `primitives.color`/`brands` 只能被 `semantics` 引用；配方与 a11y 不得引用 `primitives.color`、`brands` 或 `themes`；外部实现只允许 semantics 变量与 recipe 类 |
| 主题 | `default` 存在；每个主题有 `color_scheme=light|dark`；每个覆盖键必须是固定语义颜色角色，品牌角色不得覆盖 |
| 对比度 | 正文 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG 2.2 AA）；按每个主题 × 品牌组合重算 |
| 无障碍 | 目标尺寸 ≥ 24px；焦点可见；`prefers-reduced-motion` 时动效为 0ms |
| 覆盖率 | 每个 widget 有 recipe 且 variant 完全一致；每个输入控件枚举有 control 或 `none`；每个 `render` 枚举有 `fields.renders.*` |
| 部件 | `widgets.*.parts` 必须有 selector；selector 不允许逃逸成全局选择器；part 状态参与 required_states 覆盖 |
| 状态覆盖 | interactive recipe 必须覆盖声明的 `required_states`；共享 focus / disabled / loading 可替代逐 variant 声明 |
| 实现层 | `apps/web` 页面与应用代码禁止裸色值、任意 Tailwind 值与 `--primitive-*` / `--brand-*`；设计系统实现包（`design-system` / `ui-kit`）可以引用 `--primitive-*`，但仍禁止 `--brand-*`；`theme.css` 的 `@theme` 只声明 semantics，内部值在 `:root`；`make lint-web-styles` 扫描 |

**否决**：把像素坐标、任意 CSS 属性、页面级样式写进契约。它们不可验证，属于实现细节；ADR 0002 的“假精度”判断仍然成立。

**否决**：只生成一份 CSS 而不校验。没有 checker 的生成物只是另一份手写文件。

## 决策 4：生成物与消费方式

`make gen-styles` 从 `_styles.yaml` 生成：

| 产物 | 用途 |
|---|---|
| `apps/web/packages/design-system/theme.css` | Tailwind v4 `@theme` 变量（`--primitive-*` 内部原始值 + `--color-*` / `--spacing-*` / `--radius-*` 等 semantics 公共变量）、`[data-brand]` 品牌块、`[data-theme]` 主题块（含 `color-scheme`）、`ui-*` 组件/部件类、`ui-text-*` / `ui-render-*` |
| `apps/web/packages/design-system/design-system.json` | 工具/第三方框架消费的 `semantics`、`typography`、`widgets`、`fields`、主题 `brand_stops`、品牌 ramp、`semantics_overrides` 与字段映射；消费端按 `$meta.resolution` 解析，不再预展开每个主题×品牌的完整取值。`$meta.reference_layers` 声明 public/internal/context，`primitives`/`brands` 收进 `$internal` 仅作为内部输入保留 |
| `docs/contracts/generated/styles.md` | 人读样式指南：内部原始值、品牌配色、语义角色、对比度最低值、属性词汇、配方覆盖 |
| `docs/contracts/generated/style-preview.html` | 由契约生成的组件画廊与页面原型，单文件可打开；带主题与品牌切换 |

运行时接口是硬约定：主题切换写 `data-theme`，品牌切换写 `data-brand`；默认值来自 `themes.default` / `brands.default`。`data-theme`/`data-brand` 必须挂在 `documentElement` 上，保证 Reka UI `Teleport` 到 body 的浮层继承同一组变量。

`gen-styles-check` 加入 `make gen-check-core`，生成物过期即 CI 失败。

## 决策 5：Vue 3 的 UI 框架选择

样式契约要求“视觉值由我们拥有”。因此优先选择**无样式 / CSS 变量优先**的组件层：

- **已采用**：`shadcn-vue` 的源码分发模式 + `Reka UI` 无头原语 + Tailwind v4。`apps/web/packages/ui-kit` 已有 `Button` / `Dialog` / `Table` / `DataGrid` / `Select` / `Tabs` / `Toast`；`components.json` 放在该包根目录，行为与焦点管理由 Reka UI 提供，视觉来自 `ui-*` recipe 类或 CSS 变量。
- **状态词汇跟随 Reka UI**：`data-state=open|checked|indeterminate`、`data-highlighted`、`data-disabled`、`data-placeholder`、`aria-selected`、`aria-invalid` 都是实际组件会输出的状态；`vocabularies.states` 必须覆盖它们，否则 recipe 无法命中真实 DOM。
- **Teleport 边界**：Reka UI 的弹层通过 `Teleport` 渲染到 body；`parts` 的 descendant selector 只有在 portal 根保留 base 类时才命中。当前 `dropdown_menu`/`dialog`/`popover` 满足；`select` 的 trigger 与 content 是不同根，必须在实现层补一个显式的 portal 根类，或在后续引入 `scope: portaled` 的部件作用域。该边界不能靠“看起来在 DOM 里”假设。
- **原生控件**：`color-scheme` 负责原生滚动条/表单控件的明暗；`accent-color` 负责原生 checkbox/radio；`::placeholder` 与 `[data-placeholder]` 同时声明，兼容原生 input 与 Reka SelectValue。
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
- 尚未覆盖：字体文件加载策略、图标集、portaled 部件的显式作用域模型、阴影的性能降级。它们不属于当前契约的可验证范围，出现真实需求时再扩展。

## 复核记录

- `parts` 保留：Table 的表头/单元格/行、Pagination 的页码项、Dialog 的头尾都在真实组件中消费；删掉会把状态样式重新散落到组件 CSS。
- `fields.renders.*` 保留：9 个键与 `feature.pages.ui.fields[].render` 枚举一一对应，删除会破坏覆盖率对账。
- 对比度按主题 × 品牌全量计算；文档展示每个主题的最低值，checker 不允许用平均值掩盖单点失败。
- `chart.1-3` 跟随品牌，`chart.4-8` 使用固定 `primitives.color.chart.*`；状态色不再兼任图表系列色。
- 精简掉的是**无引用的重复层**：`semantics` 内的数值尺度别名、独立的 public `scales` 层、`commons` 混合区；保留完整色板、字号、间距、圆角、阴影、断点与 z-index 等原始值。
- `semantics.color.*` 的角色消费检查保留；`primitives` 是内部原始值词汇表，不要求逐项被 recipe 消费。
