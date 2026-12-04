# ADR 0011：组件配方并入 `_widgets`，契约只保留硬约束

- 状态：已采纳；2026-12-01 五次修订：`_pages.yaml` 拆为 presentations/layouts，widget 注册表新增 props/triggers，详见 ADR 0013；2026-11-30 二次修订：移除 `groups`/`recipes` 包装层，一级分组直接承载 widget 条目；页面类型移入 `_pages.yaml`；2026-12-01 三次修订：`_pages.yaml` 的页面类型升级为槽位级组件约束；2026-12-01 四次修订：页面引用的 widget 必须已注册且可页面放置，未注册重新成为契约错误
> 状态说明：本 ADR 第 2 条中的 `commons` 已由 ADR 0012 移除；字段控件/展示现在位于 `_widgets.yaml` 的 `input`/`display` 分组。页面类型与 `_pages.yaml` 已由 ADR 0016 删除，页面骨架现由 ADR 0017 的 `feature.pages.page` + `ui` 五槽位承载。
- 日期：2026-11-30
- 关联：`contracts/_meta/_widgets.yaml`、`contracts/_meta/_styles.yaml`、`contracts/_meta/feature.pages.yaml`、`docs/adr/0006-style-contract.md`、`docs/adr/0009-recipe-namespaces.md`

## 背景

组件视觉配方原先放在 `_styles.yaml` 的 `widgets` 区，widget 结构与样式能力声明放在 `_widgets.yaml`，两边通过 `styles.recipe`、`variants` 和分组/成员顺序双向对账。这个拆分带来三类问题：

- `_widgets` 同时承担注册表与“可用样式能力”声明，`texts`/`field.controls`/`field.renders` 只是重复引用，未参与页面校验；
- 每新增一个 style variant 要同时改两个文件，且两个文件的 widget/variant 清单必须手工保持一致；
- 通用 props 形状、slot accepts、widget events、page requires/forbids 属于生成阶段/类型检查/实现层可处理的语法或设计自由，放在契约里形成“声明了但不约束”的假约束。

## 决策

1. `_widgets.yaml` 按 page/layout/navigation/input/display/feedback/action 一级分组；每个 widget 条目同时承载：
   - 结构：`$description`、`variants`（name/effect/axis/description）；
   - 视觉配方：`base`/`focus`/`disabled`/`loading`/`sizes`/`responsive`/`parts`。
2. `_styles.yaml` 只保留全局样式词汇：primitives、semantics、brands、themes、vocabularies、commons、a11y；不再有 per-widget recipes。
3. `_pages.yaml` 持有固定 7 个页面类型（list/detail/form/dashboard/activity/auth/empty，禁止追加）与布局槽位；page 根 variant 从这里选择。
4. 删除以下契约层约束：
   - `props` 形状/必填/枚举/正则/item_fields；
   - `slots[].accepts` 与 widget 级 `accepts`；
   - widget `events` 列表；
   - page variant 的 `requires`/`forbids`。
5. 保留并继续强制：
   - 一级分组固定、widget 名称唯一、slot 名唯一、variant 名/轴/effect；
   - 组件配方只引用 `_styles` 的 primitives/semantics/brands/vocabularies；
   - page 的数据/动作/字段/协议绑定、动作唯一绑定、layout 顶层放置；
   - page 根 variant 必须在 `_pages.yaml` 注册；页面类型进一步约束槽位、槽位级 widget 白名单、必填/禁用 widget 与页面级总数上限。
6. 页面 `ui.widgets[].props` 变为自由 map；其形状由 `gen_pages`、Vue 组件类型与 TypeScript 类型检查负责。

## 后果

- `_styles.yaml` 与 `_widgets.yaml` 不再互相镜像 widget 清单；新增 widget/variant 只改 `_widgets.yaml`。
- 页面可以自由组合 widget 与 props；契约只拦跨引用、数据流和配方一致性。
- `_widgets.yaml` 仍是单一文件、单一真相源；`_styles.yaml` 回到“全局样式词汇”职责。
- 页面类型与页面布局槽位不再和 widget 注册表混在一起，`_pages.yaml` 成为页面层的唯一注册表。
- 未注册 widget、错误 props、事件名拼写不再由契约层报错，分别由生成阶段/组件类型/实现层处理。
  > 后续修订（2026-12-01）：未注册或不可页面放置的 widget 重新成为契约错误；`props` 形状与事件名仍是软区，待组件契约补齐后再收紧。

## 验证

```bash
make contract-check
make gen-styles-check
make gen-widgets-check
make lint-web-styles
make lint-tools
make test-tools
```
