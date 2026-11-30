---
name: design-styles
description: 修改基础值、语义颜色、品牌配色、主题、配方属性词汇、组件配方与无障碍约束（_meta/_styles.yaml）
targets: [opencode, claude, cursor]
---

# 修改设计样式

> 适用：颜色、字体、间距、尺寸、圆角、边框、阴影、动效、断点、宽高比、层级、品牌配色、主题、组件配方、对比度。
> 不适用：页面结构（改 `feature.pages`）、业务文案（改 `pages.copy`）、像素级布局（不属于契约）。

## 术语

- **内部原始值（primitives）**：颜色与尺度；唯一允许字面量的层；`semantics` 与契约内部配方（`commons`/`widgets`/`a11y`）可以引用，外部实现不得直接引用。
- **语义（semantics）**：唯一语义角色层；`color` 颜色角色（固定角色引用 `primitives.color.*`，品牌角色引用 `brand.*`）、`typography` 复合排版角色、`space`/`radius` 页面与组件角色。
- **品牌配色（brands）**：每个品牌提供 primary/secondary/accent 三组 50-950 档位；`on` / `on-hover` / `on-active` 是派生角色，不手写。允许 `semantics` 与契约内部配方引用，写法固定为 `brand.<槽位>.<档位>`；外部实现不得引用，运行时设置 `data-brand`。
- **主题（themes）**：`semantics` 的解析上下文，不是值层；默认主题持有固定语义色基线，非默认主题只覆盖固定 `semantics.color.*`，品牌角色由 `brand_stops` 换档；由 `data-theme` 选择。
- **配方属性词汇（vocabularies）**：允许的属性、CSS 落点、封闭取值与状态选择器；checker 与生成器只接受这里声明的键。

---

## 0. 硬前提

1. **页面契约不声明样式**。页面只选择 widget 与 variant；视觉由 `_meta/_styles.yaml` 的 recipe 决定。
2. **单向依赖**：`primitives`/`brands` → `semantics` → `widgets` / `commons` / `a11y`。`themes` 是 `semantics.color` 的解析上下文，不是值层，不被路径引用，由 `data-theme` 选择；`primitives`/`brands` 只允许契约内部层（`semantics` 与 `commons`/`widgets`/`a11y`）引用；`themes` 只做解析上下文，不参与路径引用；外部实现只引用 `semantics` 与 `ui-*` 类。
3. **任何颜色、尺寸、动效值都必须先成为值层条目**；recipe / control 里禁止字面量。
4. **未消费的语义角色不删除**：`semantics` 的非颜色角色是公共词汇表，允许暂时没有 `ui-kit`/recipe 消费；不得以“未使用”为由删除，只有重复层、无法解析或与外部契约冲突的角色才删除。
5. **生成物禁止手改**：`apps/web/packages/design-system/{theme.css,design-system.json}`、`docs/contracts/generated/styles.md`、`docs/contracts/generated/style-preview.html`。
6. **样式表是唯一值源**：`contracts/_meta/_styles.yaml` 全量生成；每个 widget 通过 `_widgets.yaml` 的 `styles` 字段声明可用的 `widgets.*`/`semantics.typography.*`/`commons.controls.*`/`commons.renders.*` 完整 ID，不得引用未声明项。
7. **运行时接口固定**：主题写 `data-theme`，品牌写 `data-brand`；默认值来自 `themes.default` / `brands.default`。

---

## 1. 读

- `contracts/_meta/README.md`
- `contracts/_meta/_styles.yaml`（基础值、语义、品牌、主题、属性词汇、recipe、规则）
- `contracts/_meta/_widgets.yaml`（widget、variant 与 `styles` 引用的唯一注册表）
- `contracts/_meta/feature.pages.yaml`（`ui.fields[].widget` / `render` 枚举）
- `docs/adr/0006-style-contract.md`（决策与否决方案）

---

## 2. 改

