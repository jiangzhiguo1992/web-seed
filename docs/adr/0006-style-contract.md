# ADR 0006：样式契约——三层令牌、组件配方与可计算的无障碍闸门

- 状态：已采纳
- 日期：2026-11-27
- 关联：`contracts/_meta/_styles.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`apps/web/packages/design-tokens`、`docs/playbooks/design-styles.md`

## 背景

旧的 `contracts/platform/design/tokens.json` 只有 3 个颜色和 1 个圆角，`enforcement` 是 `review-only`。它无法回答四个问题：

1. 页面里哪些视觉属性必须来自令牌，哪些可以自由发挥？
2. 暗色主题下语义色是否仍然正确？
3. 按钮的 hover / active / focus-visible / disabled 是否被统一定义，而不是每个页面各写一套？
4. 对比度、焦点可见性、点击目标尺寸这些无障碍要求，能否在 CI 里被证明？

同时，`_widgets.yaml` 已经建立了“页面只能选注册过的 widget 与 variant”的约束，但 variant 只约束了“是什么”，没有约束“长什么样”。视觉仍是实现者自由发挥，风格漂移不可避免。

## 决策 1：样式词汇放在 `_meta`，与 widget 注册表同级

`contracts/_meta/_styles.yaml` 是样式的唯一真相源，和 `_widgets.yaml` 一样属于**元层词汇表**，不登记 `contracts/index.yaml`，不按文件拆成业务实例。

理由：

- 页面契约引用 widget，而不是复制 widget 定义；同理，页面引用 variant，而不是复制样式。
- 样式是跨页面的全局词汇，按页面拆文件会产生大量重复和漂移。
- `_meta` 已经承载“所有页面共享的词汇”，不需要再引入一层 `platform.design.styles` 实例。

## 决策 2：三层令牌，单向依赖

```
primitive（原始值，可出现十六进制/px）
  -> semantic（主题角色，只能是引用）
    -> recipe（组件属性映射，只能是引用）
      -> page（只选 widget + variant）
