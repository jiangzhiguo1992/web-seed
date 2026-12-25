# 契约层（contracts）

> 契约层是跨实现事实的唯一真相源：能被多个实现共同消费、能被机器校验或生成、描述必须成立的事实，而不是实现步骤。

## 目录

- [简介](#简介)
- [入口](#入口)
- [指导建议](#指导建议)
- [禁止事项](#禁止事项)
- [契约清单](#契约清单)
- [参考文档](#参考文档)

## 简介

本目录只有这一份 README。它回答契约是什么、如何分组与选型、总体建议与禁止事项；具体入口、字段规范和执行工具见下一节。

**什么进入 contracts**：以下三条同时成立才是契约：

1. 跨实现被消费（前后端、应用与模块、代码与运维等）；
2. 能被机器校验或生成；
3. 描述“必须成立的事实”，不描述“如何实现”。

不满足的留在 `docs/`：背景、理由、操作步骤、ADR 和解释性文档。纯实现细节——SQL 执行计划、像素级视觉实现、算法与并发实现、CI 流水线、临时计划——也不写进契约。契约决定“能约束什么”，不能替代业务测试、集成测试和真实运行验证。字段语义是否被正确理解、事务边界与并发、性能、真实时序，仍要靠 review、集成/竞态/基准测试和真实用例。

## 入口

| 入口 | 回答什么 |
|---|---|
| 本文件 | 契约是什么、如何分组与选型、总体建议与禁止事项 |
| [`index.yaml`](index.yaml) | 去哪找：`contracts/` 目录树中每个契约/模板的 ID、模板、生成与测试证据，以及 `apps/` 全量目录文件清单、约束类别与关联 |
| [`_meta/index.yaml`](_meta/index.yaml) | 索引怎么写：`contracts` 与 `apps` 两棵目录树的字段、枚举与机器规则 |
| [`_meta/<type>.yaml`](_meta/) | 怎么写：每种契约的字段规范、值域、机器规则与类型级 `do_not` |
| [`scripts/contract`](../scripts/contract) / [`scripts/cmd`](../scripts/cmd) | 怎么执行：checker、生成器与测试；已实现的硬约束只在代码与测试中维护，文档不复述 |
| [`Makefile`](../Makefile) | 操作命令入口；生成与校验命令以它为准 |

[`index.yaml`](index.yaml) 的 `contracts` 按 `contracts/` 目录树组织：key 是目录名或去掉扩展名的文件名；目录值含 `$desc` 和子节点，契约文件值含 `id/desc/meta` 及按需的 `gen/test`，`_meta` 模板值含 `id/desc/impl`。`meta` 指回模板 ID，`impl` 用 `contracts` 点路径由模板指回文件簇（如 `biz.services` 是服务文件簇，`plug.env` 是单文件）；没有实例文件簇的 `_widgets` / `_styles` 不设 `impl`。`gen` / `test` 是写回该契约的生成命令与测试文件关联。新增、删除或改名文件必须同步 `contracts`，索引覆盖全部目录和非隐藏文件，漏项会被校验发现。

`index.yaml` 的 `apps` 与 `contracts` 平级，逐项列出 `apps/` 下所有目录和文件：

- key 仍是树的路径：目录 key 是目录名，值含 `$props` 与子节点；文件 key 是完整文件名（含扩展名），值直接写属性。目录和文件都使用 `desc`、`kind`、`ignore`、`contracts`、`gen`、`test` 这组属性（目录写在 `$props` 里），所有真实条目都必须登记，包括 `.gitkeep`；`ignore` 为 `git` 或 `all` 的条目可以不存在，目录不展开子项。
- `kind` 只有三种：`infra` = 项目基建目录和文件；`contract` = 契约约束和派生的目录或文件；`free` = 无约束的自由目录或文件。`kind: contract` 必须同时声明 `contracts` 与 `gen`：`contracts` 是约束或派生该条目的契约文件/模板 ID 列表（必须存在于 `contracts` 树），`gen` 是生成它的 make 命令列表（必须是 Makefile 中存在的目标）。
- `ignore` 只有四种：`none` = 正常受约束；`git` = 仅 Git 忽略的本地产物；`ai` = 仅对 AI 隐藏但 Git 跟踪；`all` = Git 与 AI 都忽略。依赖目录、构建输出、覆盖率文件等本地产物用 `ignore: all` 标注，不逐文件展开。
- `test` 与 `contracts` 条目的 `test` 格式相同（存在的 Go `_test.go` 路径）。`apps` 只登记目录/文件和契约、生成、测试关联，不再承载源码依赖方向、import 白名单或目录增长规则。

`index.yaml` 的契约树 key 边界：`_meta` 是扁平目录，文件 key 是完整 stem（可含 `.`）且不允许子目录；其它 key 不得含 `.`，且任何 key 都不能为空、带首尾空白或含 `/`、`\`。同一目录下多个文件不能有相同 stem（如 `a.yaml` 与 `a.md` 并存）；隐藏文件/目录不登记也不能被条目显式命名。`.yaml` / `.yml` 按契约或模板校验；`.md` 与其它非 YAML 文件是文档叶，只写 `desc`。`apps` 树按另一套规则校验：目录名可含 `.`，文件名保留扩展名，隐藏文件（如 `.dockerignore`、`.gitkeep`）也逐项登记。

写或改任何字段前先读对应的 `_meta/<type>.yaml`；索引字段先读 [`_meta/index.yaml`](_meta/index.yaml)。操作流程见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md)，设计背景见 [`docs/adr/`](../docs/adr/)，实现与生成链见 [`docs/guides/architecture.md`](../docs/guides/architecture.md)。本文件不复述字段手册和命令清单。

## 指导建议

- **先找要稳定的事实，再选契约类型。** 不要按目录结构、页面布局或代码结构机械映射；先明确谁消费、要防止哪种漂移。
- **先改契约，再改实现。** 需求或规则变化先落到契约；同一个变更闭环交付契约、生成物、实现和测试，不能把实现留到下一次。
- **先扩展现有表达力，不加平行概念。** 表达不了时优先扩展 `_meta/<type>.yaml` 的字段、规则或 `do_not`；确实需要新类型时同时设计规范、校验与测试，不要另起一个“第二真相”。
- **契约不丢信息。** 必须成立的事实应落到结构化字段；不要用原生 DDL 或自由文本替代契约表达力。现有字段不足时先扩展 `_meta`，并用规则或测试锁住。
- **一个事实只写一次。** 可执行规则写 `_meta/<type>.yaml` 的 `rules` 和 checker/test；同类型通用但不可机检的负面指导写该文件的 `do_not`；仅此实例特有的写实例 `do_not`；跨类型原则写本文件。不要重复抄写同一句话。
- **可机检优先，软约束显式。** `_meta` 的 `rules` 必须绑定真实存在的 `implemented_by`；不能机器判定的只能留在 `do_not` 或本文件，不能伪装成规则。
- **派生字段不手写。** `generated: true` 的字段和反向索引由生成器写回；操作步骤与命令顺序见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 与 [`Makefile`](../Makefile)。不要手改生成物或投影物。`apps` 里由契约派生的条目必须通过 `contracts` 与 `gen` 标明来源，不能只写一句“禁止手改”。
- **ID 稳定，引用写 ID。** 契约 ID 是跨文件引用的稳定身份；发布后不改名，改名用新 ID 并把旧 ID 标为 `deprecated`。跨文件引用只写契约 ID，不写文件路径。
- **破坏性变更先答四问。** 是否破坏兼容、是否需要新版本、是否需要数据迁移、影响面是什么；按 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 处理，不能用文档补丁掩盖 API 或数据破坏。
- **弃用要留窗口。** API 字段至少保留 90 天，契约条目至少保留一个发布版本；改 ID、删字段、改枚举值或改错误码含义需要额外评审并说明影响面。
- **用反例守住易错点。** 高风险契约至少有一个能被识别的反例；能机检的进入 checker/test，不能机检的进入 `do_not`。
- **按内聚拆分。** 一个文件按业务内聚承载一类事实；不要为了行数硬切，也不要拆成要同时读五个以上文件才能理解一个概念。
- **为事故沉淀回归。** 发现 AI 或实现反复出错，优先补一条具体的 `do_not` 或新增能失败的 checker/test；只写口头提醒不算沉淀。
- **stability 只表示成熟度。** `draft` / `stable` / `deprecated` 不豁免任何校验；`stable` 或 `deprecated` 由人评定，生成器只产出 `draft`。

分层依赖只有一条链：

```text
view ──> biz ──> data
plug：横切约束，只被引用、不反向依赖业务；plug.inits 是启动入口例外
```

### data：持久化事实与读写形状

data 在依赖链末端，描述数据库里有什么、业务如何读取和解释它，以及一次读写涉及哪些表和列。它不负责业务行为、写编排、部署或运行时。

- `data/tables/_base.yaml` 与 `data/entities/_base.yaml` 是固定基类，不是物理表或实体。
- **放置判据**：数据库能拒绝的放 `tables` 的约束/索引；多列、多表的数据形状放 `entities` 的校验；谁在什么条件下能做什么放 `view.flows`；一次读写的形状放 `queries`；引擎、保留、缓存、归档放 `storage`；值域词汇放 `types` / `enums`；状态随时间的迁移放 `biz.lifecycles`。
- **命名**：模块名用单数（如 `account`）；集合字段和动作名按语义保留复数（如 `accounts` / `listAccounts`）。时间/ID 约定、表列取值等类型级指导见 `_meta/data.tables.yaml` 的 `do_not`；迁移步骤见 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) §7。

### biz：可调用能力、状态与触发

biz 描述系统提供哪些可调用单元、实体状态如何变化、有哪些异步任务与协议边界。业务规则和用户流程在 `view.flows`，持久化形状在 `data`。

**选型起点**：同步复用与编排用 service；状态随操作迁移用 lifecycle；异步事实或削峰用 queue；周期执行用 cron；对外暴露用入站 HTTP + routes；调用第三方用 external protocol。协议层只表达暴露或调用差异，不承载业务编排。

### view：用户功能与交互结构

view 描述路由挂载、页面/内联页面/弹窗容器、用户可执行的 flow、topic 订阅与 widget 使用。它表达“做什么、如何连通”，不规定视觉实现。

**页面契约与视觉实现的边界**：`view.pages` / `view.iframes` / `view.popups` 只声明 widget 身份、variant、`bind` 到 `sources`/`info` 的关系，以及动作和生命周期等结构事实；不声明 `_widgets` 的视觉属性、组件 props/slots，也不规定 widget 内部子部件与数据的映射。展示哪些已绑定字段、如何组织内部部件、如何布局与呈现是**实现层的职责**：实现必须消费并展示 `bind` 指定的全部数据，不能以“契约没有规定怎么展示”为由漏展示。要改数据内容就改 `sources`、字段和 `bind`；要改视觉表现就改 widget 实现或样式系统，不回写容器契约。

widget 的定义、组件接口和视觉配方在 `_meta/_widgets.yaml`，全局样式词汇在 `_meta/_styles.yaml`，不属于页面实例。

### plug：横切平台约定

plug 被所有业务层引用，自身不反向引用 `data` / `biz` / `view`；`plug.inits` 作为启动入口是例外。它承载身份、环境、协议、安全、可观测与工程约束。平台约定中的“实现要遵守但无法由字段结构机检”的内容放在各 `_meta/plug.*.yaml` 的 `do_not`，不在本文件重复。

### 约束写在哪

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
- 修改 `_meta` 的字段或规则后按 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 与 [`Makefile`](../Makefile) 重新生成规则表/常量并校验；新增或修改 `do_not` 不需要生成器。
- 不要在实例 `do_not` 抄写类型级 `do_not` 或本文件的通用条款；同一句话只应在一个适用的最小范围出现。
- 机器规则和测试必须能失败：新增 `rules` 时同时实现 checker 断言与测试，删除规则时同步删除实现和测试；不要让规则文本存在而无人执行。

## 禁止事项

- 禁止先写实现再补契约；禁止只改契约或只改实现而不同步其余部分。
- 禁止手改生成字段、生成物和投影物；禁止通过修改生成物来消除报错。
- 禁止把 `_meta` 或脚本里已经表达的硬约束再抄进本文件、`do_not` 或注释；重复内容以 `_meta` / 校验为准并删除。
- 禁止把不可机检的建议写进 `_meta.rules`；禁止只写 `rules` 不写 checker/test；禁止为通过校验而删规则、削弱断言或伪造实现。
- 禁止在 `_meta` 下另建 `schema/`、`templates/` 或目录级索引的第二份字段规范；`_meta/<type>.yaml` 是唯一维护点。
- 禁止把需要被引用、执行或校验的业务规则只留在注释、描述或临时计划里；应落到有稳定 ID 的契约锚点。
- 禁止用自报的强度标签代替真实校验；有没有生成器、校验规则和测试，以工具链和测试的实际执行结果为准。
- 禁止跳过 `index.yaml` 的 `contracts` / `apps` 登记或留下过期路径；新增、删除、改名后不同步索引会被 `contract-check` 拒绝。

## 契约清单

下表是全部契约类型的总览：分组、契约类型、职责与各自类型级 `do_not` 禁止事项。字段形状、取值、机器规则以对应 `_meta/<type>.yaml` 为准；禁止事项列是类型级 `do_not` 的索引摘要，与 `_meta` 正文冲突时以 `_meta` 为准。`data.types` 没有独立 `_meta/<type>.yaml`，其类型词汇定义在 [`_meta/_types.yaml`](_meta/_types.yaml)。

| 分组 | 契约类型 | 职责 | 禁止事项 |
|---|---|---|---|
| data | [`data.tables`](_meta/data.tables.yaml) | 物理表：列、约束、索引；表是写形状的源 | [设计] 时间列统一用 _types.basics.timestamp.*（应用层按 UTC 处理），不要使用 datetime 族。<br>[设计] 实体 ID 与外键 ID 用 _types.customs.Id；计数、偏移、状态码等非 ID 整数用 _types.basics.integer.32。<br>[设计] 表不存枚举字面量或枚举名：跨端枚举字段只存 integer code，名称映射在 entity。 |
| data | [`data.entities`](_meta/data.entities.yaml) | 业务读模型：字段来源、关系、跨字段校验；不新增写模型 | [设计] 实体只投影业务需要的列和关系，不要将整张表的所有列无差别复制成读模型。<br>[设计] 实体字段用读模型语义命名；物理列映射交给 source.column，不要直接把物理列名照搬为字段名。 |
| data | [`data.queries`](_meta/data.queries.yaml) | 一次读写的输入、输出与表/索引/缓存/归档引用 | [设计] 查询契约只表达输入输出形状与列级访问范围；SQL、JOIN 条件、执行计划和调优结果由实现与 review 负责，不写进契约。<br>[设计] 不要为一次性页面展示新增查询或把格式化/展示字段塞进返回；复用读模型，展示投影留在 view sources。 |
| data | [`data.enums`](_meta/data.enums.yaml) | 跨端枚举词汇：值、code、名称与生命周期引用 | [设计] 枚举只收跨端共享且稳定的值域；不要为一次性页面选项、内部常量或仅后端使用的开关建 data.enums。<br>[设计] 状态枚举只表达业务状态，不表达 UI 或异步进度；状态迁移规则在 biz.lifecycles。 |
| data | [`data.storage`](_meta/data.storage.yaml) | 单例：存储引擎、ID 生成、保留、缓存、对象存储、归档 | [设计] storage 只描述环境无关的物理事实；域名、连接串、凭据、实例规格等部署值不写在这里（分别归 plug.env / plug.configs，引擎版本归 plug.versions）。<br>[设计] 引擎、保留、缓存、归档等物理事实只在本契约声明；不要在表或查询契约里再复制一套。 |
| data | [`data.types`](data/types.yaml) | 单例：项目级自定义值类型词汇 | _types.customs 的值类型只表达值域约束，不承载表名、列名或业务规则 |
| biz | [`biz.services`](_meta/biz.services.yaml) | 服务、步骤和本地 schema；同步能力与编排 | [设计] 每个 service 围绕一个可复用业务能力；不要按 controller、页面或按钮机械拆出只调用一次的薄 service。<br>[设计] 同一业务规则只保留一个规则锚点；不要在多个 step 重复实现同一判断或复制规则文案。 |
| biz | [`biz.lifecycles`](_meta/biz.lifecycles.yaml) | 实体状态机：创建、状态转换、销毁与前置门禁 | [设计] 生命周期只描述业务实体的状态迁移；不要建模 UI 状态、异步任务进度或一次性流程阶段。<br>[设计] 幂等转换用 from 自环表达，不要另建幂等标记或平行的幂等列表。 |
| biz | [`biz.queues`](_meta/biz.queues.yaml) | 消息队列：事件广播与命令投递、发布者与消费者 | [设计] 只有在需要异步、重试或削峰时才引入队列；需要同步结果的能力留在 service 调用。<br>[设计] 消息 payload 只放消费者完成业务所需的最小事实；不要把整页状态、查询对象或大块原文塞进消息。 |
| biz | [`biz.crons`](_meta/biz.crons.yaml) | 周期任务及其调度、并发和启停关系 | [设计] cron 只描述周期触发，不要用它承载一次性任务或外部事件；同一业务能力需要立即执行时调用其 service。<br>[设计] 不要让多个 cron 的声明顺序成为隐式依赖；需要顺序执行就在同一个 handler/service 内显式编排。 |
| biz | [`biz.routes`](_meta/biz.routes.yaml) | 协议入口路由策略：client、版本、路径、认证、弃用 | [设计] API 版本通过 route 的 version 明确表达；不要用 query/header 或路径别名偷偷表达不兼容版本。 |
| biz | [`biz.protocols.http`](_meta/biz.protocols.http.yaml) | 入站 HTTP 绑定：请求/响应形状到 service 的映射 | [设计] 按稳定的业务能力/资源动作设计 operation 与路径，不要按当前页面、按钮或菜单位置切分；页面组织变化不应改变 HTTP 身份。<br>[设计] 不要用同一 operation 同时承载多个不相关的业务动作；复合操作在 service 编排，协议保持单一业务语义。 |
| biz | [`biz.protocols.external`](_meta/biz.protocols.external.yaml) | 出站外部协议：请求/响应、鉴权和错误映射 | [设计] 不要把供应商 SDK 的对象模型或整段文档搬进契约；只声明实际消费的 wire 字段、鉴权和约束。 |
| view | [`view.routes`](_meta/view.routes.yaml) | client 的路由挂载、重定向、404 与公共错误码的视图处理 | [流程] 路由 path/id 是公开地址的一部分；需要改地址时保留旧路径 redirect 或新版本，不要静默替换语义。 |
| view | [`view.pages`](_meta/view.pages.yaml) | 页面容器：`info`、`ui`、`sources`、`actions` | [设计] 页面只绑定实际展示/编辑的字段；不要把 service schema 或实体整表无差别搬进 sources，未用的数据应留在 action/flow 层。 |
| view | [`view.iframes`](_meta/view.iframes.yaml) | 可嵌入、可独立路由的内联页面容器 | [设计] iframe 只用于需要独立 URL、嵌入边界或可复用内联内容；不要为普通布局分块或样式复用建 iframe。<br>[设计] 不要依赖宿主与 iframe 共享可变全局状态；跨容器数据只通过 params/returns 显式传递。 |
| view | [`view.popups`](_meta/view.popups.yaml) | 弹窗/抽屉容器 | [设计] popup 只承载单次上下文内交互；不要把需要独立 URL、可刷新、可分享的页面内容做成 popup（用 pages/iframes）。 |
| view | [`view.flows`](_meta/view.flows.yaml) | 用户操作、参数、步骤、导出与前端规则 | [设计] 一个业务主体一个 flow；不要按页面或按钮拆分同一业务流程，页面应复用 operation。<br>[设计] flow 的 rules 只承载前端可判定规则；不要把后端 service 的步骤、权限目录或状态机复制进 flow。 |
| view | [`view.topics`](_meta/view.topics.yaml) | 按 client 归属的 topic 及订阅关系 | [设计] topic 是前端运行时事件广播，不是后端可靠消息队列；不要用它承载需要确认、重试或削峰的命令。<br>[设计] topic 名称按事件事实命名，不要按页面/组件名命名；载荷只放订阅者需要的数据。 |
| view | [`view.widgets`](_meta/view.widgets.yaml) | 页面 widget 使用注册（生成物） | [设计] 该文件只记录页面实际使用的 widget，不是 widget 定义或可用性清单；空列表不表示 widget 不可用，定义看 _meta/_widgets.yaml。 |
| plug | [`plug.inits`](_meta/plug.inits.yaml) | 系统启动编排：后端初始化与前端恢复流程 | [设计] 启动方法必须在无请求上下文、无用户会话时也可执行；不要依赖请求参数、登录态或页面状态。<br>[设计] 不要依赖包 init、全局初始化或声明顺序隐式完成有依赖关系的启动；启动步骤及先后必须显式编排。 |
| plug | [`plug.registry`](_meta/plug.registry.yaml) | 终端与模块注册表：身份、归属和清单 | [设计] registry 只记录稳定身份与归属；不要在这里写进度、运行状态、环境差异、代码落点或依赖方向。 |
| plug | [`plug.env`](_meta/plug.env.yaml) | 环境清单与部署配置 | [设计] 环境以部署环境（如 dev/staging/prod）为粒度，不要按节点、实例、客户端或临时批次再拆一层；同一部署环境只保留一条完整清单。 |
| plug | [`plug.configs`](_meta/plug.configs.yaml) | 平台配置参数注册表与默认值/边界 | [设计] 运行时配置必须在 plug.configs 登记；实现不得另起参数名或硬编码默认值。 |
| plug | [`plug.errors`](_meta/plug.errors.yaml) | 错误码：wire / backend / frontend 三类 | [设计] 业务错误翻译在 service 层完成；tables/queries/lifecycles 不直接决定 HTTP 状态码或用户文案。 |
| plug | [`plug.i18n`](_meta/plug.i18n.yaml) | 文案、locale 与展示格式 | [设计] 文案 key 按业务语义命名，不要按页面位置、控件名或英文原文命名；同一语义跨页面复用一条文案。 |
| plug | [`plug.protocol.http.request`](_meta/plug.protocol.http.request.yaml) | HTTP 请求：请求头与传输层头 | [设计] 请求头注册表只收跨 operation 复用的通用头；不要把单个接口的业务字段塞成 header（能放 path/query/body 的就放那里）。 |
| plug | [`plug.protocol.http.response`](_meta/plug.protocol.http.response.yaml) | HTTP 响应：状态映射、错误码、响应头与码表 | [安全] 响应只投影稳定的成功/失败语义；不要把内部异常、堆栈、SQL 或上游原文直接作为 msg/data 暴露。 |
| plug | [`plug.protocol.http.middleware`](_meta/plug.protocol.http.middleware.yaml) | HTTP 请求管线：中间件顺序与认证/限流/超时/HTTPS/CORS/安全头/CSRF/XSS 语义 | [安全] 安全、认证与限流是全局入口管线的一部分；不要在单个 handler/service 里写绕过分支，例外必须走显式策略契约。<br>[设计] 中间件只处理横切步骤；不要把业务规则、数据访问或权限点判断塞进中间件。 |
| plug | [`plug.access`](_meta/plug.access.yaml) | 入口限流与审计策略 | [流程] 新增或修改写入口时同步设计访问策略；不要先上线再补审计/限流。 |
| plug | [`plug.rbac`](_meta/plug.rbac.yaml) | 权限点目录与 requirements 权限要求索引 | [设计] 权限点按资源+动作建模，不要按页面、按钮或菜单项拆成一次性权限。 |
| plug | [`plug.logs`](_meta/plug.logs.yaml) | 实现层日志字段切面与 PII 标记 | [设计] 日志字段应可结构化消费；不要用自由文本 key=value、临时别名或把结构化字段塞进 message 代替已登记字段。<br>[安全] pii 为 true 的字段必须在输出前脱敏；不得通过自由文本消息或未登记字段泄露。 |
| plug | [`plug.versions`](_meta/plug.versions.yaml) | 全仓外部工具链、工具、镜像、服务与依赖版本矩阵 | [设计] forbidden 只记录“相似但不引入”的库及原因；不要把它当许可证/安全漏洞名单或与当前不相关的候选清单。 |
| 元契约 | [`meta.index`](_meta/index.yaml) | 契约索引字段规范：contracts 目录树、apps 全量清单与关联校验 | [流程] 新增、删除或改名 contracts/ 或 apps/ 下的条目时，必须在同一次变更同步索引；不要留下未登记或悬空条目。<br>[设计] 不要把源码依赖方向、import 白名单或目录增长规则写进 apps；apps 只登记目录/文件、约束类别及契约/生成/测试关联。<br>[安全] 不要把 node_modules、dist、coverage.out 等本地/生成产物展开成逐文件清单；用 ignore 标注后只保留目录或文件本身。 |
| 元契约 | [`meta.types`](_meta/_types.yaml) | 统一类型词汇：标量族、容器与 schema 节点 | [设计] 不要在 _types 里新增只服务单表或单页面的类型族/参数；项目级自定义值类型放 contracts/data/types.yaml，一次性值域直接内联基础类型。<br>[设计] 不要新增无人消费的类型族参数或结构；每个新参数必须由生成器、checker 或测试实际消费。 |
| 元契约 | [`meta.styles`](_meta/_styles.yaml) | 全局样式契约：primitive/语义/品牌/主题与配方词汇 | [设计] 不要把单个页面、业务实体或某个组件的私有颜色提升为全局 token/theme；全局样式只收可跨页面复用的语义角色和配方词汇。<br>[设计] 全局语义角色按用途命名，不要按具体颜色值或品牌名命名；品牌差异交给 brands/themes。 |
| 元契约 | [`meta.widgets`](_meta/_widgets.yaml) | widget 契约：分组、渲染、props/triggers 与视觉配方 | [设计] widget 的 props/triggers 不要绑定具体页面或业务实体名；组件接口只表达可复用的通用能力，业务语义由页面 sources/bind 注入。<br>[设计] 不要为单个页面复制新 widget 或仅换色的变体；先用已有变体、配方参数和容器布局表达差异。 |

## 参考文档

- [`contracts/index.yaml`](index.yaml)：契约索引与 `apps` 全量清单
- [`contracts/_meta/index.yaml`](_meta/index.yaml)：索引自身字段规范与机器规则
- [`contracts/_meta/`](_meta/)：全部契约类型模板
- [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md)：契约变更操作手册
- [`docs/guides/architecture.md`](../docs/guides/architecture.md)：仓库架构、契约体系与实施进度
- [`docs/guides/contract-do-not-review.md`](../docs/guides/contract-do-not-review.md)：`_meta.do_not` 的分类、落点与审查
- [`docs/guides/testing.md`](../docs/guides/testing.md)：测试策略与质量门槛
- [`docs/index.md`](../docs/index.md)：文档地图
- [`docs/adr/`](../docs/adr/)：已定决策与否决方案
- [`docs/contracts/generated/`](../docs/contracts/generated/)：契约生成的人读视图（禁止手写）
- [`scripts/contract/`](../scripts/contract/) 与 [`scripts/cmd/`](../scripts/cmd/)：契约校验与生成工具
- [`Makefile`](../Makefile)：唯一操作命令入口
