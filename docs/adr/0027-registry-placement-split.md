# 0027 registry 与 placement 分责

- 状态：已采纳
- 日期：2026-12-09
- 关联：`contracts/platform/registry/**`、`contracts/platform/architecture/placement.yaml`、`contracts/_meta/platform.*.yaml`、`contracts/index.yaml`

## 背景

`platform.registry.clients` 与 `platform.registry.modules` 在上一版同时承载了四类事实：

- 身份：client / module 名与稳定 ID；
- 拓扑：client 对应哪些 `project.yaml` 应用、可调用哪些 api；
- 实现进度：`active` / `planned`；
- 物理布局：`dirs` / `files` / `scan` 反向白名单。

这带来三个问题：

1. 职责混合：目录布局变化会改 registry，registry 变化也会牵动布局；`platform.architecture.go_arch` 与 `web_deps` 已经维护了分层目录，形成第二份布局事实。
2. 推测性字段：`planned` 模块必须写出未来的文件名（如 `system.go`、`common.go`），这是猜测，不是可判定事实。
3. 维护成本：文件级清单要求每新增一个测试、shared 组件或 locale 文件都登记 registry；高概率变成高频噪声。

## 决策

### 1. registry 只回答身份、拓扑与进度

`platform.registry.clients.items.<name>` 只保留：

- `status: active | planned`
- `apps: { api: <app>, web: <app> }`
- `apis: [ <api client> ]`

`platform.registry.modules.items[]` 只保留：

- `name`、`summary`
- `status: active | planned`
- `optional: boolean`（可选模块，派生时可删除）

registry 不再出现 `dirs` / `files` / `scan`。

### 2. 目录约束归 `platform.architecture.placement`

新增单例 `platform.architecture.placement`（`contracts/platform/architecture/placement.yaml`），承载：

- `apps.<app>.dirs[]`：每个 `project.yaml` 应用的代码目录；`scan: true` 表示反向目录白名单。
- `modules.root`：模块代码根目录（如 `apps/api/internal/modules`）。

placement 只做**目录级**约束：

- `scan: true` 目录下，新增子目录必须在 `dirs` 登记；文件不逐个登记。
- `scan: false` 目录作为边界，停止递归（generated / shared / 非业务目录）。
- `modules.root` 下的一级目录必须是 `platform.modules.items` 中登记的模块；`active` 模块必须有 `root/<name>` 目录，`planned` 模块可缺省。

### 3. 进度显式、与布局解耦

`active` / `planned` 是 registry 的属性，不从目录是否存在推断；placement 的 `active` 模块目录要求是进度属性的一个消费者，但 registry 不反向要求 planned 条目枚举文件。

### 4. 文件级清单不在契约层

文件级白名单的收益（防止新建文件）小于维护成本与推测性字段的代价。文件级检查交给代码评审、lint 或后续专项工具；契约层只保证目录边界。

## 后果

- `platform.registry.clients`：删除 `clients.defaults`、`dirs`、`files`；保留 `items.status/apps/apis`。
- `platform.registry.modules`：删除 `modules.dirs/files` 与 item 的 `dirs/files`；新增 `items[].optional`。
- 新增 `platform.architecture.placement`、`_meta/platform.architecture.placement.yaml`、checker `placement-registry` 与 `code_placement_test.go`。
- `platform.modules` 的 `module-registry` 规则删除；布局规则迁移到 `placement-registry`。
- `contracts/index.yaml` 新增 placement 条目、enforcement gate 与 orphan 白名单。
- `lefthook` 与 CI 的 `make contract-check` 继续作为“未登记目录”闸门；`apps/**` 变更已在 lefthook 中触发 contract-check。
- `Options.SkipCodeLayout` 仅用于只复制 `contracts/` 的夹具与 `graph.EnumRefs`。

## 否决方案

- **保留文件级 manifest**：最严格，但维护成本高、planned 条目含推测，且与 architecture 重复。
- **registry 保留目录字段，仅移除文件字段**：仍混合职责；目录布局变化仍需改 registry。
- **进度拆到独立 implementation 矩阵**：可行但多一个契约；当前 `status` 放在 registry 的成本最低，先保留。