```

- `tokens.*`：原始色板、字号、间距、尺寸、圆角、边框、阴影、动效、断点、层级、透明度、焦点尺寸。色值只允许出现在这里；原始色板生成 `--palette-*`，**不暴露为 Tailwind 颜色工具类**，避免页面绕过语义层。
- `semantic.color.*`：`surface` / `text` / `border` / `action` / `feedback` / `focus` / `overlay` / `skeleton` / `selection` / `chart`。值必须是对 primitive 或上游 semantic 的引用，保证主题可替换。
- `recipes.*`：每个 widget 的 base / sizes / variants / shared states；组件内部结构用 `parts`（selector + base/states）表达，例如表头、数据行、页码项。颜色属性只能引用 `semantic.color.*`；结构属性（间距、圆角、字号）可以引用 primitive。
- `controls.*` 与 `field_controls`：把 `feature.pages.ui.fields[].widget` 的每个输入控件映射到视觉配方，`hidden` 显式映射为 `none`。
- `field_renders.*`：把 `feature.pages.ui.fields[].render` 的每个展示模式（`badge` / `code` / `link` / `date` 等）映射到视觉配方。

**否决**：继续扩展 `tokens.json` 并只靠 stylelint。stylelint 只能禁止裸色值，无法表达语义层、主题覆盖、组件状态覆盖率和对比度。

**否决**：允许 recipe 直接写原始值。这样暗色主题必须复制整套 recipe，必然漂移。

## 决策 3：视觉约束必须是可计算的

`contract-check` 新增以下硬闸门：

| 闸门 | 规则 |
|---|---|
| token 形状 | 路径语法、`$type` 继承、按类型校验值（color / dimension / duration / cubicBezier / fontWeight / fontFamily / shadow / strokeStyle） |
| 引用 | 全部可解析、无环；semantic 叶子只能是引用；recipe 值只能是引用 |
| 层级 | recipe 的颜色属性只能引用 `semantic.color.*`；primitive 不得引用 semantic |
| 主题 | `default` 主题存在；每个覆盖键必须是已存在的 semantic color；按主题解析后重算对比度 |
| 对比度 | 正文 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG 2.2 AA） |
| 无障碍 | 目标尺寸 ≥ 24px；焦点可见；`prefers-reduced-motion` 时动效为 0ms |
| 覆盖率 | 每个 widget 有 recipe 且 variant 完全一致；每个输入控件枚举有 control 或 `none`；每个 `render` 枚举有 `field_renders` |
| 部件 | `recipes.*.parts` 必须有 selector；selector 不允许逃逸成全局选择器；part 状态参与 required_states 覆盖 |
| 状态覆盖 | interactive recipe 必须覆盖声明的 `required_states`；共享 focus / disabled 可替代逐 variant 声明 |

**否决**：把像素坐标、任意 CSS 属性、页面级样式写进契约。它们不可验证，属于实现细节；ADR 0002 的“假精度”判断仍然成立。

**否决**：只生成一份 CSS 而不校验。没有 checker 的生成物只是另一份手写文件。

## 决策 4：生成物与消费方式

`make gen-styles` 从 `_styles.yaml` 生成：

| 产物 | 用途 |
|---|---|
| `apps/web/packages/design-tokens/theme.css` | Tailwind v4 `@theme` 变量（`--palette-*` 原始值 + `--color-*` 语义角色）、暗色覆盖、`ui-*` 组件/部件类、`ui-text-*` / `ui-render-*` |
| `apps/web/packages/design-tokens/tokens.json` | 工具/第三方框架消费的扁平令牌（含每个主题的解析值） |
| `docs/contracts/generated/styles.md` | 人读样式指南：令牌、语义角色、主题、对比度实测值、配方覆盖 |
| `docs/contracts/generated/style-preview.html` | 由契约生成的组件画廊与页面原型，单文件可打开 |

`gen-styles-check` 加入 `make gen-check-core`，生成物过期即 CI 失败。

## 决策 5：Vue 3 的 UI 框架选择

样式契约要求“视觉令牌由我们拥有”。因此优先选择**无样式 / CSS 变量优先**的组件层：

- **首选**：`shadcn-vue`（代码复制进仓库，基于 Reka UI 无头原语 + Tailwind v4）。组件是我们自己的代码，token 是唯一视觉源。
- **备选**：`PrimeVue 4`（设计令牌 presets + unstyled 模式）。组件面最全，但必须把它的 preset token 映射到我们的 `--color-*` / `--radius-*`，否则会出现两套令牌。
- **不推荐作为主视觉层**：Element Plus、Ant Design Vue、Vuetify、Quasar。它们各自携带完整的视觉语言与内部变量，映射成本高，且容易绕过契约。
- **无头原语**：`Reka UI`（Radix Vue 的继任者）、`Ark UI Vue`、`Headless UI Vue`。只提供行为与可访问性，不提供视觉，适合作为 recipe 的运行时骨架。

**否决**：让某个 UI 框架的 token 系统成为唯一真相源。那会把项目视觉锁死在框架升级节奏上，并让契约变成框架配置的转述。

## 后果

- 改颜色 / 圆角 / 动效必须先改契约，再生成；不能直接在页面里写样式。
- 新增 widget variant 必须同时补 recipe，否则 `contract-check` 失败。
- 暗色主题与对比度是 CI 可证明的，不依赖人工目测。
- 代价：一次性视觉调整需要多一步生成；页面作者的可自由发挥空间被压缩到 layout 与 variant 选择。这是有意的。
- 尚未覆盖：字体文件加载策略、图标集、图片比例、阴影的性能降级、`color-scheme` 以外的系统级主题。它们不属于当前契约的可验证范围，出现真实需求时再扩展。