| 要改什么 | 改哪里 |
|---|---|
| 基础色板 | `primitives.color.*`；`semantics.color.*` 与契约内部配方可引用，外部实现不得引用 |
| 字号 / 间距 / 尺寸 / 圆角 / 边框 / 阴影 / 动效 / 宽高比 / 层级 / 透明度 / 焦点 | `primitives.<type>.*`；契约内部配方可引用，外部实现只能通过 `semantics` 角色消费 |
| 可切换品牌色 | `brands.<name>` 的 primary/secondary/accent 三组 50-950 档位；`on` 自动计算，不要把品牌色写回 `primitives.color` |
| 固定语义色（surface / text / border / action.secondary / danger / disabled / feedback） | `semantics.color.*`，值必须引用 `primitives.color.*`；其他主题写 `themes.*.semantics_overrides` |
| 品牌角色（action.primary/support/accent/ghost、link、focus、selection、badge、chart 1-3） | `semantics.color.*`，值必须引用 `brand.<槽位>.*`；主题不写覆盖 |
| 原生控件明暗 | `themes.<name>.color_scheme`（`light` / `dark`） |
| 亮色 / 暗色 / 高对比度覆盖 | `themes.*.semantics_overrides` + `themes.*.brand_stops` |
| 配方允许的属性 / CSS 落点 / 关键字 / 状态选择器 | `vocabularies.properties` / `vocabularies.states` |
| 组件视觉 | `widgets.<group>.<widget>`，variant 必须与 `_widgets.yaml` 完全一致；非 default 的 style 变体必须有非空 `properties`/`states`，纯行为变体在 `_widgets.yaml` 标 `effect: behavior` |
| 响应式覆盖 | `widgets.<group>.<widget>.responsive.<breakpoint>`；断点来自 `semantics.breakpoint.*` |
| 组件尺寸 | 配方 `sizes` 与 `props.size.enum`、part `sizes` 与 `props.density.enum` 必须分别一一对应 |
| 网格列数 | `widgets.layout.grid` 的 `grid-columns`（auto/1/2/3/4） |
| 图表系列色 | `semantics.color.chart.1-8` 由 Chart 组件通过 CSS 变量消费；`_styles.yaml` 全量生成 |
| 组件内部结构（表头 / 行 / 页码 / 对话框头尾 / 头像图片） | `widgets.<group>.<widget>.parts`，selector 只允许简单后代选择器；Teleport 部件需把 base 类放在 portal 根上 |
| 输入控件 | `commons.controls.*`（控件配方 + `applies_to` 映射） |
| 字段展示模式（badge / code / link / date…） | `commons.renders.*`，键必须与 `feature.pages.ui.fields[].render` 一致 |
| 文本样式 | `semantics.typography.*` |
| 对比度 / 焦点 / 目标尺寸 / 动效降级 | `a11y.*` |

新增 widget 的顺序：先在 `_widgets.yaml` 的对应 group 注册，声明 `styles`（`recipe` 必填，按需列出 `texts` / `field.controls` / `field.renders`，值均为完整 ID），再补 `widgets.<group>.<widget>`；新增 variant 的顺序：先改 `_widgets.yaml`，再补 recipe variant。checker 会双向对账 recipe/variant、引用存在性与悬空项；非 default 的 style 变体必须在 recipe 中声明至少一个属性或状态，纯组件行为变体（如图表类型）必须显式标 `effect: behavior`，不能靠空 `properties` 冒充样式变体。

新增配方属性的顺序：先在 `vocabularies.properties` 声明 `css` 与取值域（`kind: color` / `keywords` / `values`），再在 recipe 使用；生成器会按同一份词汇输出 CSS。新增交互状态的顺序：先在 `vocabularies.states` 声明 `{base}` selector，再在 recipe 使用。

新增品牌的顺序：在 `brands` 下补 primary/secondary/accent 三组 50-950 档位；`on` 自动计算；主题的 `brand_stops` 决定每个明暗模式使用哪一档；`make contract-check` 会按全部主题×品牌重算对比度。

> 页面类型不是独立 widget：`page` 是唯一根节点，页面类型是 `page` 的 variants（list/detail/form/dashboard/activity/auth/empty），每个变体用 requires/forbids 约束整页组合；页面实例在 page 根节点声明 `variant`。

---

## 3. 审计口径

