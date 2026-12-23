---
name: add-feature
description: 新增或修改用户功能（route / 页面 page、iframe、popup、sources/bind schema 与 actions.steps / 业务 operation）的完整流程
targets: [opencode, claude, cursor]
---

# 新增或修改用户功能

> 适用：`contracts/features/**` 的 page/iframe/popup、flow、rule 与 route。
> 结构权威是 `contracts/_meta/feature.*.yaml` 与 `contracts/features/README.md`；本 playbook 只给操作步骤。

## 0. 硬前提

1. 先读 `contracts/features/README.md`、`contracts/_meta/README.md`、`_meta/feature.pages.yaml`、`_meta/feature.iframes.yaml`、`_meta/feature.popups.yaml`、`_meta/feature.flows.yaml` 与 `contracts/features/routes.yaml`。
2. 一个业务主体一个 flow：`flows/<feature>.yaml` 承载 `info`、`operations`、`rules`、`steps`。
3. 一次最多改 5 个契约文件；超过先拆功能。
4. 只通过 `make contract-new` 新建契约；修改后运行 `make contract-check`。

## 1. 改哪里

| 要改什么 | 改哪里 |
|---|---|
| 菜单/入口/挂载/redirect | `features/routes.yaml` 的 `index/pages/iframes/popups` 四类 |
| 页面结构、widget、bind、来源字段、动作 | `features/pages/<name>.yaml` |
| 嵌入框架 / 弹窗容器 | `features/iframes/<name>.yaml` / `features/popups/<name>.yaml` |
| 业务 operation、协议、规则、step | `features/flows/<feature>.yaml` |
| 全局 topic | `features/topics.yaml`（生成字段由 gen-graph 写回） |

## 2. 容器契约

三类容器共享同一模型：

```yaml
id: feature.pages.account_list
summary: "账号列表"
owner_client: platform.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: AccountListPage
  params: {}
  returns: {}
  routes: { entry: [], exit: [], pages: [], iframes: [], popups: [] }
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
      bind: [list]
sources:
  list:
    schemas:
      - type: data.entities.account
        fields:
          - { description: "账号编号", id: number, value: data.entities.account.number, type: _types.customs.AccountNumber, nullable: false, edit: false }
    actions:
      - action: feature.pages.account_list.actions._loadList
        from: returns
        field: page
    widgets: [ui.body.dataTable]
actions:
  _loadList:
    summary: "加载列表"
    params: []
    returns: []
    steps:
      - id: load
        kind: operations
        summary: "读取列表"
        input: []
        output: []
        errors: []
        operation: feature.flows.account.operations.list_accounts
        goto: $end
```

- `feature.pages` 的 `ui` 先声明必填 `page`（引用 `_widgets.page`），再声明固定五槽位；`feature.iframes` / `feature.popups` 的 `ui` 是 widget 列表。page_widget 必须声明 `kind`（`navigation|input|display|action|feedback`），`widget` 的一级分组必须与 kind 一致；`container` 必须声明 `layout`（引用 `_widgets.layout`），`container` 与 `children` 成对出现。
- `routes.yaml` 按 client 分组，每组都有 `index`、`pages`、`iframes`、`popups` 四类；目标字段分别是 `page`/`iframe`/`popup`。路由 ID 为 `feature.routes.<client>.<category>.<id>`。
- `info.routes` 是 gen-graph 生成字段：`entry[{action,value}]`、`exit[{action,value}]`、`pages/iframes/popups[{action,target}]`，不要手写。
- `widget.bind` 只引用本容器 `sources` key 或 `info`；`sources.widgets` 与 `widget.bind` 必须双向一致。
- `sources.<key>.schemas` 是 `list<object>`，每项为 `{type, fields}`；字段含 `description/id/value/type/nullable/default?/edit?/validation?/autocomplete?/secret?`。`id` 为 lowerCamelCase 标识，`value` 必须是由所属 `schemas.type` 加 `.` 再拼该类型真实字段路径构成的全路径，支持 `items[].id` 形式，数组段 `[]` 只能跟在列表字段后；`edit: true` 时必须声明自然语言 `validation`（非表达式、非伪代码）；字段类型/nullable 由 checker 与 `value` 指向字段对齐。
- `actions.steps[].kind` 只能是 `operations | actions | broadcasts | providers | views | when`；每步声明 `input/output/errors/goto`。providers 必须声明自然语言 `provider` 步骤描述，其他 kind 不得声明；页面 `when` 分支使用 `inputs: list<string>`。
- toast 类展示统一通过 `feature.popups.common_toast` 弹框，不得在页面内直接使用 toast widget。
- `views.kind` 只能是 `page_in | page_out | iframe_in | iframe_out | popup_in | popup_out | refresh | animation`；`*_in` 的 target 是对应容器 ID；`*_out` 的 target 必须是当前容器；`refresh/animation` 指向本容器 widget 全路径。
- `async` = `{open, goto?}`：`open:true` 时同步继续走 `goto`，异步完成后转 `async.goto`（省略/`$end` 表示结束）。
- 页面不再支持 `kind=perm`/`permissions`；权限属于 flow step，并在 `platform.rbac.requirements.flows` 登记。

