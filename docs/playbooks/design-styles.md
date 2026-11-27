---
name: design-styles
description: 修改设计令牌、语义样式、组件配方、主题与无障碍约束（_meta/_styles.yaml）
targets: [opencode, claude, cursor]
---

# 修改设计样式

> 适用：颜色、字体、间距、尺寸、圆角、边框、阴影、动效、断点、层级、主题、组件配方、对比度。
> 不适用：页面结构（改 `feature.pages`）、业务文案（改 `pages.copy`）、像素级布局（不属于契约）。

## 术语

- **design token（设计令牌）**：设计系统里“具名的设计决策”（颜色、间距、圆角等），与 auth token（登录令牌）无关；W3C DTCG、Salesforce、Material、Primer、Ant Design、PrimeVue 都用这个术语。
- 契约顶层 `primitives` 是 **primitive tokens**（原始值）；`semantic` 是 **semantic tokens**（主题角色）；`recipes` 是组件 token 映射。
- 包名 `design-tokens` 与 `design-tokens.json` 保留行业名称；契约内部不再用泛化的 `tokens` 键，避免和登录令牌混淆。


---

## 0. 硬前提

1. **页面契约不声明样式**。页面只选择 widget 与 variant；视觉由 `_meta/_styles.yaml` 的 recipe 决定。
2. **三层单向依赖**：`primitive`（原始值）→ `semantic`（主题角色）→ `recipe`（组件映射）。禁止跨层引用。
3. **任何颜色、尺寸、动效值都必须先成为 token**；recipe / control 里禁止字面量。
4. **生成物禁止手改**：`apps/web/packages/design-tokens/{theme.css,design-tokens.json}`、`docs/contracts/generated/styles.md`、`docs/contracts/generated/style-preview.html`。
5. **样式表是唯一值源**：`contracts/_meta/_styles.yaml`；项目采用哪些项由 `contracts/features/styles.yaml` 声明，未采用项不进入生成物，也不得被实现引用。

---

## 1. 读

- `contracts/_meta/README.md`
- `contracts/_meta/_styles.yaml`（字段、层级、规则）
- `contracts/_meta/_widgets.yaml`（widget 与 variant 的唯一注册表）
- `contracts/_meta/feature.styles.yaml`（采用清单字段规范与规则）
- `contracts/features/styles.yaml`（项目采用清单；未列出的项不得被实现引用）
- `contracts/_meta/feature.pages.yaml`（`ui.fields[].widget` 的输入控件枚举）
- `docs/adr/0006-style-contract.md`（决策与否决方案）

---

## 2. 改

| 要改什么 | 改哪里 |
|---|---|
| 项目采用哪些 token / widget / control / render / text_style | `contracts/features/styles.yaml`；只引用不定义值 |
| 原始色板 / 字号 / 间距 / 圆角 / 阴影 / 动效 | `primitives.<type>.*` |
| 主题角色（surface / text / border / action / feedback） | `semantic.color.*`，值必须是引用 |
| 亮色 / 暗色 / 高对比度 / 高对比度暗色覆盖 | `themes.*.overrides` |
| 组件视觉 | `recipes.<widget>`，variant 必须与 `_widgets.yaml` 完全一致 |
| 网格列数 | `recipes.grid` 的 `grid-columns`（auto/1/2/3/4）；auto 使用 `size.grid.min` 自适应 |
| 图表系列色 | `semantic.color.chart.1-8` 由 Chart 组件通过 CSS 变量消费；采用 `chart` widget 时计入采用闭包 |
| 组件内部结构（表头 / 行 / 页码 / 对话框头尾） | `recipes.<widget>.parts`，selector 只允许简单后代选择器 |
| 输入控件 | `controls.*` + `field_controls`（列表项 `{ widget, control }`） |
| 字段展示模式（badge / code / link / date…） | `field_renders.*`，键必须与 `feature.pages.ui.fields[].render` 一致 |
| 文本样式 | `text_styles.*` |
| 对比度 / 焦点 / 目标尺寸 / 动效降级 | `a11y.*` |

新增 widget 的顺序：先在 `_widgets.yaml` 的对应 group 注册，再补 `recipes.<widget>`；新增 variant 的顺序：先改 `_widgets.yaml`，再补 recipe variant。checker 会双向对账。

> 页面模板不是独立 widget 类型：`page` 是唯一根节点，模板在 `_widgets.yaml` 的 `templates` 登记 requires/forbids，由 `feature.pages.template` 引用；注册表只登记可复用的积木与组合约束。

---

## 3. 校验

```bash
make contract-check       # token / 引用 / 主题 / 配方 / 覆盖率 / 对比度 / a11y
make lint-web-styles      # 实现层：禁止裸色值与任意 Tailwind 值
make gen-styles           # 生成 design-tokens.json / theme.css / styles.md / style-preview.html
make gen-styles-check     # 生成物是否最新
make gen-rule-tests       # 规则 → 测试映射（改 rules 后）
make gen-rule-tests-check # 映射是否最新
make test-tools           # checker 单测
make check-docs           # 文档链接
```

---

## 4. 验收

- [ ] 所有 token 引用可解析，无环，无跨层引用
- [ ] `make lint-web-styles` 通过（Vue/TS/CSS 无裸色值、无任意 Tailwind 值）
- [ ] 每个 `_widgets.yaml` widget 只属于一个 group，group 名在固定集合内，且 `page` 属于 `page` 组
- [ ] 每个 `_widgets.yaml` widget 有 recipe，variant 集合完全一致
- [ ] 每个 part 有 `selector`，且 selector 不逃逸成全局选择器
- [ ] 每个 `ui.fields[].widget` 在 `field_controls` 中有 control 或 `none`
- [ ] 每个 `ui.fields[].render` 在 `field_renders` 中有对应配方
- [ ] 所有正文对比度 ≥ 4.5，UI 边界与焦点 ≥ 3.0（WCAG AA）
- [ ] 目标尺寸 ≥ 24px，焦点可见，`prefers-reduced-motion` 时动效为 0ms
- [ ] `make gen-styles-check` 无 diff
- [ ] 若改了视觉语义，同步 `docs/contracts/generated/styles.md` 的阅读结论

---

## 5. 常见错误

| 错误 | 后果 | 正确做法 |
|---|---|---|
| 在 recipe 里写 `#2563eb` | 暗色主题失效，无法审计 | 先建 token，再引用 |
| recipe 直接引用 primitive 颜色 | 暗色主题不生效 | 引用 `semantic.color.*` |
| 页面里加 `class="mt-3 text-red-500"` | `make lint-web-styles` 报错；风格漂移 | 用 widget variant；缺口回到 recipe |
| 在 Vue 里写 `bg-[#fff]` / `w-[13px]` | 实现层扫描失败 | 用语义类或 token 工具类 |
| 内联 `style="width: 240px"` / `:style="{ width: '13px' }"` | 实现层扫描失败 | 用 token 间距/尺寸类或 CSS 变量 |
| 只改 `theme.css` | 下次生成被覆盖 | 改 `_styles.yaml` 后重新生成 |
| 使用清单外的 token/类 | `make lint-web-styles` 失败；生成物不含该变量 | 先加入 `features/styles.yaml`，并补 checker 闭包 |
| 新增 variant 只改 recipe | checker 报未注册 variant | 先改 `_widgets.yaml` |
| 为了让对比度通过而调低 `min` | 无障碍闸门失效 | 调整颜色，不降低阈值 |
| 把像素坐标写进 recipe | 制造不可验证的假精度 | 坐标属于页面布局实现，不进契约 |
