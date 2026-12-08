# ADR 0022：widget renders 进契约与全局使用注册表

- 状态：已采纳
- 日期：2026-12-08（同日修订：`renderer` 进 `_widgets`；`feature.widgets` 改为全量分组镜像；二次修订：`variant_components`、组件清单与生成器写回；三次修订：`renders` 收拢、GenericWidget、props/slots 对账）
- 关联：`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.widgets.yaml`、`contracts/features/widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`scripts/cmd/gen_widgets`、`scripts/cmd/gen_pages`、`scripts/cmd/gen_widget_usage`

## 背景

`_widgets.yaml` 是页面组件的封闭词汇表与视觉配方注册表，但“条目由哪个 Vue 组件实现”只存在于 `gen_pages` 的 switch、`gen_widgets` 的结构组件清单和 ui-kit 的导出中。契约 YAML 是第一真相源，脚本与生成器不应各自维护一份隐式的 widget→组件映射。

同时，页面实际使用哪些 widget 只能逐页扫描；`_widgets` 有 60 个条目，仅 13 个被当前页面使用，需要一份全量、可统计的注册表。

进一步地，一个 widget 只声明一个组件不足以描述变体结构差异：`layout.flex` 的 row/column/col 分别落到 `FlexRow`/`FlexColumn`/`FlexCol`，`action.button` 的 shape×width 落到四个按钮组件，`display.table` 的 list/tree 落到 `TableList`/`TableTree`，`feedback.drawer` 四个方向落到四个抽屉组件。只写 `FlexWidget` 会让“variant → 实际组件”继续留在 `gen_widgets` 的硬编码里。

## 决策

### 1. `_widgets` 每个条目声明 `renders`

```yaml
button:
  $description: "动作按钮；variant 决定语义层级，size 决定密度。"
  renders:
    component: ButtonWidget
    props:
      label: slot:default
      icon: slot:default
      size: size
    slots: [ default ]
    variants:
      "default:default": TextButton
      "icon:default": IconButton
      "default:block": BlockButton
      "icon:block": IconBlockButton
  placements: [ page ]
```

`renders` 收拢所有 render 相关字段：

- `component`：PascalCase Vue 组件名；具体组件全局唯一，`GenericWidget` 可被多个 widget 共享。
- `tag` + `attrs: true`：仅 `GenericWidget` 使用；`tag` 是根标签，`attrs` 表示页面属性直接透传。
- `props`：页面属性 → 组件 prop 或 `slot:<name>` 的映射；每个 `_widgets.props` 键都必须有映射（`GenericWidget` 由 `attrs` 覆盖）。
- `slots`：该 widget 使用的 slot；`*` 表示组件接受动态 slot。
- `variants`：结构性变体 → 组件；未声明的变体回退到 `component`。

规则：

1. `gen_widgets` 从 `renders` 生成 `apps/web/packages/ui-kit/src/generated/renderers.ts` 的 `widgetRenderers`（widget → component）与 `widgetTags`（GenericWidget 的根标签），并生成 `GenericWidget`。
2. `gen_pages` 只按 `widgetRenderers`/`widgetTags` 渲染；`renderWidget(widget, attrs, children)` 在需要时注入 `as: tag`。
3. `checkWidgetRenderers` 校验 component/variant 都由 ui-kit 导出；`checkWidgetRenders` 校验 `renders.props`/`slots` 与真实组件的 `defineProps`/slot 一致。
4. `GenericWidget` 让 40 个纯 attrs 型 widget 共用同一个组件；根标签由 `renders.tag` 保持，不再生成 40 个同名包装组件。

### 2. `feature.widgets` 全量镜像 `_widgets`

`contracts/features/widgets.yaml` 按 `_widgets` 的组顺序与条目顺序全量列出 60 个 widget：

```yaml
widgets:
  layout:
    $description: "..."
    flex:
      $description: "..."
      renders:
        component: FlexWidget
        slots: [ default ]
        variants:
          default: FlexRow
          row: FlexRow
          column: FlexColumn
          col: FlexCol
      placements: [ page ]
      variants: [ default, row, column, col, wrap, between, center, start, end ]
      used_variants: [ column ]
      pages:
        - feature.pages.not_found
```

规则：

1. 组顺序、组 `$description`、条目顺序、条目 `$description`、`renders`、`placements`、`variants` 必须与 `_widgets` 完全一致；未使用条目也列出，`used_variants/pages` 为空。
2. `pages` / `used_variants` 必须与页面 `ui` 的实际引用精确相等；不得登记不存在的页面或未声明的变体。
3. `contract-check` 双向核对 `_widgets` 与页面；`feature.widgets` 是使用统计与 renders 的单一可读入口。

### 3. 字段都必须被消费

- `renders.component` 被 `gen_widgets`、`gen_pages`、`checkWidgetRenderers` 消费。
- `renders.tag`/`renders.attrs` 被 `GenericWidget` 与 `gen_pages` 消费。
- `renders.props`/`renders.slots` 被 `checkWidgetRenders` 与 `gen_pages` 消费。
- `renders.variants` 被 `gen_widgets` 的结构组件生成、`checkWidgetRenderers` 与 `widget-component-registry` 消费。
- `placements` 被页面放置、字段控件/展示选择与 checker 消费。
- `variants` 被页面变体解析、`gen_widgets` 结构组件与 `gen_styles` 配方消费。
- `props`/`triggers` 被页面生成器与 checker 消费。
- `base`/`focus`/`disabled`/`loading`/`sizes`/`responsive`/`parts` 被 `gen_styles` 消费。
- 没有消费方的字段由 `styles.AllowedWidgetFields` 直接拒绝。

### 4. `field_control`/`field_render` 也列出

`feature.widgets` 全量镜像包含 13 个 `field_control` 与 3 个 `field_render` 条目；它们没有页面直接引用，因此 `used_variants/pages` 为空。`display.badge` 增加 `field_render` placement，使枚举字段实际使用的 `Badge` renders 进入契约。

### 5. `renders.variants` 声明结构性变体 → 组件

对于变体会改变实际组件的 widget，`_widgets` 条目在 `renders` 下增加可选 `variants`：

```yaml
flex:
  renders:
    component: FlexWidget
    variants:
      default: FlexRow
      row: FlexRow
      column: FlexColumn
      col: FlexCol
