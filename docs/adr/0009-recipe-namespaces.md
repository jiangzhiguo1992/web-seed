# ADR 0009：按用途拆分 widgets / typography / commons

- 状态：已采纳；组件配方的归属由 ADR 0011 修订（widget recipes 移入 `_widgets.yaml`）
> 状态说明：本 ADR 的 `commons` 命名空间已由 ADR 0012 移除；字段控件/展示现在位于 `_widgets.yaml` 的 `input`/`display` 分组。
- 日期：2026-11-28（2026-11-30 修订）
- 关联：`contracts/_meta/_styles.yaml`、`contracts/_meta/_widgets.yaml`、`docs/adr/0006-style-contract.md`、`docs/adr/0008-page-widget-renderer.md`

## 背景

`_styles.yaml` 曾经把四类配方合并成一个 `recipes`，键为 `<kind>.<name>`：

- `widget.*`：49 个 widget 配方；
- `control.*`：12 个输入控件配方；
- `render.*`：9 个字段展示配方；
- `text.*`：10 个文本排版配方。

合并后的问题：

- 通用配方（text/control/render）和 widget 专属配方混在一张大表里，阅读时需要靠前缀区分；
- widget 配方是扁平字母序，和 `_widgets.yaml` 的 `groups` 分类完全脱节；
- `_widgets.groups` 与 `_styles` 的 widget 集合没有结构上的对应关系，容易出现单边悬空；
- `commons.controls.*.applies_to` 已经足够表达字段映射，不需要额外的 `field_styles`。

## 决策 1：widgets 与字段配方分离

`_styles.yaml` 按用途分区：`primitives` / `semantics` / `brands` / `themes` / `vocabularies` 是原始值、角色与约束层，配方分为 `widgets` 与 `commons`，文本排版归入 `semantics.typography`：

```yaml
semantics:
  typography:
    display: {...}
    body: {...}
widgets:
  page:
    page: {...}
  layout:
    section: {...}
    grid: {...}
  ...
commons:
  controls:
    input:
      applies_to: [...]
      ...
  renders:
    text: {...}
    badge: {...}
```

拆分标准是**归属**：

| 区域 | 归属 | 是否通用 |
|---|---|---|
| `widgets` | 某个 widget 的完整视觉配方 | 否，必须与 `_widgets` 一一对应 |
| `semantics.typography` | 跨组件文本排版角色 | 是，被多个 widget 共享 |
| `commons.controls` | 输入控件视觉 | 是，被 form/field 等共享 |
| `commons.renders` | 字段展示模式 | 是，被 table/detail/field 共享 |

`themes`、`brands`、`semantics`、`primitives`、`vocabularies`、`a11y`、`widgets`、`commons` 保持独立：`primitives` 是内部原始值，`brands`/`themes` 是品牌与解析上下文，`semantics` 是唯一公共值层，`vocabularies` 是属性词汇，`a11y` 是全局约束。

`commons` 只保留字段级配方（`controls` / `renders`）；文本排版归入 `semantics.typography`。这不是把配方合并进语义层，而是按“语义角色 / 字段配方 / 组件配方”三种职责落位。

## 决策 2：`widgets` 分组必须与 `_widgets` 一致

`_styles.widgets` 的键就是 `_widgets.groups` 的组名：

```yaml
widgets:
  page:
    page: {...}
  layout:
    section: {...}
    grid: {...}
    flex: {...}
    divider: {...}
    splitter: {...}
  ...
```

规则：

- 组名顺序与集合完全一致，不能多、不能少、不能换序；
- 每组内的 widget 名集合完全一致，不能多、不能少；
- 每个配方的 `widget` 字段必须等于键名；
- 每个配方的 variant 集合必须与 `_widgets` 的 variants 完全一致；
- `_widgets` 的每个 widget 必须有且仅有一个配方。

这样 `_widgets` 是 widget 分类的唯一来源，`_styles` 只是按同一分类承载视觉实现，不再维护第二套分类。

## 决策 3：typography / controls / renders 独立

这三个区域是通用样式，不绑定单个 widget：

