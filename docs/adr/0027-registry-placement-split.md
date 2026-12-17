# 0027 registry 与 placement 分责

> 2026-12-17 复核：`platform.registry` 的 `clients[].status` / `modules[].status` 已按 ADR 0060 删除；本文中关于 status 的描述仅作为历史决策记录。
> 2026-12-16 后续变更：[ADR 0052](0052-platform-architecture-tree-contract.md) 将架构契约合并为单例 `platform.architecture`（全量 tree + relations + dependencies）；本文涉及的旧 layout/dependencies 路径与字段仅作历史记录。


> 2026-12-10 修订：`feature.pages.info.clients` 与 `cap.protocols.http.mount.clients` 已删除；文件头 `owner_client` 是唯一 client 归属，页面/流程/HTTP 文件与 routes、协议、project app 的一致性由 checker 直接对账。
>
> 2026-12-16 状态：本文由 [ADR 0048](0048-architecture-contract-consolidation.md) 取代。`platform.architecture.placement` 已改为 `platform.architecture.layout`，`go_arch` / `web_deps` 合并为 `platform.architecture.dependencies`，旧规则 `placement-registry` / `architecture-refs` / `architecture-module-deps` 与旧 checker 已删除；下文保留历史决策。

- 状态：已采纳
- 日期：2026-12-09
- 关联：`contracts/platform/registry.yaml`、`contracts/platform/architecture/placement.yaml`、`contracts/_meta/platform.*.yaml`、`contracts/index.yaml`

## 背景

`platform.registry.clients` 与 `platform.registry.modules` 在上一版同时承载了四类事实：

- 身份：client / module 名与稳定 ID；
- 拓扑：client 对应哪些 `project.yaml` 应用、可调用哪些 api；
- 实现进度：`planning / planned / developing / developed / testing / tested / preview / released`；
- 物理布局：`dirs` / `files` / `scan` 反向白名单。

这带来三个问题：

1. 职责混合：目录布局变化会改 registry，registry 变化也会牵动布局；`platform.architecture.go_arch` 与 `web_deps` 已经维护了分层目录，形成第二份布局事实。
2. 推测性字段：`planning` / `planned` 模块必须写出未来的文件名（如 `system.go`、`common.go`），这是猜测，不是可判定事实。
3. 维护成本：文件级清单要求每新增一个测试、shared 组件或 locale 文件都登记 registry；高概率变成高频噪声。

## 决策

### 1. registry 只回答身份、模块归属与进度

`platform.registry.clients.<client>` 只保留：

- `status: planning | planned | developing | developed | testing | tested | preview | released`
- `modules: [ <module> ]`

`platform.registry.modules.<module>` 只保留：

- `summary`（键名即 name）
- `status: planning | planned | developing | developed | testing | tested | preview | released`

registry 不再出现 `dirs` / `files` / `scan`。

### 2. 目录约束归 `platform.architecture.placement`

新增单例 `platform.architecture.placement`（`contracts/platform/architecture/placement.yaml`），承载：

- `apps.<app>.dirs[]`：每个 `project.yaml` 应用的代码目录；`scan: true` 表示反向目录白名单。
- `modules.root`：模块代码根目录（如 `apps/api/internal/modules`）。

placement 只做**目录级**约束：

- `scan: true` 目录下，新增子目录必须在 `dirs` 登记；文件不逐个登记。
- `scan: false` 目录作为边界，停止递归（generated / shared / 非业务目录）。
- `modules.root` 下的一级目录必须是 `platform.registry.modules` 中登记的模块；模块目录存在性不按 status 推断；status 只是进度元数据。

### 3. 进度显式、与布局解耦

`status` 是 registry 的属性，不从目录是否存在推断；placement 不再消费 status；registry 不要求 `planning` / `planned` 条目枚举文件。

### 4. 文件级清单不在契约层

文件级白名单的收益（防止新建文件）小于维护成本与推测性字段的代价。文件级检查交给代码评审、lint 或后续专项工具；契约层只保证目录边界。

## 后果

- `platform.registry.clients`：删除 `clients.defaults`、`dirs`、`files`；保留 `clients.<client>.status/modules`，模块引用使用 module 名（其他契约仍用 `platform.registry.modules.<module>` 全路径）。
- `platform.registry.modules`：删除 `modules.dirs/files` 与 item 的 `dirs/files`；`modules.<module>.optional` 已在四次增补删除；新增 `modules.<module>.clients`，client 引用使用 client 名（其他契约仍用 `platform.registry.clients.<client>` 全路径）。
- 新增 `platform.architecture.placement`、`_meta/platform.architecture.placement.yaml`、checker `placement-registry` 与 `code_placement_test.go`。
- `platform.registry.modules` 的 `module-registry` 规则删除；布局规则迁移到 `placement-registry`。
- `contracts/index.yaml` 新增 placement 条目、enforcement gate 与 orphan 白名单。
- `lefthook` 与 CI 的 `make contract-check` 继续作为“未登记目录”闸门；`apps/**` 变更已在 lefthook 中触发 contract-check。
- `Options.SkipCodeLayout` 仅用于只复制 `contracts/` 的夹具与 `graph.EnumRefs`。

