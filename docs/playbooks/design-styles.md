---
name: design-styles
description: 修改基础值、语义颜色、品牌配色、主题、配方属性词汇、组件配方与无障碍约束（_meta/_styles.yaml + _meta/_widgets.yaml）
targets: [opencode, claude, cursor]
---

# 修改设计样式

> 适用：颜色、字体、间距、尺寸、圆角、边框、阴影、动效、断点、宽高比、层级、品牌配色、主题、组件配方、对比度。
> 不适用：页面结构（改 `feature.pages` 的 `page`/`ui` 五槽位）、业务文案（改 `pages.ui.copy`）、像素级布局（不属于契约）。

## 术语

- **内部原始值（primitives）**：颜色与尺度；唯一允许字面量的层；`semantics` 与契约内部配方（`_widgets` 的组件/字段配方、`a11y`）可以引用，外部实现不得直接引用。
- **语义（semantics）**：唯一语义角色层；`color` 颜色角色（固定角色引用 `primitives.color.*`，品牌角色引用 `brand.*`）、`typography` 复合排版角色、`space`/`radius` 页面与组件角色。
- **品牌配色（brands）**：每个品牌提供 primary/secondary/accent 三组 50-950 档位；`on` / `on-hover` / `on-active` 是派生角色，不手写。允许 `semantics` 与契约内部配方引用，写法固定为 `brand.<槽位>.<档位>`；外部实现不得引用，运行时设置 `data-brand`。
- **主题（themes）**：`semantics` 的解析上下文，不是值层；默认主题持有固定语义色基线，非默认主题只覆盖固定 `semantics.color.*`，品牌角色由 `brand_stops` 换档；由 `data-theme` 选择。
- **配方属性词汇（vocabularies）**：允许的属性、CSS 落点、封闭取值与状态选择器；checker 与生成器只接受这里声明的键。

---

## 0. 硬前提

1. **页面契约不声明样式**。页面只选择 widget 与 variant；组件视觉由 `_meta/_widgets.yaml` 的 widget 条目决定，全局样式词汇在 `_meta/_styles.yaml`。
2. **单向依赖**：`primitives`/`brands` → `semantics` → `_widgets` 的组件/字段配方 / `a11y`。`themes` 是 `semantics.color` 的解析上下文，不是值层，不被路径引用，由 `data-theme` 选择；`primitives`/`brands` 只允许契约内部层（`semantics`、`_widgets` 的组件/字段配方、`a11y`）引用；外部实现只引用 `semantics` 与 `ui-*` 类。
3. **任何颜色、尺寸、动效值都必须先成为值层条目**；recipe / control 里禁止字面量。
4. **未消费的语义角色不删除**：`semantics` 的非颜色角色是公共词汇表，允许暂时没有 `ui-kit`/recipe 消费；不得以“未使用”为由删除，只有重复层、无法解析或与外部契约冲突的角色才删除。
5. **生成物禁止手改**：`apps/web/packages/design-system/{theme.css,design-system.json}`、`docs/contracts/generated/styles.md`、`docs/contracts/generated/style-preview.html`。
6. **值源分离**：`contracts/_meta/_styles.yaml` 只持有全局样式词汇与 token，并全量生成 CSS；每个 widget、字段控件与字段展示的 `renders`（`component`/`tag`/`attrs`/`props`/`slots`/`variants`）、结构（`props`/`triggers`）与视觉配方同条目，在 `contracts/_meta/_widgets.yaml` 的对应一级分组中，只引用 `_styles` 的 `primitives.*`/`semantics.*`/`brands.*`/`vocabularies`。`renders.component` 是 PascalCase Vue 组件名；纯 attrs 型 widget 使用 `component: GenericWidget` + `tag` + `attrs: true`，`gen_widgets` 生成 `widgetRenderers`/`widgetTags`，`gen_pages` 只按该映射与标签渲染；结构性变体（flex direction、button shape/width、table view、drawer side）用 `renders.variants` 声明 variant → 组件，`gen_widgets` 据此生成结构组件。字段条目用 `placements: [field_control]` / `[field_render]` 声明，不参与页面放置。
7. **运行时接口固定**：主题写 `data-theme`，品牌写 `data-brand`；默认值来自 `themes.default` / `brands.default`。