- 颜色角色必须被 `widgets` / `commons` 配方 / `a11y` 消费；**主题覆盖不算消费**。
- `selection` / `overlay.scrim` / `focus.ring-offset` / `chart.*` 是供实现层直接消费的公共 baseline，不强制出现在 recipe 中。
- `primitives` 是内部原始值词汇表，允许 `semantics` 与契约内部配方引用；不要求逐项被 recipe 消费，删除未使用的值会削弱设计系统，不视为清理。
- `semantics` 只放角色：`color` 引用 `primitives.color.*`/`brand.*`，`text` 引用 `primitives.font.*`，其余角色引用对应的 `primitives.*`；语义层不复制数值尺度。
- 外部实现只消费 `semantics` 变量与 `widgets`/`commons` 生成的 `ui-*` 类；`--primitive-*` 与 `--brand-*` 是内部产物，`apps/web` 源码引用会被 `make lint-web-styles` 拒绝。
- `ui-*` 类是封闭词汇：`ui-<widget>--<variant|size>`、`ui-text-*`、`ui-render-*` 必须能在 `_styles.yaml` 中找到；`ui-flex--row/column` 与 `ui-grid--two/three/four` 的确定性结果由 recipe 生成，裸 `flex-col`/`grid-cols-2/3/4` 会被 `make lint-web-styles` 拒绝。
- `widgets` 的组顺序、组内 widget 顺序必须与 `_widgets.groups` 一致；`semantics.typography` / `commons.controls` / `commons.renders` 的顺序由顺序稳定性测试锁定。
- `_widgets.slots[].accepts` 可覆盖 widget 级 `accepts`；省略时继承。ui-kit 组件的 variant/size 联合类型与 `_widgets` 的变体/size 枚举由 `TestUIKitVariantUnionsMatchContract` 对账。
- `field_styles` 已移除；字段控件映射由 `commons.controls.*.applies_to` 表达，`hidden` 不进入映射。
- `design-system.json` 的公共面是 `semantics` / `typography` / `widgets` / `commons` / `themes`；`primitives` / `brands` 在 `$internal`，外部不得消费。`themes` 只输出 `color_scheme` 与 `brand_stops`，消费端按 `$meta.resolution` 用 `$internal` + `semantics_overrides` + `brand_stops` 解析，不在生成物里预展开每个主题×品牌的完整取值。

## 4. 校验

```bash
make contract-check       # 值层 / 语义角色 / 品牌 / 属性词汇 / 引用 / 主题 / 配方 / 覆盖率 / 对比度 / a11y
make lint-web-styles      # 实现层：禁止裸色值、任意 Tailwind 值、primitives/brands 内部变量、未登记 ui-* 类与裸布局方向/列数
make gen-styles           # 生成 design-system.json / theme.css / styles.md / style-preview.html
make gen-styles-check     # 生成物是否最新
make gen-rule-tests       # 规则 → 测试映射（改 rules 后）
make gen-rule-tests-check # 映射是否最新
make test-tools           # checker 单测
make check-docs           # 文档链接
```

---

## 5. 验收

- [ ] 所有引用可解析，无环，无跨层引用
- [ ] 每个品牌都有 primary/secondary/accent 三组 50-950 全档位；`on` / `on-hover` / `on-active` 由对比度派生；`semantics.color` 只引用 `primitives.color.*` 或 `brand.*`，`brand.*` 允许 `semantics` 与契约内部配方引用
- [ ] `semantics.space/radius` 只引用 `primitives.*`；`semantics.typography` 引用 `semantics.text.*` 或 `primitives.font.*`
- [ ] `widgets` / `commons` / `a11y` 可以引用 `semantics.*`、`primitives.*`、`brands.*`；`themes` 不参与路径引用；`apps/web` 源码只出现 `semantics` 变量与 `ui-*` 类，不出现 `--primitive-*` / `--brand-*`
- [ ] 每个主题都有 `color_scheme` 与完整 `brand_stops`；非默认主题完整覆盖固定颜色角色，品牌角色不写覆盖
- [ ] 每个配方属性都在 `vocabularies.properties` 中声明；每个状态都在 `vocabularies.states` 中声明
- [ ] `make lint-web-styles` 通过（无裸色值、无任意 Tailwind 值、无未登记 `ui-*` 类、无裸布局方向/列数）
- [ ] 每个 `_widgets.yaml` widget 只属于一个 group，group 名在固定集合内，且 `page` 属于 `page` 组
- [ ] 每个 `_widgets.yaml` widget 有 recipe，variant 集合完全一致
- [ ] 每个 variant 都有 `properties` 映射；非 default 的 style 变体至少有一个属性/状态；behavior 变体已显式标注
- [ ] `apps/web` 中没有未登记的 `ui-*` 变体/尺寸类，也没有裸 `flex-col`/`grid-cols-2/3/4` 绕过 `flex`/`grid` 变体
- [ ] 每个 part 有 `selector`，且 selector 不逃逸成全局选择器
- [ ] 每个 `ui.fields[].widget` 都由某个 `control.*.applies_to` 映射一次（`hidden` 例外）
- [ ] 每个 `ui.fields[].render` 在 `commons.renders.*` 中有对应配方
- [ ] 所有正文对比度 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG AA），按每个主题×品牌组合
- [ ] 目标尺寸 ≥ 24px，焦点可见，`prefers-reduced-motion` 时动效为 0ms
- [ ] `make gen-styles-check` 无 diff
- [ ] 若改了视觉语义，同步 `docs/contracts/generated/styles.md` 的阅读结论

