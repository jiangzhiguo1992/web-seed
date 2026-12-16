> **已被 [ADR 0029](0029-http-platform-contract-consolidation.md) 取代**：HTTP 平台契约已合并为 `request` / `response` / `route` / `middleware`，本文中的旧文件路径与类型名仅作历史记录。
> 2026-12-16 后续变更：[ADR 0052](0052-platform-architecture-tree-contract.md) 将架构契约合并为单例 `platform.architecture`（全量 tree + relations + dependencies）；本文涉及的旧 layout/dependencies 路径与字段仅作历史记录。


# 0025 平台契约目录按变更轴组织

> 已被 ADR 0028 取代：`contracts/platform/protocol/http/` 拆分为 8 个变更轴文件，旧 `http_conventions.yaml` 与 `versioning.yaml` 已删除。本文保留当时的布局决策。
>
> 2026-12-16 补充：架构契约已由 [ADR 0048](0048-architecture-contract-consolidation.md) 收敛为 `architecture/layout.yaml` + `architecture/dependencies.yaml`，版本矩阵归 `platform.versions`；组件清单曾归 `platform.components`，后由 [ADR 0051](0051-derive-uikit-components-from-exports.md) 删除并改为从 ui-kit 索引导出自动推导。本文中的旧 ID 与路径仅作历史记录。

- 状态：Accepted
- 日期：2026-12-08
- 关联：`contracts/platform/**`、`contracts/_meta/platform.*.yaml`、`contracts/index.yaml`

## 背景

`contracts/platform/` 直接平铺了 8 个根文件，混合了三种不同的变更轴：

- 线上协议：`http/*.yaml`
- 项目组成：`clients.yaml`、`modules.yaml`、`components.yaml`
- 运行环境：`environments.yaml`、`env.json`、`backup.yaml`、`secrets.yaml`
- 验证策略：`quality/quality.yaml`

`environments.yaml` 与 `config/env.json` 强耦合（`APP_ENV` 的 enum 必须等于 environments 的 name），却被拆在两个目录；`quality.yaml` 是 CI/测试策略，与运行环境无关。`project/` 作为目录名会与根 `contracts/project.yaml` 语义重叠。

## 决策

平台目录按"什么时候会一起改"分，而不是按文件数量分：

```text
contracts/platform/
├── README.md
├── protocol/
│   └── http/*.yaml              # wire / errors / headers / middleware / security / routing / versioning / openapi
├── registry/
│   ├── clients.yaml             # 消费端注册表
│   ├── modules.yaml             # owner_module 注册表
│   └── components.yaml          # ui-kit 组件清单
├── runtime/
│   ├── environments.yaml        # 运行环境与差异
│   ├── env.json                 # 环境变量 schema
│   ├── backup.yaml              # 备份与恢复
│   └── secrets.yaml             # 密钥生命周期
├── errors/                      # 错误词汇表（wire + internal）
├── security/                    # 权限、认证、入口、审计、会话
├── observability/               # 日志、指标、追踪、SLO
├── i18n/                        # _base.yaml + 按模块拆分的文案文件
├── architecture/
└── quality/quality.yaml         # 验证策略：覆盖率、必测项、CI jobs/gates
```

## 理由

- **protocol**：协议变更时一起改；消费方是 API 生成器与 web client。`versioning` 定义 API 版本、兼容检测与 `Deprecation/Sunset` 头，属于线上协议。
- **registry**：新增 app / 模块 / 组件时一起改；三个文件都是"项目里有什么、谁拥有/消费"的注册表。不叫 `project`，避免与 `contracts/project.yaml` 混淆。
- **runtime**：部署形态与环境变量变更时一起改；`environments.yaml` 与 `env.json` 必须同目录才能保证 `APP_ENV` 枚举与 environments 同步。
- **errors**：失败语义变更时改；它同时服务 wire 与 internal，不属于单一协议，因此不放进 `protocol/`。
  - 2026-12-09 更新：错误词汇仍留在 `errors/`；HTTP `biz_code/status` 与 `wire_mapping_fallback` 已迁入 `protocol/http/errors.yaml`。
- **quality/quality.yaml**：验证策略是独立关注点，不属于 runtime，也不属于 environment；单文件先放独立目录，等真的拆 coverage/gates 再增文件。

## 身份与存储分离

目录是物理存储，ID 是语义身份。本次只改 `targets.dir` 与文件路径；以下为当时的平台契约 ID（后续 ADR 0027 将 clients/modules 合并为 `platform.registry`，components 改为 `platform.architecture.components`）：

- `platform.protocol.http.*`
- `platform.protocol.http.versioning`
- `platform.registry`（原 `platform.clients` + `platform.modules`）
- `platform.architecture.components`（原 `platform.components`）
- `platform.env`
- `platform.config.env`
- `platform.quality`

`contracts/_meta/` 保持扁平（`LoadSchemaByType` 只扫描 `contracts/_meta/*.yaml`）；不因为实例目录变化而重命名 meta 类型，也不把目录写进 ID。

错误项的 ID 是 `platform.errors.<module>.errors.<CODE>`：文件 stem 即模块，模块参与身份；每个错误文件 stem 必须与 `platform.registry.modules` 一一对应；详见 ADR 0024。

## 后果

- 目录移动不改变生成物（OpenAPI / 场景 / 模型）；`make gen-check` 必须字节一致。
- 需要同步更新 checker / 生成器的硬编码路径、`contracts/index.yaml`、README、ADR 与 guides 的路径引用。
- `platform/runtime/env.json` 的 JSON Schema `$id` 更新为新路径，但 `x-contract-id` 仍为 `platform.config.env`（语义 ID 不随路径变化）。
