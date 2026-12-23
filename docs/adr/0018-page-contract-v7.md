# 0018. 页面契约 v7：广播接收、动作编排与硬约束

- 状态：superseded by 0019
- 日期：2026-12-04
- 替代：0017 中 `page` 身份块、`datas`、`actions.<name>.operation` 与 `subscribe` 的旧位置


> 2026-12-10 修订：`gen_pages` 的 permissions 来源已改为 `cap.http_route`；`platform.access` 只保留审计与限流。

> 2026-12-16 后续变更：[ADR 0044](0044-rbac-dynamic-roles-permission-entry-points.md) 把页面权限来源改为 `platform.rbac.entry_points`；本文关于 `gen_pages` 从 `cap.http_route` 读 permissions 的表述仅作历史记录。

## 背景

v6 仍有三类结构性问题：

1. `datas` 与 `sources` 是两套来源，widget 可以绑定到 `init.returns.*` 这类非稳定路径；
2. `actions` 只能声明一个 operation，无法表达“先调用、再广播、再跳转”的顺序编排；
3. `flows.operations.steps` 只有 `frontend/backend`，没有 `when/goto`，分支与失败路径只能藏在服务实现里；
4. `permission/available_when/operation` 等字段无法被脚本稳定校验，AI 会按字段名猜语义。

## 决策

### 1. 广播按频道声明与接收

```yaml
info:
  topics: [account_deleted]
receivers:
  account_deleted:
    emitted_by: [feature.pages.account_delete_confirm.actions.confirm]
    actions: [refresh_after_delete]
```

- `receivers` 必填，key 就是频道名；`emitted_by` 精确等于该频道全部 `broadcasts` 步骤的发送动作。
- 频道全局唯一；只发送不接收、只接收不发送都失败。
- `subscribe` 删除；接收关系只看 `receivers`。

### 2. `info.init` 只引用动作名

```yaml
info:
  init: [load_list]
```

`init` 的值是 `actions` 的 key，不再是内联 `page_step`。动作挂载后仍然只能被一个 trigger、`init` 或 `receivers.actions` 绑定。

### 3. `binds` 只引用 `sources`

```yaml
ui:
  body:
    - id: account_table
      widget: _widgets.display.table.variants.default
      binds:
        - { field: number, value: sources.data.list }
```

- `datas` 改名 `binds`，删除 `role`。
- `value` 只能是 `sources.data.<key>`、`sources.fields.<id>` 或 `sources.info.name/summary`。
- 字段必须被 operation 返回类型覆盖；展示型 widget 不得绑定 secret 字段。

### 4. `triggers.on` 只保留实际通道

`click`、`row`、`submit`、`aux`，其余值删除；`on` 必须由该 widget 在 `_widgets.yaml` 中声明。

### 5. widget 顺序固定

`animation` 与 `visible` 位于 `nodes.page_widget` 下，按 `animation` → `visible` 顺序书写；页面状态到界面效果的映射由 widget `states.page` 表达。`states` 的每个值定义一组界面效果（`visible`/`disabled`/`copy`），而不是只声明初始值和值域。tabs/command_palette 的静态选项放在 `items`，不参与 `binds`。

### 6. 动作步骤统一为四类

```yaml
actions:
  confirm:
    summary: "确认删除账号"
    steps:
      - id: call
        kind: operations
        summary: "调用删除接口"
        operation: feature.flows.account.operations.delete
        input:
          - { id: id, value: route.params.id, type: _types.customs.Id, required: true }
        output:
          - { id: account, type: data.entities.account, description: "删除后的账号" }
        errors:
          - { error: platform.errors.ACCOUNT_NOT_FOUND, show: toast }
        goto: notify
      - id: notify
        kind: broadcasts
        summary: "广播账号删除"
        broadcast: account_deleted
        input:
          - { id: id, value: route.params.id, type: _types.customs.Id, required: true }
        goto: close
      - id: close
        kind: views
        summary: "关闭确认弹窗"
        views: { type: close_page }
        goto: $end
```

- `kind` 仅 `operations | broadcasts | views | when`；步骤内联展开，不再引用 `nodes`。
- `operations` 必须且只能有一个 `operation` 或 `source`，`input/output/errors` 与 flow operation 签名对齐。
- `broadcasts` 的频道必须在本页 `info.topics` 声明，`input` 是该频道的广播载荷；频道不额外声明 payload 结构。
- `views` 的 `type` 为 `navigate | open_page | close_page | refresh | set_state`，按类型声明 `route/page/params/returns/container/sources/widget/state/value`。
- `when` 只允许条件步骤，分支 `{input,description,goto}`；`description` 是触发条件的业务软约束描述，不是表达式；`goto` 必填且只能指向本动作更靠后的 step 或 `$end`，保证无环。
- `permission`、`available_when`、`operation`（动作级）删除；动作权限由 operation 的 access 绑定表达。

### 7. flow 步骤增加 `when/goto`

`feature.flows.operations.steps` 与 `cap.services` 对齐：`kind` 增加 `when`，每步必须有 `goto`，分支 `when` 按顺序匹配；真实分支与失败路径不再藏进服务实现。

### 8. 只写硬约束

契约字段只保留脚本可判定的规则；无法判定的语义放进 `do_not` 或 `description`，不新增自由文本字段。

## 不采纳

- 动作级 `kind: broadcast`：一个动作可以同时调用 operation、广播、跳转，动作级 kind 会迫使三者互斥。
- `subscribe` 与 `receivers` 并存：会产生两套接收关系。
- 步骤级 `capability/protocols`：页面只引用 flow operation，HTTP 映射由 flow 闭包唯一决定。
- `datas.role`：读写方向由 widget 类型与 `binds` 来源决定，`role` 无法校验。

## 影响

- 页面 YAML、`feature.flows` meta、`gen_pages`、`gen_scenarios`、`gen_graph`、`PageShell`、contract checker 与 contract-new 脚手架同步升级。
- `actions.steps` 的 `goto` 由 checker 保证只向前跳转；`when` 表达式只允许 `input.<name>`、字面量与比较/布尔运算符。
- `gen_pages` 从 `platform.access` 把 operation 的 permissions 写进页面 meta；`PageShell` 在执行动作前调用 `api.can`，失败时只把当前页面置为 `forbidden`，读侧 source 不触发权限拦截。
