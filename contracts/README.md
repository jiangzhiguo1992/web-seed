# 契约层（contracts）

> 契约层是跨实现事实的唯一真相源：能被多个实现共同消费、能被机器校验或生成、描述必须成立的事实，而不是实现步骤。

本目录只有这一份 README。分工如下：

| 入口 | 回答什么 |
|---|---|
| 本文件 | 契约是什么、如何分组与选型、总体建议与禁止事项 |
| [`index.yaml`](index.yaml) | 去哪找：按目录树组织的索引与关键关联（ID、模板、生成命令、测试、模板回指的文件簇） |
| [`_meta/<type>.yaml`](_meta/) | 怎么写：每种契约的字段规范、值域、机器规则与类型级 `do_not` |
| `scripts/contract` / `scripts/cmd` | 怎么执行：checker、生成器与测试；已实现的硬约束只在代码与测试中维护，文档不复述 |

`index.yaml` 的 `entries` 按 `contracts/` 目录树组织：key 是目录名或去掉扩展名的文件名；目录值含 `$desc` 和子节点，契约文件值含 `id/desc/meta` 及按需的 `gen/test`，`_meta` 模板值含 `id/desc/impl`。`meta` 指回模板 ID，`impl` 用 entries 点路径由模板指回文件簇（如 `biz.services` 是服务文件簇，`plug.env` 是单文件）；没有实例文件簇的 `_widgets` / `_styles` 不设 `impl`。`gen` / `test` 是写回该契约的生成命令与测试文件关联（旧 enforcement gate 的迁移）。新增、删除或改名文件必须同步 `entries`，索引覆盖全部目录和非隐藏文件，漏项会被校验发现。