---

## 6. 常见错误

| 错误 | 后果 | 正确做法 |
|---|---|---|
| 在 recipe 里写 `#2563eb` | 暗色主题与品牌切换失效，无法审计 | 先建 `primitives.color` 或 `brands.*`，再引用 |
| 把品牌色写回 `primitives.color.*` | 品牌无法整体切换，状态语义跟着漂移 | 放进 `brands.<name>`，角色引用 `{brand.*}` |
| 外部代码引用 `--primitive-*` / `--brand-*` | 外部绕过语义层，主题与品牌切换失效 | 外部只用 `semantics` 变量与 `ui-*` 类；契约内部配方可引用 `primitives`/`brands` |
| 新增属性只改 recipe | checker 报 `vocabularies.properties` 未声明 | 先声明 `css` 与取值域 |
| 新增状态只改 recipe | checker 报未知状态 | 先声明 `vocabularies.states` 的 `{base}` selector |
| 品牌缺档位 | checker 报 `style-brand` | 补齐三组 50-950；`on` 自动计算 |
| 页面里加 `class="mt-3 text-red-500"` | `make lint-web-styles` 报错；风格漂移 | 用 widget variant；缺口回到 recipe |
| 在 Vue 里写 `bg-[#fff]` / `w-[13px]` | 实现层扫描失败 | 用语义类或基础值类 |
| 内联 `style="width: 240px"` / `:style="{ width: '13px' }"` | 实现层扫描失败 | 用基础值间距/尺寸类或 CSS 变量 |
| 只改 `theme.css` | 下次生成被覆盖 | 改 `_styles.yaml` 后重新生成 |
| 新增 variant 只改 recipe | checker 报未注册 variant | 先改 `_widgets.yaml` |
| style 变体只写 name/description | checker 报 `style-variant` 无属性/状态 | 补 recipe `properties`/`states`，或标 `effect: behavior` |
| 用空 `properties` 冒充样式变体 | checker 报 `style-variant` | 纯行为变体显式标 `effect: behavior` |
| 用 `flex-col` / `grid-cols-3` 实现变体 | `make lint-web-styles` 报裸布局工具 | 用 `ui-flex--column` / `ui-grid--three` |
| 写 `ui-flex--primary` 等未登记变体 | `make lint-web-styles` 报未登记类 | 回到 `_widgets.yaml` / `_styles.yaml` 补 variant |
| 为了让对比度通过而调低 `min` | 无障碍闸门失效 | 调整颜色，不降低阈值 |
| 在 `semantics` 里加 `font.size.xs` 这类数值别名 | 语义层退化成第二份尺度表 | 数值放 `primitives.*`；语义层只放角色 |
| 把 `commons` 或 `widgets` 整体塞进 `semantics` | 语义层同时承担值、角色和组件状态 | 文本排版进 `semantics.typography`；字段配方留 `commons`；组件配方留 `widgets` |
| 把像素坐标写进 recipe | 制造不可验证的假精度 | 坐标属于页面布局实现，不进契约 |
