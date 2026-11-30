# ADR 0007：图表的数据绑定与可访问回退

- 状态：已采纳
- 日期：2026-11-27
- 关联：`contracts/_meta/feature.pages.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/_styles.yaml`、`apps/web/packages/ui-kit/src/Chart.vue`

## 背景

`feature.pages` 的数据消费者最初只有 `table`、`detail`、`pagination`：它们用 `data` 指向页面数据源，用 `fields` 声明同一数据源中的字段。图表无法复用 `fields`：

1. `fields` 是无序集合，不能表达“哪个字段是 x 轴/分类、哪些字段是数值系列”。
2. 让第一个字段隐式为 x、其余为 series，会把顺序语义藏在列表位置里，checker 只能校验字段存在，无法校验角色。
3. 图表画布对屏幕阅读器不可见，必须有数据表回退；这属于组件职责，不是页面契约的样式细节。

## 决策

新增 `chart` widget：

- `data` 指向页面数据源；`x` 是单个分类字段；`series` 是非空、去重的数值字段列表。
- `x` 与 `series` 都必须在本页 `ui.fields` 声明，且必须由 `data` 对应的 service 返回；`x` 不得同时出现在 `series` 中。
- `chart` 消费的 data key 计入页面数据消费；每个 data key 仍必须被至少一个 table/detail/pagination/chart 消费。
- `variant` 只选择图表类型（default/line/bar/area/pie）；具体高度由 `widgets.display.chart` 的 `size.chart.height` 决定。
- `dashboard` 页面 variant 要求至少一个 `chart`；指标卡使用 `detail` 的 `stat` 变体组合，不新增数据消费者。
- 实现使用 Chart.js，只注册 line/bar/pie 所需控制器与元素；画布设置 `aria-hidden`，同一组件渲染 `sr-only` 数据表作为可访问回退。
- 系列色使用 `color.chart.1-8`；前 3 系列跟随品牌 primary/secondary/accent，后 5 系列使用固定 `primitives.color.chart.*`。chart 组件通过 CSS 变量消费，`_styles.yaml` 全量生成这些变量，并监听 `data-theme` / `data-brand` 在主题或品牌切换后重读颜色。

## 否决

- **用 `fields` 顺序约定 x/series**：角色不可验证，AI 与实现都容易把顺序写反。
- **为 chart 单独维护第二套数据源/参数**：会与 `data` 的 operation/params 绑定漂移。
- **只渲染 canvas、不做数据表回退**：屏幕阅读器与键盘用户无法获取图表数据。
- **把 chart 做成 table/detail 的变体**：语义与数据角色不同，checker 无法表达 x/series。