```

- key 是单轴变体值，或 `shape:width` 组合（`action.button`）；value 是 PascalCase Vue 组件名。
- `renders.variants` 必须覆盖该 widget 的结构性变体；未声明的变体回退到 `renders.component`。
- `gen_widgets` 从该字段生成 `flex.ts`/`button.ts`/`table.ts`/`panels.ts` 的组件与映射，不再硬编码组件名。
- `checkWidgetRenderers` 校验 component 与每个 variant 组件都由 ui-kit 导出；`gen_widgets` 缺少映射直接失败。
- 只有 `layout.flex`、`action.button`、`display.table`、`feedback.drawer` 需要该字段；其余 widget 的变体只改样式，不换组件。

### 6. `feature.widgets` 由生成器写回，并登记组件清单

`contracts/features/widgets.yaml` 由 `make gen-widget-usage` 生成：

- 输入是 `contracts/_meta/_widgets.yaml` 与 `contracts/features/pages/*.yaml` 的 `ui`；
- 输出全量 `widgets` 分组、`used_variants`、`pages`，以及 `components` 清单；
- `components` 登记 `apps/web/packages/ui-kit/src/*.vue` 的全部 SFC 与 `generated/*.ts` 的全部导出组件，字段为 `kind`（`sfc|generated`）、`path`、`used_by`（widget ID 列表）；
- `make gen-widget-usage-check` 在 `make gen-check` 中校验生成物最新；`contract-check` 的 `widget-component-registry` 校验 renders.component/variants 组件都已在 `components` 登记、`path` 存在、`used_by` 指向 `_widgets` 条目。

`feature.widgets` 因此同时回答两个问题：哪些 widget 被哪些页面使用，以及 ui-kit 的每个实际组件由哪个 widget/renders 触达。

### 7. 字段控件消费 `applies_to`

`gen_pages` 读取 `_widgets.input.*.applies_to`，把字段类型映射到 `field_control` widget：

- 枚举 → `select`，boolean → `switch`，secret → `password`，`one-time-code` → `otp`；
- 时间戳/date → `input[type=date]`，整数/浮点/小数 → `input[type=number]`；
- `email`/`tel`/`url` → 对应 `input[type]`；
- `checkbox`/`radio`/`color`/`slider`/`textarea` 等 `applies_to` 声明也进入 `fieldControlComponents` 映射；
- 未在 `applies_to` 声明的类型回退到 `text`，不会生成未知组件。

`applies_to` 由此从“design-system 元数据”变成 `gen_pages` 的实际输入。

## 否决方案

- **只列页面实际使用的 widget**：无法统计未使用条目，也无法暴露 renders 是否已实现。
- **在 `gen_pages` 继续硬编码组件映射**：YAML 不是第一真相源，新增 widget 需要改两处。
- **在 `_widgets` 只写 `render` 而由脚本猜组件路径**：名称无法校验，拼写错误会生成匿名包装组件。
- **让 `feature.widgets` 只做生成物、不参与 checker**：统计视角仍会漂移；保留契约形状并在 `contract-check` 对账。
- **登记每个页面实例路径**：80 个实例路径随页面调整频繁漂移；`pages`/`used_variants` 已能表达使用面。

## 后果

- 新增 widget 必须同时写 `renders`；`gen-widgets` 生成注册表，`gen-pages` 消费。
- 结构性变体必须写 `renders.variants`；否则 `gen_widgets` 失败。
- 新增页面/变体后运行 `make gen-widget-usage` 更新 `feature.widgets`；`make gen-check` 会校验生成物。
- 新增 ui-kit 组件后运行 `make gen-widget-usage` 重新登记 `components`；未登记的组件不会阻断构建，但不会被 widget 触达，`widget-component-registry` 只保证已声明的 renders/variants 都可解析。
- 未使用的 widget 仍保留为词汇表，不因“未使用”删除。
- 当前 `_widgets` 60 条、`feature.widgets` 60 条；页面实际使用 13 个 widget、17 个去重变体名、80 个实例；ui-kit 实际组件 40 个（21 SFC + 18 结构性 generated + 1 GenericWidget）。
- `display.badge` 的 `field_render` placement 使 `design-system.json` 的 `fields.renders` 从 3 个变为 4 个。

## 验证

```bash
make gen-widgets
make gen-pages
make gen-styles
make gen-widget-usage
make gen-widgets-check
make gen-pages-check
make gen-styles-check
make gen-widget-usage-check
make contract-check
make test-tools
make typecheck
```