---

## 1. 读

- `contracts/_meta/README.md`
- `contracts/_meta/_styles.yaml`（基础值、语义、品牌、主题、属性词汇、字段控件/展示配方、规则）
- `contracts/_meta/_widgets.yaml`（widget、slot、variant 与组件配方的唯一注册表；一级分组 page/layout/...）
- `contracts/_meta/_widgets.yaml`（字段控件/展示条目：`placements: [field_control]` / `[field_render]`）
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
| 组件视觉 | `_widgets.<group>.<widget>`；结构字段 `$description`/`variants` 与视觉字段 `base`/`parts`/`sizes` 同条目；非 default 的 style 变体必须有非空 `properties`/`states`，纯行为变体在 variant 内标 `effect: behavior` 且不声明样式 |
| 响应式覆盖 | `_widgets.<group>.<widget>.responsive.<breakpoint>`；断点来自 `semantics.breakpoint.*` |
| 组件尺寸 | recipe 的 `sizes` 与 part `sizes` 是唯一来源；页面 `props.size`/`density` 由生成器/组件读取，不再在 `_widgets` 重复声明 props 枚举 |
| 网格列数 | `_widgets.layout.grid` 的 `grid-columns`（auto/1/2/3/4） |
| 图表系列色 | `semantics.color.chart.1-8` 由 Chart 组件通过 CSS 变量消费；`_styles.yaml` 全量生成 |
| 组件内部结构（表头 / 行 / 页码 / 对话框头尾 / 头像图片） | `_widgets.<group>.<widget>.parts`，selector 只允许简单后代选择器；Teleport 部件需把 base 类放在 portal 根上 |
| 输入控件 | `_widgets.input.<control>`（`placements: [field_control]` + `applies_to` 映射；不参与页面放置）；`gen_styles` 生成 `design-system.json` 的 `fields.controls`，`gen_pages` 按 `applies_to` 选择字段控件 |
| 字段展示模式（badge / code / link / date…） | `_widgets.display.<render>`（`placements: [field_render]`）；页面字段只声明 `type/nullable/edit`，不声明展示模式 |
| 文本样式 | `semantics.typography.*` |
| 对比度 / 焦点 / 目标尺寸 / 动效降级 | `a11y.*` |

新增 widget 的顺序：在 `_widgets.yaml` 对应一级分组下增加 widget 条目，写 `$description`、`renders`、视觉字段 `base`/`parts`/`sizes`/`responsive`，页面条目还要写 `props`/`triggers`，并在 `variants` 映射中声明 name/effect/axis 与样式；结构性变体额外写 `renders.variants`（variant key → PascalCase 组件名，button 用 `shape:width` 组合 key）。`renders.component` 不复用其他 widget 的具体组件名；没有真实组件时用 `GenericWidget` + `tag`/`attrs`，不再生成同名包装组件。字段必须被该条目的 `placements` 分节支持：纯 `field_render` 条目只写 `base`，`field_control` 条目不写 `variants`/`sizes`/`responsive`/`loading`；`focus`/`disabled`/`loading` 需要至少一个 variant。checker 会校验 renders.component/variants 组件导出存在，并校验 renders.props/slots 与真实组件接口一致、引用存在性、悬空项、required_states 与字段分节；`effect: behavior` 只允许 checker 白名单内的组件行为，新增行为变体必须同步实现并登记。

新增字段配方的顺序：控件放 `_widgets.input.<name>`，写 `placements: [field_control]` 与 `applies_to`；展示放 `_widgets.display.<name>`，写 `placements: [field_render]`；页面字段不再声明 `render`，展示模式由实现按类型/语义选择。`applies_to` 同时被 `gen_styles`（`fields.controls`）与 `gen_pages`（`fieldControlComponents`）消费；新增 kind 后页面生成器会自动使用对应控件。字段条目与页面 widget 共用 `base`/`states`/`parts`，但页面放置检查会拒绝不含 `page` placement 的条目；不要恢复 `commons` 命名空间。