## 否决方案

- **保留文件级 manifest**：最严格，但维护成本高、planning / planned 条目含推测，且与 architecture 重复。
- **registry 保留目录字段，仅移除文件字段**：仍混合职责；目录布局变化仍需改 registry。
- **进度拆到独立 implementation 矩阵**：可行但多一个契约；当前 `status` 放在 registry 的成本最低，先保留。

## 增补（2026-12-09）

- registry 集合字段从 `items` 改为 `clients` / `modules`，item 字段直接挂在集合下；模块以 map 键为模块名，不再重复 `name`。
- `clients.<client>.modules` 与 `modules.<module>.clients` 记录同一张 client↔module 矩阵，由 `client-module-binding` 校验双向一致；任何 status 都不影响一致性。
- 当前矩阵：`admin` 使用 `system/common/stats/account/notice`；`web`、`mobile` 使用 `common/account/notice`。矩阵是产品归属，不是代码目录所有权；代码落点仍由 placement 管理。

## 二次增补（2026-12-09）

- `clients.<client>` 删除 `apps` 与 `apis`：不再把 client 绑定到 `project.yaml` 应用，也不维护 web 端可调用的 API client 白名单。这两项对当前单一 client 没有实际约束，且与 `project.yaml` 的应用拓扑重复。
- 所有已登记 client 均可参与 routes/pages/protocol 引用校验，status 不作为引用依据。
- `client-registry` 规则与 `checkClientRegistry` 删除；`client-binding` 只保留 routes/pages 与已登记 client 的双向绑定。
- 代价：client 不再区分 api/web，也不再限制某个 web client 可调用哪些 api client；如果未来出现多 client 且需要区分，应新增独立字段而不是恢复 `apps`/`apis`。

## 三次增补（2026-12-09）

- `platform/registry/clients.yaml` 与 `platform/registry/modules.yaml` 合并为 `contracts/platform/registry.yaml`，契约 ID 为 `platform.registry`；对应字段规范合并为 `contracts/_meta/platform.registry.yaml`。
- `platform/registry/components.yaml` 移至 `contracts/platform/architecture/components.yaml`，`platform.architecture.components` ID 随之更新（原 `platform.components`），`_meta` 同步改 `targets` 与 `const`。
- 删除 `contracts/platform/registry/` 目录；代码与文档中的引用统一为 `platform.registry.clients` / `platform.registry.modules`。ADR 0025 中的 `platform.clients` / `platform.modules` ID 由 `platform.registry` 取代；`platform.components` ID 改为 `platform.architecture.components`。

## 四次增补（2026-12-09）

- registry 内部矩阵 `clients.<client>.modules` / `modules.<module>.clients` 只写 name，不写全路径；其他契约仍使用 `platform.registry.clients.<name>` / `platform.registry.modules.<name>` 全路径。
- 删除 `modules.<module>.optional`；模块删除由派生项目直接删除目录与契约完成，不再保留 optional 标记。
- `status` 从 `active | planned` 扩展为 `planning | planned | developing | developed | testing | tested | preview | released`（规划中 / 规划完 / 开发中 / 开发完 / 测试中 / 测试完 / 预览版 / 正式版）。
- status 只是进度元数据，不参与 routes/pages/protocol 引用校验，也不决定模块代码目录是否存在。

## 五次增补（2026-12-09）

- `clients.<client>` 新增 `summary`，位于 `status` 之前。
- `clients.<client>` 新增契约索引：`pages / flows / protocols`；`protocols` 为协议类型 → 协议 ID 列表，当前仅 `http`，按 `owner_client` 校验。规则 `client-inventory`。
- `modules.<module>` 新增契约索引：`protocols / services / lifecycles / queries / entities / tables / enums`；`protocols` 按 `owner_module` 校验。规则 `module-inventory`。
- 索引与文件双向校验：列表项必须存在、owner 与归属一致、全仓恰好出现一次；反向要求每个对应文件被登记。协议同时出现在 client 与 module 两侧。
- `feature.pages` / `feature.flows` / `cap.protocols.*` 文件头新增 `owner_client`，位于 `summary` 之后；必须指向已登记 client。`info.clients` / `mount.clients` 已删除，页面/流程/HTTP 文件与 routes、协议、project app 的一致性由 checker 直接对账。规则 `owner-client`。
- `feature.flows` 删除 `owner_module`；流程归属改由 `owner_client` + registry `clients.*.flows` 索引表达。
- `owner_module` 仍用于 capabilities / data / platform.errors / platform.i18n，并由 `checkModules` 校验是否悬空。
