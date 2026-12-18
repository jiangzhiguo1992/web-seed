# 0020. 页面契约 v9：info 收敛、routes/topics 硬引用与五槽位骨架

> 2026-12-08 后续变更：契约投影物已移出 `contracts/`；OpenAPI 与验收场景写入 `apps/build/contracts/`，`async/manifest.yaml` 与 `features/flow-closure.yaml` 已删除。本文中的旧路径仅保留历史语境，现行约定见 `docs/adr/0023-contract-projections-outside-contracts.md`。

- 状态：accepted
- 日期：2026-12-07
- 替代：0019 中 `info.presentation/refs/init/receivers`、`props.values`、`views.state`、`receivers` 与 `container: flex + childrens` 的建模

## 背景

v8 已经能表达页面、来源和动作，但仍有四类无法脚本收敛的问题：

1. 呈现形态由被调用页的 `info.presentation` 声明，调用方无法选择；一个页面只能是一种形态。
2. `info.refs` 只是动作名对动作名的引用，无法保证 `value` 指向真实的 params/returns 签名，也无法保证动作的 `step.input/output` 与签名一致。
3. `info.topics` 与 `receivers` 分散在页面里，缺少全局 topic 注册表；发布者/订阅者无法双向核对。
4. `props.values`、字段级 `label/widget/enum/render/minLength/maxLength`、`states.effects.visible/disabled/copy`、`views.state` 把 UI 表现和业务状态混进页面契约，生成器与运行时只能靠约定维持。

## 决策

### 1. `info` 只保留身份、签名、routes、topics、inits

- 删除 `info.presentation`：页面契约不再声明呈现形态；route 页由 `feature.routes` 唯一挂载，非 route 页统一以 dialog 打开。
- `info.refs` 改名 `info.routes`，由 `gen-graph` 写回 `inbound/outbound`，每条是 `{from|to, value}`；`from`/`to` 是具体页面动作完整 ID，`value` 是 params/returns 签名 key。checker 双向校验动作 `step.input/output` 与签名。
- `info.init` 改名 `inits`，值仍是本页动作完整 ID 列表；`inits` 与 `topics` 在 YAML 中按块列表竖直排版。
- `info.topics` 改为 `[{id, consumer}]`，不再声明 receivers；全局 topic 注册在 `contracts/features/topics.yaml`。

### 2. `ui` 是五槽位骨架，container/children 一一对应

- 固定 `header/footer/nav/aside/body`，只有 `body` 必须非空。
- `childrens` 改名 `children`；`container` 从字符串改为 `[{id, layout}]`，必须与 `children` 一一对应；`layout` 是软约束。
- widget 仍必须使用 `_widgets.<group>.<widget>.variants.<variant>` 完整引用。

### 3. `props` 去表现层字段，只保留数据绑定

- 删除 `props.values`；tabs/command_palette 不再由页面静态配置。
- `props.fields` 必填 `description/name/type/nullable`，可选 `default/expr/edit/autocomplete/secret`；`edit` 默认 false。删除 `label/widget/enum/render/minLength/maxLength`。
- 表单控件类型由字段敏感性和实现决定，页面不再声明视觉控件。

### 4. 交互事件与状态

- `triggers.on` 改名 `event`，只允许物理交互枚举；`submit` 不再出现在页面事件中。`_widgets.form` 保留 `submit`，并新增 `click` 供页面使用。
- `states.<group>` 只有 `initial` 与 `effects`；`effects.on_changed` 承担原 `on_changed` 的动作绑定；`effects.description` 承担状态值的业务说明，是软约束。
- 删除 `states.effects.visible/disabled/copy` 与 `views.state`；界面状态由实现根据业务状态解释，页面契约不再声明静态视觉覆盖。

### 5. `actions.steps` 收敛

- `kind` 增加 `content_provider`，用于本地文件/摄像头等设备侧数据；获取逻辑只写在 `summary`。
- `input` 必填 `{id, value, description, default?}`，删除 `type/enum/required/optional/secret`；`output` 必填 `{id, type, nullable, description?}`。
- `errors` 必填 `{error, show, description, sources}`，`sources` 非空且为 `self` 或已存在的 flow operation。
- step 字段顺序改为 `id → kind → summary → input → output → errors → operation/broadcast/views/when → goto`。
- `views` 只保留 `{kind, target?}`；`operation/broadcast/views/when` 的字段仍然互斥。

### 6. 全局 topic 注册

新增 `contracts/_meta/feature.topics.yaml` 与 `contracts/features/topics.yaml`：

```yaml
topics:
  - id: account_deleted
    summary: "账号被删除后广播"
    payload:
      - {id: id, type: _types.customs.id, required: true, description: "被删除的账号 ID"}
    publishers: [feature.pages.account_delete_confirm.actions.confirm]
    subscribers: [feature.pages.account_detail.actions.refresh_after_delete]
```

checker 双向核对页面 `broadcasts` 步骤、页面 `info.topics.consumer` 与 topics.yaml 的 publishers/subscribers。

## 影响

- 页面契约、checker、gen_pages、gen_graph、gen_scenarios、PageShell、contract-new 脚手架与生成页面全部同步。
- `account_detail` 的详情 widget 增加 `on_created/on_destroyed` 实例，分别通过 `views.refresh` 刷新 `detail`；Playwright 覆盖创建与销毁两个时机的刷新。
- `PageShell` 非 route 页统一以 dialog 渲染；topic 消费改为读取 `info.topics`。