新增配方属性的顺序：先在 `vocabularies.properties` 声明 `css` 与取值域（`kind: color` / `keywords` / `values`），再在 recipe 使用；生成器会按同一份词汇输出 CSS。新增交互状态的顺序：先在 `vocabularies.states` 声明 `{base}` selector，再在 recipe 使用。

新增品牌的顺序：在 `brands` 下补 primary/secondary/accent 三组 50-950 档位；`on` 自动计算；主题的 `brand_stops` 决定每个明暗模式使用哪一档；`make contract-check` 会按全部主题×品牌重算对比度。

> 页面不是独立 widget：`feature.pages.page` 声明名称、参数与页面状态；挂载形态由调用方决定；`ui` 是页面骨架，槽位固定为 header/footer/nav/aside/body，widget 直接内联在槽位中；`gen_pages` 按固定槽位顺序渲染。页面 widget 条目用 `props`/`triggers` 声明实例白名单；页面不声明样式，只选择 widget 与 variant。

多轴变体：`_widgets.variants[].axis` 声明变体所属轴，省略按 `style`；`default` 所在轴是该 widget 的主轴。页面实例用 `variant` 选主轴，用 `variants` 选其余轴，同一轴只能选一个值：

```yaml
- id: row
  widget: flex
  variant: row
  variants: { align: between, wrap: wrap }
```

结构性轴（flex direction、button shape/width、table view/size、drawer side）由 `_widgets.renders.variants` 映射到固定组件：`FlexRow`/`FlexColumn`/`FlexCol`、`IconButton`/`BlockButton`、`TableList`/`TableTree`、`DrawerRight`；`gen_widgets` 从该映射生成组件，不再硬编码名字。`gen_pages` 消费已知副轴：button 的 `shape`/`width`、flex 的 `align`/`wrap`、table 的 `size`；table 渲染 `fields`/`data`/`row_actions`，flex 渲染 `widgets` 子项并消费主轴/副轴，drawer 只渲染自身；嵌套只允许 flex 容器。`button shape: icon` 必须在页面 props 声明 `icon`（文本字形/emoji），生成器会补 `aria-label`；缺失时直接失败。未知副轴直接让生成失败，不再静默丢弃。checker 会拒绝把副轴值写进 `variant`、把主轴值写进 `variants`，或声明未注册的轴/值。

---

## 3. 审计口径

