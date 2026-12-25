# 文档地图

> AI 进入本仓库的第一站。按顺序读，不要跳读、不要随机翻目录。

---

## 1. 阅读顺序

1. 根 `AGENTS.md` —— 不可协商的硬规则
2. 本文件 —— 地图与任务路由
3. `docs/guides/architecture.md` —— 整体设计与实施进度
4. `contracts/index.yaml` —— **契约索引与关键关联**：按目录树查 id/desc、模板与 gen/test，不读契约正文
5. 写/改契约时：`contracts/README.md` + `index.yaml` + `_meta/<type>.yaml` —— 模型、索引与字段规范
6. 任务对应的 `docs/playbooks/<task>.md`
7. playbook 指定的 2–5 个契约文件
8. 需要决策背景时读 `docs/adr/`

**读取预算**：单个任务最多读 5 个契约文件。超过说明任务粒度过大，先拆任务。

---

## 2. 任务路由

| 要做的事 | 先读 playbook | 再读契约 |
|---|---|---|
| 改任何契约 | `playbooks/contract-change.md` | `contracts/README.md` → `index.yaml` → `_meta/<type>.yaml` → 目标文件 |
| 新增 / 修改客户端或模块 | `contract-change` | `contracts/README.md`（plug 段）、`plug/registry.yaml`、`_meta/plug.registry.yaml` |
| 新增 / 修改 API | `contract-change` + `add-endpoint`（P7） | `contracts/README.md`（biz 段）、`biz/protocols/http/*.yaml`、`plug/registry.yaml`（clients.protocols.http） |
| 新增表 / 迁移 | `contract-change` + `add-table`（P7） | `contracts/README.md`（data 段）、`_meta/data.tables.yaml`、`data/tables/_base.yaml`、`data/tables/*.yaml`、`data/storage.yaml` |
| 改业务规则 / 跨页流程 | `contract-change` + `add-view` | `contracts/README.md`（view 段）、`view/flows/*.yaml`、`biz/services/*.yaml` |
| 改生命周期 | `contract-change` | `biz/lifecycles/*.yaml` |
| 改存储引擎 | `contract-change` | `data/storage.yaml` |
| 新增页面 | `contract-change` + `add-view` | `contracts/README.md`（view 段）、`view/pages/*.yaml`、`view/routes.yaml`、`view/flows/*.yaml` |
| 查 / 改页面 widget 使用 | `contract-change` | `contracts/README.md`（view 段）、`view/widgets.yaml`、`view/pages/*.yaml`、`_meta/_widgets.yaml` |
| 改样式 / 基础值 / 语义颜色 / 品牌配色 / 组件视觉 | `design-styles` | `_meta/_styles.yaml`、`_meta/_widgets.yaml`、`view.pages.yaml`（控件枚举） |
| 改平台约定（错误码 / 权限 / 配置） | `contract-change` | `contracts/README.md`（plug 段）、对应文件 |
| 改测试策略 / 质量门槛 | — | `docs/guides/testing.md`、`scripts/quality/quality.yaml` |
| 新增 / 改名 / 删除 apps 下的目录或文件、登记契约派生关系 | `contract-change` | `contracts/index.yaml`（`apps`）、`_meta/index.yaml`；除 `index` 外每个契约要有真实实现落点（`index-contract-coverage`） |
| 升级工具链 / 宿主工具 / 镜像 / 服务引擎 / 规范 / 依赖库版本 | `contract-change` | `plug/versions.yaml`、`_meta/plug.versions.yaml` |

playbook 未覆盖的任务：**先写 playbook，再动手**。这是硬规则。

---

## 3. 冲突优先级

```
局部 AGENTS.md > 根 AGENTS.md > playbooks > ADR > guides
```

低优先级与高优先级冲突时，以高优先级为准，并修正低优先级文档。

---

## 4. 目录

| 路径 | 内容 | 何时读 |
|---|---|---|
| `docs/guides/architecture.md` | 架构、生成链、实施进度、一致性机制 | 每次任务开始 |
| `docs/guides/testing.md` | 测试入口、质量策略与机器门槛 | 改测试或质量策略时 |
| [`docs/guides/contract-do-not-review.md`](guides/contract-do-not-review.md) | `_meta.do_not` 的落点、设计/流程/安全分类与审查清单 | 新增或复审 `do_not` 时 |
| `contracts/index.yaml` | 契约索引与关键关联：目录树、id/desc、模板/impl、gen/test | 定位契约、模板与生成/测试依据时 |
| `contracts/_meta/<type>.yaml` | 该类型每个字段的语义、生成行为、机器规则、类型级 `do_not` | 写 / 改该类型契约前 |
| `contracts/README.md` | 契约总说明：判定、分组导览、总体建议与禁止事项 | 改契约前 |
| `docs/playbooks/` | 步骤化操作手册 | 执行具体任务时 |
| `docs/adr/` | 已定决策与否决方案 | 想改架构前 |
| `docs/contracts/generated/` | 契约生成的人读视图（禁止手写） | 查生成文档时 |
| `docs/reference/` | 命名、术语、依赖清单 | 查约定时 |

---

## 5. 硬规则速查

- 契约是唯一真相源；`migrations` / `queries` / 类型 / 路由均从 `contracts/` 生成
- 改行为前先改契约，禁止"先写代码后补契约"
- 新建契约用 `make contract-new`，改完跑 `make contract-check`；`make gen` 只负责契约 → 产物
- 禁止手改 `generated/`、`apps/build/contracts/`、`apps/api/scripts/migrations/`
- `view/pages/**` 与 `view/flows/**` 禁止引用 `data.tables` / `data.queries` / `data.storage`
- 跨文件引用写完整契约 ID，不写文件路径；依赖关系由结构化字段自动推导
- 新增依赖必须说明"标准库/现有依赖为何不够"
- 任务超出范围时先停下确认，不要顺手重构
