> **已被 [ADR 0029](0029-http-platform-contract-consolidation.md) 取代**：HTTP 平台契约已合并为 `request` / `response` / `route` / `middleware`，本文中的旧文件路径与类型名仅作历史记录。

# ADR 0016：页面契约 v4——ui.slots 作为唯一页面骨架

> 后续修订（2026-12-03）：本 ADR 的 `ui.slots` / `ui.sources` 已由 ADR 0017 改为 `page` 对象 + `ui` 五槽位 + 顶层 `sources`；本文保留为历史决策记录。

- 状态：已被 ADR 0017 取代
- 日期：2026-12-03
- 修订：ADR 0005 决策 1（页面结构）、ADR 0011（`_pages.yaml` 与 widget 注册表）、ADR 0013（presentation/layout 两轴与 regions）
- 关联：`contracts/_meta/feature.pages.yaml`、`contracts/features/pages/*.yaml`、`scripts/cmd/internal/check/pages.go`、`scripts/cmd/gen_pages`、`scripts/cmd/contract_new`

## 背景

页面契约 v3 把“怎么挂载”和“怎么排版”拆成 `presentation` 与 `layout`，并把 widget 实例放在 `ui.widgets`、把放置关系放在 `regions`。实际使用暴露了三个问题：

1. **`_pages.yaml` 的大部分内容不是硬约束。** 它声明 8 个版式，实际只使用 6 个；`dashboard`/`activity` 与 `aside` 槽位为 0 使用。槽位白名单、必填/禁用 widget、数量上限属于设计审美，不决定页面能否正确工作。
2. **`ui.widgets` + `regions` 是同一份结构的两次书写。** 17 个页面共 107 个 widget 实例，`regions` 恰好有 107 个引用，集合完全一致；改名/删除必须同步两处。
3. **`sources` 读侧模型被误认为冗余。** 顶层 `sources` 实际承担 GET operation 认领、字段来源与敏感级别推断、分页/表格数据绑定、`refresh`/`refresh_on_close` 目标与场景 `then.sources`；直接删除会让这些硬校验失去落点。

## 决策

### 1. 删除 `_pages.yaml` 与 `layout`

- `presentation` 只保留 `route` / `dialog` / `drawer` 三值，容器映射固定为 `route→page`、`dialog→dialog`、`drawer→drawer`。
- `feature.routes` 是唯一挂载源：route 页必须被恰好一个 route 挂载（`not_found` 例外）；dialog/drawer 不得被 route 挂载，且必须被 `open_page` 打开；页面不再声明 `route`。
- 删除 `layout`、`layouts`、槽位白名单、必填/禁用 widget 与数量上限；这些不是系统正确性约束。
- 删除 `scripts/cmd/internal/pagedef`；`contract-new` 的 `-layout` 改为 `-preset`，预设只影响脚手架内容，不进入契约字段。

### 2. `ui.slots` 取代 `ui.widgets` + `regions`

页面骨架只在 `ui.slots` 中表达：

```yaml
ui:
  slots:
    toolbar:
      - { id: create_btn, widget: button, variant: primary, triggers: [...] }
    body:
      - id: account_table
        widget: table
        props: { source: list, fields: [...] }
    footer:
      - { id: pager, widget: pagination, props: { source: list } }
```

- 槽位固定为 `header` / `toolbar` / `body` / `aside` / `footer`；`body` 必须非空；每个槽位是有序列表。
- widget 实例直接内联，ID 全页唯一；不再有第二份 `regions` 引用。
- `gen_pages` 按固定槽位顺序渲染，不再读取 `_pages`。

### 3. 读侧模型移入 `ui.sources`

顶层 `sources` 移入 `ui.sources`，语义不变：

- 每个 key 绑定 service + HTTP operation + params；
- 本页 `used_by` 中的每个 GET operation 必须被一个 source 认领；
- table/detail/timeline/chart/pagination 通过 `props.source` 消费；
- `refresh` / `refresh_on_close` 与页面场景的 `then.sources` 仍引用这些 key。

这不是删除读模型，而是把“页面显示什么数据”归入 `ui`。

### 4. `feature.routes` 是唯一挂载源

- 删除 `feature.pages.route`；页面只声明 `presentation`。
- 每个 route 页（`not_found` 例外）必须被恰好一个 `feature.routes` route 挂载；dialog/drawer 不得被挂载。
- `feature.routes.routes[].page` → `feature.pages.<page>` 是唯一方向；不再有 `page.route` 反向字段和双向对账。

### 5. 页面不再声明样式覆盖

- 删除 `page.style` 与 `ui.slots[].style`；页面只选择 widget 与 variant。
- 视觉一致性完全由 `_widgets` 的配方与 `_styles` 的 token 决定；实例级样式覆盖不再作为契约能力。

### 6. 分页只保留页大小

- 删除 `ui.pagination.style` 与 `ui.pagination.param` 这两个固定为 `offset` 的字段；分页协议由 `platform.protocol.http.wire` 统一约定。
- 页面只声明 `limit_default` / `limit_max`。

## 后果

- 页面文件自包含：读一个文件即可知道挂载形态、槽位结构、widget 实例、读侧来源与交互。
- 删除 `_pages.yaml`、`pagedef` 与 `regions` 后，页面结构只有一份来源；新增版式不需要改 checker。
- 结构一致性从“契约强制”降为“设计评审 + `_widgets`/`_styles` 的视觉约束”；这是有意的取舍。
- `contract-check` 保留全部硬校验：widget 注册/放置/renderer、props/triggers/variants、action 绑定、状态承载、operation/协议覆盖、字段来源/敏感级别、GET 认领、场景引用。
- `gen_pages` 生成的页面 meta 不再包含 `layout` / `route`，根节点不再输出 `data-layout`；路由映射只在 `page-registry.ts` 中生成。
- 页面不再支持 `style` 覆盖，样式入口只剩 widget variant 与 `_styles` token。
- `PageShell` 把 `refresh` / `refresh_on_close` 转为 `refresh` 事件（payload `{ page, sources }`）；默认按 `pageMeta.sources` 调 `api.call` 并合并数据；挂载后加载初始 sources，传入 `refresh` prop 可覆盖 refresh 行为；`routeParams` 用于解析 `route.params.*`；`refresh_on_close` 只在带 `calls` 的动作成功后关闭弹窗时触发，取消/遮罩关闭不触发。`props.page` 变化会关闭弹窗、清空旧页 data/state 并重新加载目标页 sources。

## 验证

```bash
make contract-check
make gen-pages-check
make gen-scenarios
make lint
make test-web
make gen-rule-ids
make test-tools
make check-docs
```
