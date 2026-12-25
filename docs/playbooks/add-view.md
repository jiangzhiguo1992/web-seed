---
name: add-view
description: 新增或修改用户功能（route / 页面 page、iframe、popup、sources/bind schema 与 actions.steps / 业务 operation）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/view/**` 的 page/iframe/popup、flow、rule 与 route。
> 结构权威是 `contracts/_meta/view.*.yaml` 与 `contracts/view/README.md`；本 playbook 只给操作步骤。

## 0. 硬前提

1. 先读 `contracts/view/README.md`、`contracts/_meta/README.md`、`_meta/view.pages.yaml`、`_meta/view.iframes.yaml`、`_meta/view.popups.yaml`、`_meta/view.flows.yaml` 与 `contracts/view/routes.yaml`。
2. 一个业务主体一个 flow：`flows/<view>.yaml` 承载 `info`、`operations`、`rules`、`steps`。
3. 一次最多改 5 个契约文件；超过先拆功能。
4. 只通过 `make contract-new` 新建契约；修改后运行 `make contract-check`。

## 1. 改哪里

| 要改什么 | 改哪里 |
|---|---|
| 菜单/入口/挂载/redirect | `view/routes.yaml` 的 `index/pages/iframes/popups` 四类；iframe 既可内联嵌入，也可独立挂载路由并登记到 registry |
| 页面结构、widget、bind、来源字段、动作 | `view/pages/<name>.yaml` |
| 嵌入框架 / 弹窗容器 | `view/iframes/<name>.yaml` / `view/popups/<name>.yaml` |
| 业务 operation、协议、规则、step | `view/flows/<view>.yaml` |
| 按 client 归属的 topic | `view/topics.yaml`（生成字段由 gen-graph 写回） |

## 2. 容器契约

三类容器共享同一模型：

```yaml
id: view.pages.account_list
summary: "账号列表"
owner_client: plug.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: AccountListPage
  routes: { entry: [], exit: [], pages: [], popups: [] }
  topics: []
  exports: []
  inits: []
ui:
  page: _widgets.page.dashboard.variants.default
  header: []
  footer: []
  nav: []
  aside: []
  body:
    - id: dataTable
      summary: "账号列表"
      kind: display
      widget: _widgets.display.table.variants.default
      bind: [ sources.list ]
sources:
  list:
    schemas:
      - id: accountPage
        type: biz.services.account.schemas.AccountPage
        fields:
          - { id: items, description: "当前页账号记录", value: biz.services.account.schemas.AccountPage.items, type: _types.structures.list<data.entities.account>, nullable: true }
    actions:
      - { kind: by_returns, action: view.pages.account_list.actions.loadList, values: [ sources.list.schemas.accountPage ] }
    widgets: [ ui.body.dataTable ]
actions:
  loadList:
    summary: "加载账号列表"
    params: []
    returns: []
    steps:
      - id: load
        kind: operations
        summary: "读取账号列表"
        input: []
        output: []
        errors: []
        operation: view.flows.account.operations.list_accounts
        goto: $end
```

- `view.pages` 的 `ui` 先声明必填 `page`（引用 `_widgets.page`），再声明固定五槽位；`view.iframes` / `view.popups` 的 `ui` 是 widget 列表。page_widget 的 `kind` 为 `layout|navigation|input|display|action|feedback`；`widget` 可引用 `_widgets.<kind>...` 或 `view.iframes.<id>` 内联页面。`kind=display` 必须有非空 bind 且只引用 `sources.<key>`；`kind=layout` 必须引用 `_widgets.layout` 并声明 `container` 与非空 `children`，其他 kind 不得声明 container/children。
- `routes.yaml` 按 `client_<name>` 分组，每组都有 `index`、`pages`、`iframes`、`popups` 四类；目标字段分别是 `page`/`page`/`iframe`/`popup`。路由 ID 为 `view.routes.<clientKey>.<category>.<id>`，clientKey 去掉 `client_` 后必须等于注册表 client；iframe 归属 owner_client，仍登记 route 与 plug.registry.clients.iframes。
- 两层 `iframes` 不要混淆：`view.routes.<clientKey>.iframes[]` 是 `{title,id,path,iframe}` 的 URL 挂载；容器 `info.routes.iframes[]`（由 gen-graph 生成）是 `{target,action}` 的 `iframe_in` 出边，二者互不写入。
- `info.params/info.returns` 无内容时必须省略整个字段，不写空签名或 `default` 空列表；pages/iframes/popups 都支持 params/returns。`*_in` 输入的 type 必须与目标 param 一致并覆盖必填参数，`*_out` 输出的 type 必须与目标 return 一致并覆盖必填返回。`info.routes` 是 gen-graph 生成字段且不要手写：三类容器都是 `entry/exit/pages/iframes/popups`，其中 entry 分别为 `[{action,value?}]`、`[{view,value?}]`、`[{view,action,value?}]`，exit 都为 `[{action,value?}]`。iframe 的 view 是实际通过 widget 嵌入或 iframe_in 打开它的 page/iframe/popup 完整宿主 ID，value 是宿主 bind 变量 id 与数据类型唯一命中的 params 签名 key（schema.id 与 params.id 同名且类型一致）或 iframe_in step.input 命中的 key（须覆盖必填参数且来源类型一致），多个宿主按 `(view,value)` 去重且禁止嵌入环；popup 的 view 是 action 所在宿主 view，action 是 popup_in 或 errors.show 的 alert/toast step，value 是 popup_in 命中的 params 签名 key。
- `widget.bind` 每个 `display` 必须非空且只能引用本容器 `sources.<key>`；其他 kind 按需引用 `sources.<key>` 或 `info.params/returns.<signature>`；`sources.widgets` 与绑定 `sources.<key>` 的 widget 完整路径双向一致。`widget.triggers` 与 `actions.used_by` 双向对账，不能单边悬空；每个 trigger 是 `{event, summary, action, params}`，event 必须是目标 widget 声明的物理交互，params 必填且只能列当前 widget.bind 所绑定 sources 的 schema 全路径，并与该 action 的 `to_params` 绑定双向一致。引用 `view.iframes.<id>` 时，bind 的变量 id 与数据类型集合必须唯一命中目标 iframe 的一个 params 签名（schema.id 与 params.id 同名且类型一致、必填参数全覆盖、每个绑定值都有对应项），无 params 的 iframe 不得接收 bind 数据。
- `sources.<key>.schemas` 是 `list<object>`，每项为 `{id, type, fields}`，`id` 是来源内唯一的 lowerCamelCase 代码变量名；`sources.<key>.actions` 每项为 `{kind, action, values}`，`action` 必须是本容器动作，`values` 必填且逐项是 `sources.<当前sourceKey>.schemas.<id>` 完整路径，与动作 params/returns 双向对账，每个 schema 至少被一个 values 引用。字段含 `description/id/value/type/nullable/default?/edit?/validation?/autocomplete?/secret?`；字段 `value` 必须由 `schemas.type` 加点再拼真实字段路径构成（支持 `items[].id`），`edit: true` 时必须有自然语言 `validation`。
- `actions.steps[].kind` 只能是 `operations | actions | broadcasts | providers | views | when`；每步声明 `input/output/errors/goto`。providers 必须声明自然语言 `provider` 步骤描述，其他 kind 不得声明；页面 `when` 分支使用 `inputs: list<string>`。
- toast 类展示统一通过 `view.popups.common_toast` 弹框，不得在页面内直接使用 toast widget。
- `views.kind` 只能是 `page_in | page_out | iframe_in | iframe_out | popup_in | popup_out | disable | visible | refresh | focus | animation`；`*_in` 的 target 是对应容器 ID，input 必须命中目标 params 签名并覆盖必填参数、来源类型一致；`page_out/iframe_out/popup_out` 的 target 必须是当前容器；output 必须命中当前容器 returns 签名并覆盖必填返回、type 与 return 项一致；`disable/visible/refresh/focus/animation` 指向本容器 widget 全路径；`disable/visible/refresh/focus` 目标必须分别声明 `disabled/visible/on_refreshed/on_focused`，`disabled`/`visible`/`on_refreshed`/`on_focused` 声明还必须有对应 `disable`/`visible`/`refresh`/`focus` 目标。
- `async` = `{open, wait, goto?}`：`wait` 必填、默认 `true`，表示同步流程是否等待当前异步返回；`wait=false` 时 `async.goto` 必填，`wait=true` 时可省略（等待完成后按步骤自身 `goto` 继续）；`async.goto` 仅在 `open:true` 时可写（`$end` 表示结束）。`wait=false` 时该 step 的输出只能由 `async.goto` 完成分支上的后续步骤消费，普通 `goto`/when 分支和 `action.returns` 不得读取；`wait=true` 时等待完成后可按普通分支消费。页面/iframe/popup 的 `actions.steps` 与 flow 的 `operations[].steps` 使用同一规则。
- 页面不再支持 `kind=perm`/`permissions`；权限属于 flow step，并在 `plug.rbac.requirements.flows` 登记。


### 2.1 `async.wait` 示例

下面只展示 `operations[].steps`（或 `actions.steps`）中的相关步骤；其余必填字段和规则定义按完整契约补齐。

```yaml
# wait=true（默认）：等待异步返回，async.goto 可省略
- id: reload
  kind: frontend
  summary: "发起并等待刷新"
  input: []
  output: []
  errors: []
  rules: [ view.flows.account.rules.reload ]
  async: { open: true, wait: true }
  goto: $end

# wait=false：同步分支立即走 goto；必须声明 async.goto，异步输出只能在完成分支读取
- id: load
  kind: frontend
  summary: "发起异步加载"
  input: []
  output:
    - { id: result, type: _types.basics.string, nullable: false }
  errors: []
  rules: [ view.flows.account.rules.load ]
  async: { open: true, wait: false, goto: showLoaded }
  goto: $end
- id: showLoaded
  kind: frontend
  summary: "读取异步结果"
  input:
    - { id: result, value: view.flows.account.operations.browse.steps.load.output.result, description: "异步加载结果" }
  output: []
  errors: []
  rules: [ view.flows.account.rules.showLoaded ]
  goto: $end
```

## 3. flow 契约

- `info.pages/iframes/popups` = 直接调用本 flow operation 的容器集合；`info.protocols` = 全部 step protocol 并集；`info.exports` = 全部 `export: true` 的 operation；三者都是 gen-graph 写回字段。
- `info.protocols` 可以为空（纯 frontend flow）；`operations[].export` 决定能否被容器的 `kind=operations` 调用；未导出则 checker 报 `page-protocol`。
- `operations[].used_by`、`flow rules[].used_by`、`biz.services.rules[].used_by` 由 gen-graph 写回；`used_by` 必须精确等于对应容器/step 的消费集合；step.rules 为规则 ID 字符串列表，不再有 `implemented_by` 或底层规则闭包。
- `steps[].errors` 为 `{error, code?, show, sources}`；flow step 的 `steps[].errors` 为 `{error, code?, sources}`，flow 的 `error` 与业务 `code` 原样透传到 view；flow `sources` 是来源 ID 字符串列表（self、规则、flow step 或 protocol 响应路径），不是 `{code, err}` 对象。
- 每个 step 必须有非空 `rules`；backend/frontend 规则锚点由 gen-graph 从 service/operation 闭包写回；frontend 本地实现写 `[self]`。
- `operations[].params/returns` 可为空；每个 param 必须有非空的 `validation` 业务校验描述（自然语言，不是表达式或伪代码）；returns 的最后一项必须是 `{id: err, type: error, value: "*"}`；`params.default: null` 要求 `nullable: true`。
- flow 的 `steps[].when` 分支为 `{inputs: [name...], description, goto}`；`inputs` 是输入名列表，可同时判断多个输入值；`description` 是软约束业务描述。
- `plug.rbac.requirements.flows` 必须与 view.flows step 的 permissions 完全一致；service/protocol 仍分别用 `requirements.services` / `requirements.protocols`。

## 4. 生成与验证

```bash
make contract-check
make gen              # 按需重新生成契约投影（checker 等基础设施）
make gen-check        # 校验全部生成物最新
make test-tools       # scripts/cmd 下 go test ./...
```

生成器说明：

- `gen-graph` 写回 `info.routes`、`info.exports`、`info.pages/iframes/popups/protocols`、`used_by`、`publishers/subscribers`、`implemented_by` 等生成字段。
- `gen-widget-usage` 输出三级 `group.widget.variant → [完整 widget path]` 注册表。
- 新增/删除规则后运行 `make gen-rule-ids`；最终 `make gen-rule-tests` 与 `make gen-check` 必须通过。

## 5. 契约验收与 DoD

- view 页面代码生成链已移除；当前只维护契约、checker 与契约投影。
- 新 page/iframe/popup 必须有对应 route 类别挂载（not_found 例外）；iframe 归属 owner_client，也必须登记 `contracts/index.yaml` 与 registry 的对应 ID 索引。
- 完成前至少满足：`make contract-check`、`make gen-check`、`cd scripts/cmd && GOCACHE=/tmp/gocache go test ./...` 全通过；不要用跳过测试交付。
- 不在 view 引用 data.tables/queries/storage；不手写任何 generated 字段。
