# 0018. 页面契约 v6：来源签名、字段绑定与页面状态收口

- 状态：accepted
- 日期：2026-12-04
- 替代：0017 中 `page.params/returns/on_init`、`ui.fields/filters/pagination/view_states/widget_states/errors/copy` 的旧位置

## 背景

v5 已把页面拆成 `page/page.sources/ui/topics/actions`，但仍有三处结构性问题：

1. `page.params` / `page.returns` 是扁平列表，无法表达“同一弹窗被不同宿主以不同参数打开”；
2. `ui.fields` 同时承接模型读取、表单写入与 widget 消费，和 `sources` 的数据端点割裂；
3. `ui.view_states`、`ui.widget_states`、`ui.errors`、`ui.copy` 混在骨架里，页面状态机没有独立归属。

这三点会让 AI 在生成页面时同时维护两份字段清单、两份状态归属，且无法从结构上区分页面状态与 widget 局部状态。

## 决策

### 1. `page.params` / `page.returns` 按来源分组

```yaml
page:
  params:
    route: [...]
    feature.pages.account_detail: [...]
  returns:
    feature.pages.account_list: [...]
```

- key 是 `route` 或页面 ID；route 页只能有 `route`，dialog/drawer 的 key 必须是真实 inbound 引用。
- `page.refs.inbound/outbound` 增加 `value`，存在签名或 topic 时指向对应 key；无 params/returns 的弹窗引用省略，由 gen-graph 写回。

### 2. 字段绑定移入 `sources.fields`

```yaml
sources:
  data: { ... }
  fields:
    - id: nickname
      bind:
        read: [ { source: detail, field: nickname } ]
        write: form.nickname
        mode: two_way
        to: [ { widget: detail_fields, prop: fields } ]
  filters: [ ... ]
```

- `sources.data` 只表达读侧端点。
- `sources.fields` 表达字段的读/写/消费关系；不再存在 `ui.fields`。
- `ui.filters` 移入 `sources.filters`；`ui.pagination` 删除，`limit_default/limit_max` 成为 pagination widget 的 props。

### 3. 页面状态与 widget 状态分离

```yaml
page:
  view_states:
    copy: { title: "...", description: "..." }
    states:
      loading: { actions: [submit] }
      empty: { copy: { title: "...", description: "..." } }
```

- `view_states` 上移到 `page`，`copy` 与 `states` 分层；`empty_copy` 合并为 `states.empty.copy`。
- `ui.widget_states` 删除；局部状态写在 widget 的 `widget_states`，`when` 只解析本 widget 的局部状态。
- `set_state` 增加 `target: page|widget`；`target: widget` 必须带 `widget/state/value`。

### 4. 统一 `page.init` 与 action step

- `page.on_init: [action]` 改为 `page.init: [step]`，与 `actions.steps` 共用 `page_step` 节点。
- `kind: call` 改名 `kind: backend`，与 `frontend` 成对；其他 kind 不变。
- `ui.errors` 删除，错误呈现映射移到 `actions.<name>.errors`；step 的 `errors` 仍只列业务错误码。

### 5. 五个槽位全部必填

- `ui` 固定为 `header/footer/nav/aside/body`，五个 key 全部 required；只有 `body` 有 `min_items: 1`。
- 槽位内部继续使用 `nodes.page_widget` 自引用，不使用 YAML anchor；anchor 无法被 contractspec、`contract-new` 与 checker 解析为可校验节点。

## 不采纳

- `page` 改名为 `manifest`：与仓库已有的生成物 manifest 语义冲突。
- `dialog` / `drawer` 合并：两者在 `gen_pages` 与 `PageShell` 的容器、动画与 overlay 行为不同。
- `page.init` 自定义步骤类型：会与 `actions.steps` 形成两套执行器。
- 复制 `ui.fields` 到 `sources` 同时保留 `ui.fields`：会产生第二份字段清单。
- `flows.steps` 增加 `when/goto`：flow 是数据流分解，分支与跳转由 `cap.services` step 承载。

## 影响

- 页面 YAML、`gen_pages`、`PageShell`、contract checker、contract-new 脚手架与生成物同步升级。
- `gen-graph` 负责 `page.refs.value` 与 `page.refs` 全量重写；手写漂移由 `gen-graph -check` 报错。