## 3. flow 契约

- `info.pages/iframes/popups` = 直接调用本 flow operation 的容器集合；`info.protocols` = 全部 step protocol 并集；`info.exports` = 全部 `export: true` 的 operation；三者都是 gen-graph 写回字段。
- `info.protocols` 可以为空（纯 frontend flow）；`operations[].export` 决定能否被容器的 `kind=operations` 调用；未导出则 checker 报 `page-protocol`。
- `operations[].used_by`、`flow rules[].used_by`、`cap.services.rules[].used_by` 由 gen-graph 写回；`used_by` 必须精确等于对应容器/step 的消费集合；step.rules 为规则 ID 字符串列表，不再有 `implemented_by` 或底层规则闭包。
- `steps[].errors` 的结构为 `{error, show, description, sources}`；flow `sources` 的每项是 `{code?, err}`，`code` 为协议业务码，`err` 为 `platform.i18n.*` 字符串 ID；不是旧的协议路径字符串。
- 每个 step 必须有非空 `rules`；backend/frontend 规则锚点由 gen-graph 从 service/operation 闭包写回；frontend 本地实现写 `[self]`。
- `operations[].params/returns` 可为空；每个 param 必须有非空的 `validation` 业务校验描述（自然语言，不是表达式或伪代码）；returns 的最后一项必须是 `{id: err, type: error, value: "*"}`；`params.default: null` 要求 `nullable: true`。
- flow 的 `steps[].when` 分支为 `{inputs: [name...], description, goto}`；`inputs` 是输入名列表，可同时判断多个输入值；`description` 是软约束业务描述。
- `platform.rbac.requirements.flows` 必须与 feature.flows step 的 permissions 完全一致；service/protocol 仍分别用 `requirements.services` / `requirements.protocols`。

## 4. 生成与验证

```bash
make contract-check
make gen              # 按需重新生成页面、graph、OpenAPI、类型等
make gen-check        # 校验全部生成物最新
make test-tools       # scripts/cmd 下 go test ./...
```

生成器说明：

- `gen_pages` 扫描 `feature.pages/iframes/popups` 三类容器，生成 `apps/web/admin/src/generated/<Pascal>Page.generated.ts`、`page-registry.ts` 与 `page-types.ts`；`ui.page` 决定页面外壳，body 中的 `bind` 与 `sources.<key>.schemas[].fields` 决定字段类型与表单控件，`container.layout` 决定子项布局。
- `gen-graph` 写回 `info.routes`、`info.exports`、`info.pages/iframes/popups/protocols`、`used_by`、`publishers/subscribers`、`implemented_by` 等生成字段。
- `gen-widget-usage` 输出三级 `group.widget.variant → [完整 widget path]` 注册表。
- 新增/删除规则后运行 `make gen-rule-ids`；最终 `make gen-rule-tests` 与 `make gen-check` 必须通过。

## 5. 运行时与 DoD

- `PageShell` 消费 `pageMeta.actions[].steps` 的 operations/actions/broadcasts/views/when/providers 与 `async`；`*_in` 通过路由或弹窗进入目标容器，`*_out` 关闭当前容器；`refresh` 执行目标 widget 的 `on_refreshed` 动作（宿主提供 refresh prop 时由宿主接管）；弹窗带 output 时挂起宿主动作并在关闭后恢复。
- 新 page/iframe/popup 必须有对应 route 类别挂载（not_found 例外）；新增契约文件要登记 `contracts/index.yaml` 与 registry 的对应 ID 索引。
- 完成前至少满足：`make contract-check`、`make gen-check`、`cd scripts/cmd && GOCACHE=/tmp/gocache go test ./...` 全通过；不要用跳过测试交付。
- `apps/web/admin/src/generated/*Page.generated.ts` 是生成物，不能手改；删除容器契约后由 `make gen-pages` 清理陈旧产物。
- 不在 features 引用 data.tables/queries/storage；不手写任何 generated 字段。