- `semantics.typography`：字号、行高、字重、字距组合，生成 `ui-text-*`；
- `commons.controls`：输入控件配方，`applies_to` 把 `ui.fields[].widget` 映射到控件；
- `commons.renders`：字段展示配方，由 `ui.fields[].render` 引用。

`commons.controls.*.applies_to` 的规则：

- 每个 `ui.fields[].widget` 必须被恰好一个控件映射；
- `hidden` 是唯一例外，不进入 `applies_to`，隐式视为 `none`；
- 不新增 `control.hidden`，避免给不可见字段伪造视觉配方。

## 决策 4：引用使用完整区域前缀

`_widgets.yaml` 的 `styles` 引用：

```yaml
styles:
  recipe: widgets.table
  texts: [ semantics.typography.body-sm, semantics.typography.caption ]
  field:
    controls: [ commons.controls.input, commons.controls.select ]
    renders: [ commons.renders.text, commons.renders.badge ]
```

checker 校验：

- `commons` 与 `widgets` 是契约内部配方，可以引用 `semantics.*`、`primitives.*`、`brands.*`；`themes` 只做解析上下文，不参与路径引用；外部实现只能引用 `semantics` 与 `ui-*`；
- `styles.recipe` 必须是 `widgets.<当前 widget 名>`；
- `texts` 必须是 `semantics.typography.*`；
- `field.controls` 必须是 `commons.controls.*`；
- `field.renders` 必须是 `commons.renders.*`；
- 同一 widget 内引用不得重复，跨 widget 共享允许；
- `widgets` 与 `commons` 各配方必须被至少一个 widget 引用，不能悬空。

## 影响

- `_styles.yaml` 顶层：`primitives`、`semantics`、`brands`、`themes`、`vocabularies`、`widgets`、`commons`、`a11y`。
- `_widgets.yaml` 的 `styles` 引用改为完整区域 ID；`styles.texts` 取代旧的 `styles.text_styles`。
- checker 增加 `widgets` 分组与成员的双向对账；其余区域做引用存在性与全覆盖检查。
- `gen_styles` 按区域生成 class：
  - `widgets.*` → `.ui-*`
  - `commons.controls.*` → `.ui-*`
  - `commons.renders.*` → `.ui-render-*`
  - `semantics.typography.*` → `.ui-text-*`
- `design-system.json` 输出 `semantics`、`typography`、`widgets`、`commons`、`themes`（解析上下文，含 `semantics_overrides` 与 `brand_stops`）与派生的 `field_mapping`；`primitives`/`brands` 收进 `$internal`，消费端用 `semantics` + `$internal` + `semantics_overrides` + `brand_stops` 解析，不再预展开每个主题×品牌的完整取值。`$meta.reference_layers` 标明 public/internal/context 与 themes 的依赖。
- 仓内只有 `apps/web/admin/src/style.css` 导入 `theme.css`；`design-system.json` 没有仓内消费者，结构变化不影响仓内构建。

## 备选评审

### 保持统一 `recipes`

否决：合并后通用配方与 widget 专属配方混在同一张表，且无法按 `_widgets.groups` 组织，阅读与对账都更差。

### 让 `commons` 继续承担文本排版

否决：`commons` 只承担字段级配方（控件/展示）；文本排版是语义角色，归入 `semantics.typography`，否则 `commons` 又变成职责混合的容器。

### 把 `widgets` 放在 `_widgets.yaml` 内

否决：`_widgets` 是 widget 注册表，负责类型、槽位、props、事件；把视觉配方放进去会让注册表同时承担样式实现，且页面契约会读取到视觉属性。

### 把 `widgets` 合并进 `semantics`

否决：`semantics` 是值/角色层，`widgets` 是状态 × 变体的组件契约；合并会丢失 `required_states`、variant 对账与 part 覆盖率的落点。

### 保留 `field_styles.mapping`

否决：`commons.controls.*.applies_to` 已经表达同一映射，额外字段只会造成双写；`hidden` 用隐式 `none` 比伪造控件更干净。

## 未决问题

- `semantics.typography` / `commons.controls` / `commons.renders` 是否还需要更细的子分组？当前数量分别是 10/12/9，扁平键已经足够。
- `typography` / `controls` / `renders` 内部是否也要固定顺序？当前不强制，键为扁平映射，顺序不影响语义。
