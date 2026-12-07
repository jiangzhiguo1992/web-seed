# 0019. 页面契约 v8：sources/actions 双向引用与 props 化 widget

- 状态：superseded by 0020
- 日期：2026-12-05
- 替代：0018 中 `sources.data/fields/filters`、`widget.binds/items/widgets`、`views.type` 与动作名引用

## 背景

v7 的页面契约仍有三类问题：

1. `sources` 的读侧与写侧混在一起：`data`、`fields`、`filters` 是三个平行列表，widget 通过字符串路径 `sources.data.*` / `sources.fields.*` 绑定，无法表达“这个 source 属于哪个 action 的 params 还是 returns”。
2. `binds` 把字段名与来源路径塞进一条记录，字段类型、可空性、默认值、表达式、可编辑性只能去 `sources.fields` 查；`items` 与 `widgets` 又是另外两套形状。
3. `views` 用 `type` 同时表达“做什么”和“字段语义”，`route/page/params/returns/container/sources/refresh_on_close/widget/value` 里大量字段对某些 type 无意义；动作只引用名字，跨页引用无法脚本校验。

## 决策

### 1. `info` 只保留身份、签名、引用索引、频道与初始化

- `info.presentation` 重新引入：route 页只能是 `page` 或省略，非 route 页必须是 `dialog`/`drawer`。
- `info.init` 的值是本页动作的**完整 ID**，不是动作名。
- `info.topics` 必填且可为空。

### 2. `sources` 改成具名来源

```yaml
sources:
  list:
    actions:
      - { action: feature.pages.account_list.actions.load_list, from: returns, field: page }
    widgets: [account_table, pager]
```

- 删除 `sources.data` / `sources.fields` / `sources.filters`。
- `from: returns` 表示取动作返回值展示，`field` 必填且必须由某个 `step.output` 产生；`from: params` 表示该来源作为动作入参。
- `fields` 不再手写；字段元数据随 `props.fields` 声明。
- `widgets` 与 `props.bind` 双向精确一致，由 checker 校验。

### 3. `widget` 改成 `props` + `triggers` + `states` + `container/childrens`

```yaml
- id: edit_form
  summary: "编辑表单"
  widget: _widgets.input.form.variants.default
  props:
    - bind: detail
      type: data.entities.account
      fields:
        - { name: nickname, type: _types.customs.account_nickname, nullable: false, edit: true, widget: string }
  triggers:
    - { on: submit, action: feature.pages.account_detail.actions.edit, summary: "保存" }
```

- `binds` 改名 `props`，是 list；每条要么 `bind + type + fields`，要么 `values`（替代 `items`）。
- `props.fields[]` 声明 `name/type/nullable/default/expr/edit` 与可选 `label/widget/enum/render/autocomplete/secret/minLength/maxLength`。
- 删除 `items` 与嵌套 `widgets`；容器改用 `container: flex` + `childrens`，两者必须成对出现。
- `visible` 从 boolean 改为守卫动作完整 ID；新增 `on_created` / `on_destroyed` 生命周期动作。
- `triggers.on` 是交互操作类型（`click/double_click/long_press/drag/scroll/submit/row_click`），`action`/`enable` 是动作完整 ID。
- `states.<group>.values` 改名 `on_changed`：状态值 → 切换时触发的动作完整 ID 列表；静态视觉覆盖拆到 `states.<group>.effects`。

### 4. `actions` 补 `params/returns`，`views` 收敛为 `kind/target/state`

```yaml
actions:
  submit:
    summary: "提交"
    params: [ { id: nickname, type: _types.customs.account_nickname, required: true, description: "昵称" } ]
    returns: []
    steps:
      - { id: call, kind: operations, summary: "调用接口", operation: feature.flows.account.operations.update, input: [ { id: nickname, value: form.nickname } ], goto: navigate }
      - { id: navigate, kind: views, summary: "返回列表", views: { kind: navigate, target: feature.routes.routes.account_list }, goto: $end }
```

- 动作新增 `params` / `returns`，与 flow operation 的签名对齐。
- `steps[].views.type` 改名 `kind`；`route`/`page` 合并为 `target`；`params`/`returns`/`container`/`sources`/`refresh_on_close`/`widget`/`value` 全部删除，改由 `step.input` / `step.output` 与 `target` 表达。
- `set_state` 用 `target`（widget ID）+ `state`（`<状态组>.<状态值>`）。
- `operations` 不再有 `source`；页面只通过 `operation` 引用 flow operation。

### 5. 规则全部落到脚本

- `sources.actions` / `sources.widgets` / `props.bind` 双向校验。
- `props.fields` 必须是来源字段子集，类型兼容，`edit=true` 才能作为 `form.*` 输入。
- `visible` 动作必须声明 boolean `visible` returns；`enable` 动作必须声明 boolean `enabled` returns。
- `states.on_changed` 的动作必须属于本页，且与 `effects` 使用同一状态值域。
- `views.kind` 的 `target` 按 kind 解释；`navigate/open_page` 的 `input` 与目标页 params 签名唯一匹配，`open_page/close_page` 的 `output` 与目标页 returns 签名唯一匹配。
- 动作必须被恰好一个 trigger、`info.init`、receiver、生命周期钩子或状态切换绑定，或被 `visible`/`enable` 守卫引用。

## 不采纳

- 保留 `sources.data/fields/filters` 兼容层：两套来源会重新产生漂移。
- 保留 `views.params/returns/container/sources/refresh_on_close`：这些字段与 `step.input/output` 重复，且无法对某些 kind 做稳定校验。
- 把 `props` 做成 map：list 能保留字段顺序，且与 `_widgets` 的 props 顺序一致。

## 影响

- 页面 YAML、`_meta/feature.pages.yaml`、`_meta/_widgets.yaml`、checker、`gen_pages`、`gen_graph`、`gen_scenarios`、`gen_flow_closure`、`contractspec` 脚手架、`PageShell`、17 个页面实例与生成物同步升级。
- `PageShell` 的 source 加载改为“执行 source 绑定的动作 → 用 step.output 写回 source”，弹窗关闭成功时刷新宿主全部 sources，取消/遮罩关闭不刷新。
- 生成物 `page-types.ts`、`pageMeta.sources`、`actions.steps.views` 形状同步变更。