- 颜色角色必须被 `_widgets` 的组件/字段配方 / `a11y` 消费；**主题覆盖不算消费**。
- `selection` / `overlay.scrim` / `focus.ring-offset` / `chart.*` 是供实现层直接消费的公共 baseline，不强制出现在 recipe 中。
- `primitives` 是内部原始值词汇表，允许 `semantics` 与契约内部配方引用；不要求逐项被 recipe 消费，删除未使用的值会削弱设计系统，不视为清理。
- `_widgets` 每个条目必须声明 `renders.component`；纯 attrs 型用 `GenericWidget` + `tag` + `attrs`；结构性变体声明 `renders.variants`；`gen_widgets` 生成 `widgetRenderers`/`widgetTags` 与结构组件，`gen_pages` 只按该注册表渲染，禁止在生成器里恢复组件名硬编码。
- `semantics` 只放角色：`color` 引用 `primitives.color.*`/`brand.*`，`text` 引用 `primitives.font.*`，其余角色引用对应的 `primitives.*`；语义层不复制数值尺度。
- 外部实现只消费 `semantics` 变量与 `_widgets` 的组件/字段配方生成的 `ui-*` 类；`--primitive-*` 与 `--brand-*` 是内部产物，`apps/web` 源码引用会被 `make lint-web-styles` 拒绝。
- `ui-*` 类是封闭词汇：`ui-<widget>--<variant|size>`、`ui-text-*`、`ui-render-*` 必须能在 `_widgets`/`_styles.yaml` 中找到；`ui-flex--row/column` 与 `ui-grid--two/three/four` 的确定性结果由 recipe 生成，`apps/web/admin/src` 页面实现中的裸 `flex-col`/`grid-cols-2/3/4` 会被 `make lint-web-styles` 拒绝。
- `_widgets` 的一级分组顺序必须固定为 page/layout/navigation/input/display/feedback/action；`semantics.typography` 与 `_widgets.input`/`_widgets.display` 的字段条目顺序由顺序稳定性测试锁定。
- `_styles` 的 `parts.selector` 对已实现组件必须使用 `[data-part=...]`，ui-kit 组件输出对应 `data-part`，由 `TestStylePartsBindDOM` 校验。
- `_widgets` 条目字段按使用面分节：page 条目支持 `base`/`focus`/`disabled`/`loading`/`sizes`/`responsive`/`parts`/`variants`；`renders` 支持 `component`/`tag`/`attrs`/`props`/`slots`/`variants`；`field_control` 条目支持 `base`/`focus`/`disabled`/`states`/`parts`/`applies_to`；`field_render` 条目只支持 `base`；`checker` 会拒绝生成器不消费的字段，`focus`/`disabled`/`loading` 在没有 variant 时也会被拒绝。
- 页面骨架由 `feature.pages.ui` 的五个槽位表达；槽位固定、body 非空、widget ID 全页唯一，不参与样式生成。
- `_widgets` 不声明槽位；页面 widget 是五个槽位的顶层实例，`container: {scroll, overflow, stretch, items: [{id, layout}]}` + `children` 可以嵌套子 widget（items 与 children 一一对应），其余 widget 不得嵌套。ui-kit 组件的 variant/size 联合类型与 `_widgets` 的变体/recipe sizes 由 `TestUIKitVariantUnionsMatchContract` 对账。
- 多轴 widget 的 `variant` 只选主轴，其余轴写在 `variants`；主轴由 `default` 变体所在 `axis` 决定。`checkWidgetVariantSelection` 拒绝轴错位。
- `field_styles`/`commons` 已移除；字段控件在 `_widgets.input.*`，用 `placements: [field_control]` + `applies_to` 表达映射，`hidden` 不进入映射；字段展示在 `_widgets.display.*`，用 `placements: [field_render]`。
- 不含 `page` placement 的条目不是页面 widget：`page-widget-shape` 拒绝把它们放进 `ui` 槽位。
- `design-system.json` 的公共面是 `semantics` / `typography` / `widgets` / `fields` / `themes`；`widgets` 只导出样式数据，`feature.pages.ui` 槽位、variant 的 `axis`/`effect` 与 behavior 变体属于结构，不进入导出；`primitives` / `brands` 在 `$internal`，外部不得消费。`themes` 只输出 `color_scheme` 与 `brand_stops`，消费端按 `$meta.resolution` 用 `$internal` + `semantics_overrides` + `brand_stops` 解析，不在生成物里预展开每个主题×品牌的完整取值。

## 4. 校验

```bash
make contract-check       # 值层 / 语义角色 / 品牌 / 属性词汇 / 引用 / 主题 / 配方 / 键消费者 / 覆盖率 / 对比度 / a11y
make lint-web-styles      # 实现层：禁止裸色值、任意 Tailwind 值、primitives/brands 内部变量、未登记 ui-* 类与裸布局方向/列数
make gen-styles           # 生成 design-system.json / theme.css / styles.md / style-preview.html
make gen-styles-check     # 生成物是否最新
make gen-widgets          # _widgets.renders → ui-kit/generated/renderers.ts + 结构组件
make gen-widgets-check    # renders 注册表是否最新
make gen-pages            # widgetRenderers → 生成页面
make gen-pages-check      # 生成页面是否最新
make gen-rule-tests       # 规则 → 测试映射（改 rules 后）
make gen-rule-tests-check # 映射是否最新
make gen-pages-coverage   # 页面 widget 声明 vs gen_pages renders 硬覆盖闸门
make typecheck            # 前端类型检查（含 widgetRenderers）
make test-tools           # checker 单测
make check-docs           # 文档链接
```

---

## 5. 验收

