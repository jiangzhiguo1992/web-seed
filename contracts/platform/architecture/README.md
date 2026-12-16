# architecture

`contracts/platform/architecture/` 只放**架构约束**，按两条稳定的变更轴拆成两份契约：

| 文件 | 契约 ID | 职责 |
|---|---|---|
| `layout.yaml` | `platform.architecture.layout` | 仓库布局：根目录白名单、固定路径、目录增长边界（open/closed/模块目录）、派生与关联关系 |
| `dependencies.yaml` | `platform.architecture.dependencies` | 依赖约束：源文件分层、层间依赖、每层可导入的库、禁止导入的库（含文件级例外） |

不属于这两条轴的契约不放在这里：

- 开发环境与依赖库版本矩阵归 `platform.versions`（`contracts/platform/versions.yaml`）。

ui-kit 组件清单不是契约：其 `name → kind/path` 由 `apps/web/packages/ui-kit/src/index.ts` 的公开导出自动推导，供 widget 渲染校验与 `gen_widgets` 导入生成使用。架构目录不承载实现侧资产清单。

`layout.yaml` 的 `fixed` 表示路径固定不可移动/删除；`zones.policy=open` 允许按 `files`/`dirs` 规则自由创建目录与文件；
`zones.policy=closed` 只允许 `allow` 中的直接子项；`relations.kind=derives` 声明生成物来源，`associates` 声明关联关系。
新增或移动目录、文件前先读本目录两份契约与 `_meta/platform.architecture.*.yaml` 的规则说明。

需要给单个文件单独授权依赖库时，新增一个精确路径的 layer，并在原 layer 的 `exclude` 中剔除该文件（避免“一个文件命中多层”报错）：
`layers[].exclude` 支持 `*`/`**` glob；`forbidden_imports[].except` 只放开禁止项，不放宽 `packages` 白名单。
`relations[].command` 必须是 `make gen` 直接调用的目标；只加到 Makefile、未接入 `make gen` 的孤立生成目标会被拒绝。
