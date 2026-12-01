# ADR 0012：一个 widget 注册表，用 placements 表达字段使用面

- 状态：已采纳
- 日期：2026-11-30
- 关联：`contracts/_meta/_styles.yaml`、`contracts/_meta/_widgets.yaml`、`contracts/_meta/feature.pages.yaml`、`docs/adr/0006-style-contract.md`、`docs/adr/0009-recipe-namespaces.md`、`docs/adr/0011-widget-recipes-in-widget-contract.md`

## 背景

`commons.controls` / `commons.renders` 与 `_widgets` 是两套并行的配方注册表。它们不是不同类型的东西：input/select/badge/text 都是 widget；区别只是使用面不同（页面放置 / 字段控件 / 字段展示）。把使用面编码成文件或命名空间，导致：

- `input` 分组与 `commons.controls.input` 名字冲突；
- `badge` 在两边各有一份；
- 页面、生成器、checker、lint 需要同时读两套查找路径；
- focus/disabled 等共享状态在两边重复。

## 决策

1. `_widgets.yaml` 是唯一的 widget/配方注册表；`_styles.yaml` 只保留 token 与全局约束（primitives/semantics/brands/themes/vocabularies/a11y/rules/sources）。
2. 每个 widget 用 `placements` 声明使用面：
   - `page`：可被 `ui.widgets[].widget` 放置；
   - `field_control`：可被 `ui.fields[].widget` 选择，必须有 `applies_to`；
   - `field_render`：可被 `ui.fields[].render` 选择。
3. `badge` 同时是页面展示与字段展示：一条 `_widgets.display.badge`，`placements: [page, field_render]`，不再复制。
4. 删除 `commons`、`field: control|render`、`render: true` 等临时标记；能力只由 `placements` 表达。
5. 三个选择面查同一张表：
   - 页面放置要求 `placements` 含 `page`；
   - 字段控件要求 `placements` 含 `field_control` 且 `applies_to` 命中枚举；
   - 字段展示要求 `placements` 含 `field_render`。
6. 生成器按 placement 生成类名：`page` 与 `field_control` 生成 `.ui-<name>`，`field_render` 生成 `.ui-render-<name>`，双重身份生成两者。
7. focus ring 由 `a11y.focus` 生成一条公共 `:where(...):focus-visible` 规则；recipe 的 `focus` 只允许声明例外（如 input 的 `border-color`），不得重复 `outline-color/width/offset`。
8. `design-system.json` 不再有 `commons`；字段映射收敛为 `fields.controls` 与 `fields.renders`，值指向 `widgets.input.*` / `widgets.display.*`。

## 条目映射

| 原 `commons` | 新 `_widgets` | placements |
|---|---|---|
| `controls.input` / `textarea` / `select` / `combobox` / `color` / `otp` / `checkbox` / `radio` / `slider` / `rate` / `transfer` / `upload` | `input.<同名>` | `[field_control]` |
| `renders.text` / `code` / `heading` / `relative_time` / `link` / `date` / `boolean` / `image` | `display.<同名>` | `[field_render]` |
| `renders.badge` | `display.badge`（原有条目） | `[page, field_render]` |

## 后果

- 不再有 1:1 的“两个注册表”；只有一张表、三种 placement。
- 页面不能放置 `field_control` / `field_render` 条目；字段不能选择 `page` 容器。
- `applies_to` 仍是字段控件到 `ui.fields[].widget` 的 N:1 映射。
- focus/disabled 等共享状态只保留一份来源；recipe 只写差异。
- 新增字段控件/展示只改 `_widgets` 的 `input` / `display` 分组，不改 `_styles`。

## 验证

```bash
make contract-check
make gen-styles-check
make lint-web-styles
make test-tools
make check-docs
```

## 内容去重（同轮）

注册表模型确定后，删除以下重复条目，不保留别名：

| 原条目 | 处理 | 理由 |
|---|---|---|
| `feedback.sheet` | 删除，保留 `feedback.drawer` | 两者行为、配方和 side 轴完全相同；`sheet` 只是 `drawer` 的类名副本 |
| `feedback.notification` | 删除，保留 `feedback.toast` | `toast` 已有 viewport 定位；`notification` 只是固定定位的 toast 副本 |
| `action.toggle_group` | 删除，保留 `action.button_group` | 容器配方相同；`toggle_group` 的 segmented/default 是 `button_group` 的子集 |
| `display.copy` | 并入 `display.text` | 正文与字段展示是同一文本原语；`text` 增加 `body` / `body_muted` 页面变体，字段展示仍用 base |

未合并的条目：

- `display.avatar` 与 `display.image`：avatar 是带 fallback、尺寸和圆形裁剪的身份容器；image 是字段缩略图。合并会把两种裁剪/占位语义塞进一个 recipe。
- `display.detail.card` 与 `layout.section.card`：card 是可复用的表面皮肤，但 detail/section 是不同容器；它们共享同一组 token，不是重复 widget。

## 页面渲染覆盖

`gen_pages` 的 renderer 清单移到 `scripts/cmd/internal/pages/renderers.go`，由生成器与 checker 共用：

- 有本地 Vue 入口的生成页使用未注册 renderer 的页面 widget 时，`page-renderer` 直接报错；
- `pages.Renderable` 列出 33 个可生成 widget，`pages.LayoutManaged` 列出 13 个由 layout 区域/全局浮层承载的 widget：`section`、`grid`、`divider`、`splitter`、`navbar`、`sidebar`、`page_header`、`button_group`、`toast`、`tooltip`、`popover`、`hover_card`、`dialog`；
- `make gen-pages-coverage` 对未归类条目直接失败；当前 `46/46`，已接入 `gen-check-core` 与 `make doctor`，CI 的 `contracts` job 会执行。