- [ ] 所有引用可解析，无环，无跨层引用
- [ ] 每个品牌都有 primary/secondary/accent 三组 50-950 全档位；`on` / `on-hover` / `on-active` 由对比度派生；`semantics.color` 只引用 `primitives.color.*` 或 `brand.*`，`brand.*` 允许 `semantics` 与契约内部配方引用
- [ ] `semantics.space/radius` 只引用 `primitives.*`；`semantics.typography` 引用 `semantics.text.*` 或 `primitives.font.*`
- [ ] `widgets` / `fields` / `a11y` 可以引用 `semantics.*`、`primitives.*`、`brands.*`；`themes` 不参与路径引用；`apps/web` 源码只出现 `semantics` 变量与 `ui-*` 类，不出现 `--primitive-*` / `--brand-*`
- [ ] 每个主题都有 `color_scheme` 与完整 `brand_stops`；非默认主题完整覆盖固定颜色角色，品牌角色不写覆盖
- [ ] 每个配方属性都在 `vocabularies.properties` 中声明；每个状态都在 `vocabularies.states` 中声明
- [ ] `make lint-web-styles` 通过（无裸色值、无任意 Tailwind 值、无未登记 `ui-*` 类、无裸布局方向/列数）
- [ ] 每个 `_widgets.yaml` widget 只属于一个一级分组，分组名在固定集合内，且 `page` 属于 `page` 组
- [ ] 每个 `_widgets.yaml` widget 条目有 `$description`/`renders`/`base`；renders.component 是 Vue 组件名并由 ui-kit 导出（GenericWidget 共享）；variant 的 effect/axis 合法，behavior 变体不声明 properties/states
- [ ] `contracts/features/widgets.yaml` 按 `_widgets` 全量列出 `group.widget → 完整 widget 路径 list`，不重复 `_widgets` 定义；路径与页面 `ui` 精确一致，未使用为空列表
- [ ] 每个 variant 都有 `properties` 映射；非 default 的 style 变体至少有一个属性/状态；behavior 变体已显式标注
- [ ] `apps/web` 中没有未登记的 `ui-*` 变体/尺寸类，也没有裸 `flex-col`/`grid-cols-2/3/4` 绕过 `flex`/`grid` 变体
- [ ] 每个 part 有 `selector`，且 selector 不逃逸成全局选择器
- [ ] 每个生成页只使用 `gen_pages` 支持的页面 widget（`page-renderer`）；`make gen-pages-coverage` 对未归类条目直接失败（当前 46/46，已接入 `gen-check-core`/`doctor`）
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
| 新增 variant 只改样式值 | 结构/样式同条目，缺 `$description` 或 effect/axis 非法会报错 | 在 `_widgets.yaml` 的 `variants` 映射中补完整条目 |
| style 变体只写 name/description | checker 报 `style-variant` 无属性/状态 | 补 `properties`/`states`，或标 `effect: behavior` 且不声明样式 |
| 用空 `properties` 冒充样式变体 | checker 报 `style-variant` | 纯行为变体显式标 `effect: behavior` |
| 用 `flex-col` / `grid-cols-3` 实现变体 | `make lint-web-styles` 报裸布局工具 | 用 `ui-flex--column` / `ui-grid--three` |
| 写 `ui-flex--primary` 等未登记变体 | `make lint-web-styles` 报未登记类 | 回到 `_widgets.yaml` / `_styles.yaml` 补 variant |
| 为了让对比度通过而调低 `min` | 无障碍闸门失效 | 调整颜色，不降低阈值 |
| 在 `semantics` 里加 `font.size.xs` 这类数值别名 | 语义层退化成第二份尺度表 | 数值放 `primitives.*`；语义层只放角色 |
| 把 `commons` 或 `widgets` 整体塞进 `semantics` | 语义层同时承担值、角色和组件状态 | 文本排版进 `semantics.typography`；字段控件/展示配方按语义分组进 `_widgets.input`/`_widgets.display`；组件配方留各自 widget 分组 |
| 把像素坐标写进 recipe | 制造不可验证的假精度 | 坐标属于页面布局实现，不进契约 |