key 边界：`_meta` 是扁平目录，文件 key 是完整 stem（可含 `.`）且不允许子目录；其它 key 不得含 `.`，且任何 key 都不能为空、带首尾空白或含 `/`、`\`。同一目录下多个文件不能有相同 stem（如 `a.yaml` 与 `a.md` 并存）；隐藏文件/目录不登记也不能被条目显式命名。`.yaml` / `.yml` 按契约或模板校验；`.md` 与其它非 YAML 文件是文档叶，只写 `desc`。

写或改任何字段前先读对应的 `_meta/<type>.yaml`。操作流程见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md)，设计背景见 `docs/adr/`，实现与生成链见 [`docs/guides/architecture.md`](../docs/guides/architecture.md)。本文件不复述字段手册和命令清单。

## 什么进入 contracts

三条同时成立才是契约：

1. 跨实现被消费（前后端、应用与模块、代码与运维等）；
2. 能被机器校验或生成；
3. 描述“必须成立的事实”，不描述“如何实现”。

不满足的留在 `docs/`：背景、理由、操作步骤、ADR 和解释性文档。纯实现细节——SQL 执行计划、像素级视觉实现、算法与并发实现、CI 流水线、临时计划——也不写进契约。契约决定“能约束什么”，不能替代业务测试、集成测试和真实运行验证。字段语义是否被正确理解、事务边界与并发、性能、真实时序，仍要靠 review、集成/竞态/基准测试和真实用例。

## 总体建议

- **先找要稳定的事实，再选契约类型。** 不要按目录结构、页面布局或代码结构机械映射；先明确谁消费、要防止哪种漂移。
- **先改契约，再改实现。** 需求或规则变化先落到契约；同一个变更闭环交付契约、生成物、实现和测试，不能把实现留到下一次。
- **先扩展现有表达力，不加平行概念。** 表达不了时优先扩展 `_meta/<type>.yaml` 的字段、规则或 `do_not`；确实需要新类型时同时设计规范、校验与测试，不要另起一个“第二真相”。
- **契约不丢信息。** 必须成立的事实应落到结构化字段；不要用原生 DDL 或自由文本替代契约表达力。现有字段不足时先扩展 `_meta`，并用规则或测试锁住。
- **一个事实只写一次。** 可执行规则写 `_meta/<type>.yaml` 的 `rules` 和 checker/test；同类型通用但不可机检的负面指导写该文件的 `do_not`；仅此实例特有的写实例 `do_not`；跨类型原则写本文件。不要重复抄写同一句话。
- **可机检优先，软约束显式。** `_meta` 的 `rules` 必须绑定真实存在的 `implemented_by`；不能机器判定的只能留在 `do_not` 或本文件，不能伪装成规则。
- **派生字段不手写。** `generated: true` 的字段和反向索引由生成器写回；操作步骤与命令顺序见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 与 `Makefile`。不要手改生成物或投影物。
- **ID 稳定，引用写 ID。** 契约 ID 是跨文件引用的稳定身份；发布后不改名，改名用新 ID 并把旧 ID 标为 `deprecated`。跨文件引用只写契约 ID，不写文件路径。
- **破坏性变更先答四问。** 是否破坏兼容、是否需要新版本、是否需要数据迁移、影响面是什么；按 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 处理，不能用文档补丁掩盖 API 或数据破坏。
- **弃用要留窗口。** API 字段至少保留 90 天，契约条目至少保留一个发布版本；改 ID、删字段、改枚举值或改错误码含义需要额外评审并说明影响面。
- **用反例守住易错点。** 高风险契约至少有一个能被识别的反例；能机检的进入 checker/test，不能机检的进入 `do_not`。
- **按内聚拆分。** 一个文件按业务内聚承载一类事实；不要为了行数硬切，也不要拆成要同时读五个以上文件才能理解一个概念。
- **为事故沉淀回归。** 发现 AI 或实现反复出错，优先补一条具体的 `do_not` 或新增能失败的 checker/test；只写口头提醒不算沉淀。
- **stability 只表示成熟度。** `draft` / `stable` / `deprecated` 不豁免任何校验；`stable` 或 `deprecated` 由人评定，生成器只产出 `draft`。

## 全局禁止事项

- 禁止先写实现再补契约；禁止只改契约或只改实现而不同步其余部分。
- 禁止手改生成字段、生成物和投影物；禁止通过修改生成物来消除报错。
- 禁止把 `_meta` 或脚本里已经表达的硬约束再抄进本文件、`do_not` 或注释；重复内容以 `_meta` / 校验为准并删除。
- 禁止把不可机检的建议写进 `_meta.rules`；禁止只写 `rules` 不写 checker/test；禁止为通过校验而删规则、削弱断言或伪造实现。
- 禁止在 `_meta` 下另建 `schema/`、`templates/` 或目录级索引的第二份字段规范；`_meta/<type>.yaml` 是唯一维护点。
- 禁止把需要被引用、执行或校验的业务规则只留在注释、描述或临时计划里；应落到有稳定 ID 的契约锚点。
- 禁止用自报的强度标签代替真实校验；有没有生成器、校验规则和测试，以工具链和测试的实际执行结果为准。

## 分组与契约类型

下面是契约类型导览，只回答“它解决什么问题、何时用它”。字段形状、取值、机器规则和类型级 `do_not` 一律看对应的 `_meta/<type>.yaml`。

分层依赖只有一条链：

```text
view ──> biz ──> data
plug：横切约束，只被引用、不反向依赖业务；plug.inits 是启动入口例外
```

### data：持久化事实与读写形状

data 在依赖链末端，描述数据库里有什么、业务如何读取和解释它，以及一次读写涉及哪些表和列。它不负责业务行为、写编排、部署或运行时。

| 契约 | 回答什么 |
|---|---|
| `data.tables` | 物理表：列、约束、索引；表是写形状的源 |
| `data.entities` | 业务读模型：字段来源、关系、跨字段校验；不新增写模型 |
| `data.queries` | 一次读写的输入、输出与表/索引/缓存/归档引用 |
| `data.enums` | 跨端枚举词汇：值、code、名称与生命周期引用 |
| `data.storage` | 单例：存储引擎、ID 生成、保留、缓存、对象存储、归档 |
| `data.types` | 单例：项目级自定义值类型词汇 |

`data/tables/_base.yaml` 与 `data/entities/_base.yaml` 是固定基类，不是物理表或实体。

**放置判据**：数据库能拒绝的放 `tables` 的约束/索引；多列、多表的数据形状放 `entities` 的校验；谁在什么条件下能做什么放 `view.flows`；一次读写的形状放 `queries`；引擎、保留、缓存、归档放 `storage`；值域词汇放 `types` / `enums`；状态随时间的迁移放 `biz.lifecycles`。

**命名**：模块名用单数（如 `account`）；集合字段和动作名按语义保留复数（如 `accounts` / `listAccounts`）。时间/ID 约定、表列取值等类型级指导见 `_meta/data.tables.yaml` 的 `do_not`；迁移步骤见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) §7。

### biz：可调用能力、状态与触发

biz 描述系统提供哪些可调用单元、实体状态如何变化、有哪些异步任务与协议边界。业务规则和用户流程在 `view.flows`，持久化形状在 `data`。

| 契约 | 回答什么 |
|---|---|
| `biz.services` | 服务、步骤和本地 schema；同步能力与编排 |
| `biz.lifecycles` | 实体状态机：创建、状态转换、销毁与前置门禁 |
| `biz.queues` | 消息队列：事件广播与命令投递、发布者与消费者 |
| `biz.crons` | 周期任务及其调度、并发和启停关系 |
| `biz.routes` | 协议入口路由策略：client、版本、路径、认证、弃用 |
| `biz.protocols.http` | 入站 HTTP 绑定：请求/响应形状到 service 的映射 |
| `biz.protocols.external` | 出站外部协议：请求/响应、鉴权和错误映射 |

**选型起点**：同步复用与编排用 service；状态随操作迁移用 lifecycle；异步事实或削峰用 queue；周期执行用 cron；对外暴露用入站 HTTP + routes；调用第三方用 external protocol。协议层只表达暴露或调用差异，不承载业务编排。

### view：用户功能与交互结构

view 描述路由挂载、页面/内联页面/弹窗容器、用户可执行的 flow、topic 订阅与 widget 使用。它表达“做什么、如何连通”，不规定视觉实现。

| 契约 | 回答什么 |
|---|---|
| `view.routes` | client 的路由挂载、重定向、404 与公共错误码的视图处理 |
| `view.pages` | 页面容器：`info`、`ui`、`sources`、`actions` |
| `view.iframes` | 可嵌入、可独立路由的内联页面容器 |
| `view.popups` | 弹窗/抽屉容器 |
| `view.flows` | 用户操作、参数、步骤、导出与前端规则 |
| `view.topics` | 按 client 归属的 topic 及订阅关系 |
| `view.widgets` | 页面 widget 使用注册（生成物） |

**页面契约与视觉实现的边界**：`view.pages` / `view.iframes` / `view.popups` 只声明 widget 身份、variant、`bind` 到 `sources`/`info` 的关系，以及动作和生命周期等结构事实；不声明 `_widgets` 的视觉属性、组件 props/slots，也不规定 widget 内部子部件与数据的映射。展示哪些已绑定字段、如何组织内部部件、如何布局与呈现是**实现层的职责**：实现必须消费并展示 `bind` 指定的全部数据，不能以“契约没有规定怎么展示”为由漏展示。要改数据内容就改 `sources`、字段和 `bind`；要改视觉表现就改 widget 实现或样式系统，不回写容器契约。

widget 的定义、组件接口和视觉配方在 `_meta/_widgets.yaml`，全局样式词汇在 `_meta/_styles.yaml`，不属于页面实例。

### plug：横切平台约定

plug 被所有业务层引用，自身不反向引用 `data` / `biz` / `view`；`plug.inits` 作为启动入口是例外。它承载身份、环境、协议、安全、可观测与工程约束。

| 契约 | 回答什么 |
|---|---|
| `plug.inits` | 系统启动编排：后端初始化与前端恢复流程 |
| `plug.registry` | 终端与模块注册表：身份、归属和清单 |
| `plug.env` | 环境清单与部署配置 |
| `plug.configs` | 平台配置参数注册表与默认值/边界 |
| `plug.errors` | 错误码：wire / backend / frontend 三类 |
| `plug.i18n` | 文案、locale 与展示格式 |
| `plug.protocol.http.request` / `response` / `middleware` | HTTP 请求头、响应与状态码、中间件管线 |
| `plug.access` | 入口限流与审计策略 |
| `plug.rbac` | 权限点目录与 requirements 权限要求索引 |
| `plug.logs` | 实现层日志字段切面与 PII 标记 |
| `plug.architecture` | `apps/` 源码目录树、文件映射与目录级依赖 |
| `plug.versions` | 全仓外部工具链、工具、镜像、服务与依赖版本矩阵 |

平台约定中的“实现要遵守但无法由字段结构机检”的内容放在各 `_meta/plug.*.yaml` 的 `do_not`，不在本文件重复。

## 约束写在哪

| 性质 | 唯一落点 |
|---|---|
| 可生成、可机器校验的类型规则 | `_meta/<type>.yaml` 的 `rules` + checker/test（`implemented_by` 必须对应真实规则） |
| 同类型通用、但无法机检的负面指导 | 每个 `_meta/*.yaml` 的 `do_not`（必填、非空；以 `[设计]` / `[流程]` / `[安全]` 开头；不复述字段、rules 或脚本已表达的约束） |
| 仅此实例特有的负面指导 | 该实例的 `do_not`，必须提到本实例的具体标识 |
| 跨类型原则、选型与设计建议 | 本 README |
| 背景、流程、决策与取舍 | `docs/`（playbook / ADR / guides） |

`_meta.do_not` 的分类定义、落点判定与逐项审查见 [`docs/guides/contract-do-not-review.md`](../docs/guides/contract-do-not-review.md)。审查用 `make audit-do-not`（提示），硬门槛由 `make contract-check` 承担。

补充规则：

- 契约字段名就是目标代码标识符。设计时按落点直接写名，生成器不做大小写转换；具体命名规则以各 `_meta` 中字段的 `pattern`、`description` 和规则为准。
- 新增 `_meta` 字段、规则或词汇前先确认有消费者：生成器、checker 或测试。没有执行者的定义不要加进契约；`_meta` 只放类型规范与规则，不放业务实例。
- 修改 `_meta` 的字段或规则后按 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 与 `Makefile` 重新生成规则表/常量并校验；新增或修改 `do_not` 不需要生成器。
- 不要在实例 `do_not` 抄写类型级 `do_not` 或本文件的通用条款；同一句话只应在一个适用的最小范围出现。
- 机器规则和测试必须能失败：新增 `rules` 时同时实现 checker 断言与测试，删除规则时同步删除实现和测试；不要让规则文本存在而无人执行。
