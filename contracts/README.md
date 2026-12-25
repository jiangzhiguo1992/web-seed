# 契约层（contracts）

> 契约层是跨实现事实的唯一真相源：能被多个实现共同消费、能被机器校验或生成、描述必须成立的事实，而不是实现步骤。
> 
> **先看索引：[`contracts/index.yaml`](index.yaml)** — 按 `contracts` 树找契约与模板、按 `apps` 树找代码落点。

## 目录

- [简介](#简介)
- [入口](#入口)
- [指导建议](#指导建议)
- [禁止事项](#禁止事项)
- [契约清单](#契约清单)
- [参考文档](#参考文档)

## 简介

`contracts/` 只放**可被共同消费、可校验或生成、必须成立**的事实。它决定“能约束什么”，不替代业务测试、集成测试和真实运行验证；字段语义、事务边界与并发、性能、真实时序仍要靠 review、测试和真实用例。

### 什么进入 contracts

三条同时成立才是契约：

1. 跨实现被消费（前后端、应用与模块、代码与运维等）；
2. 能被机器校验或生成；
3. 描述“必须成立的事实”，不描述“如何实现”。

不满足的留在 `docs/`：背景、理由、操作步骤、ADR 和解释性文档。纯实现细节（SQL 执行计划、像素级视觉实现、算法与并发实现、CI 流水线、临时计划）也不写进契约。

## 入口

按任务打开唯一入口；写约束时只放到对应唯一落点，不要在多处复述：

| 你的任务 / 约束形态 | 唯一落点 / 先打开什么 | 得到什么 / 执行方式 |
|---|---|---|
| 判断事实该不该写成契约、选哪种类型 | 本文件「简介」与「契约清单」 | 边界、类型与选型判据 |
| 找契约、模板或 `apps` 目录/文件的落点 | [`index.yaml`](index.yaml) | `contracts` 树定位契约与模板，`apps` 树定位代码目录/文件；两者与真实文件系统的存在性/漏项由 `make contract-check` 双向对账 |
| 写或改某类契约 | [`_meta/<type>.yaml`](_meta/) → 对应实例文件 | 字段规范、值域、`rules` 与类型级 `do_not` |
| 写或改索引、登记 `apps` 目录或文件 | [`_meta/index.yaml`](_meta/index.yaml) | `contracts` / `apps` 两棵树的字段与 `kind` / `ignore` 规则 |
| 写可机器校验的类型规则 | `_meta/<type>.yaml` 的 `rules` | `implemented_by` 必须指向真实 checker/test |
| 写类型通用、但无法机检的负面指导 | `_meta/<type>.yaml` 的 `do_not` | 以 `[设计]` / `[流程]` / `[安全]` 开头；分类与审查见 [`docs/guides/contract-do-not-review.md`](../docs/guides/contract-do-not-review.md)，`make audit-do-not` 提示近似重复 |
| 写仅此实例特有的负面指导 | 该实例文件的 `do_not` | 必须提到本实例的具体标识 |
| 写跨类型原则、选型与阅读/编辑方法 | 本 README | review |
| 写背景、流程、决策与取舍 | `docs/`（playbook / ADR / guides） | 不属于契约事实 |
| 执行完整变更步骤与命令 | [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) → [`Makefile`](../Makefile) | 操作顺序、生成与校验命令 |
| 查设计背景、生成链与历史决策 | [`docs/guides/architecture.md`](../docs/guides/architecture.md) → [`docs/adr/`](../docs/adr/) | 设计理由与历史决策 |

## 指导建议

### 编辑契约（按顺序）

1. **定位。** 在 `index.yaml` 找到目标类型、实例文件和对应模板；新增契约先用 `make contract-new` 生成骨架。不要凭记忆写契约 ID 或字段名。
2. **先读规范。** 打开 `_meta/<type>.yaml` 确认字段、必填项、值域、`rules` 与 `do_not`；改索引先读 `_meta/index.yaml`。本 README 不替代模板。
3. **只改事实源。** 修改对应实例 YAML，按「入口」表中「任务 / 约束形态」对应的唯一落点放置内容。用结构化字段表达必须成立的事实；跨文件引用写完整契约 ID；仅实例特有的否定指导才写实例 `do_not`。
4. **同步邻近项。** 新增、删除或改名契约文件/模板时同步 `index.yaml` 的 `contracts` 树；新增、删除或改名 `apps` 下的目录/文件时同步 `apps` 树。`generated` 字段、生成物与投影物交给生成器（`make gen*`），不要手改；会改变实现或测试的契约与实现、测试在同一变更闭环交付。
5. **验证与收尾。** 运行 `make contract-check`，按影响范围运行 `make gen-check` 和 `make test-tools`。修复错误而不是削弱断言；规则/字段变更必须同步 checker 与测试，并复核 `make audit-do-not` 的提示。
6. **扩展之前先确认消费者。** 新增 `_meta` 字段、规则或词汇前，确认生成器、checker 或测试会消费它；没有执行者的定义不要加入 `_meta`。

### 设计与选型原则

- **先找要稳定的事实，再选类型。** 先明确谁消费、要防止哪种漂移；不要按当前目录、页面布局或代码结构机械映射。
- **扩展现有表达力优先。** 现有 `_meta` 能通过字段、规则或 `do_not` 表达时，不新增类型或平行概念；确实需要新类型时同时设计规范、校验与测试。
- **结构化，不让自由文本承担事实。** 必须成立的事实应落到结构化字段；不要用原生 DDL、整段文档或自由文本替代契约表达力。字段不足时先扩展 `_meta`，并用规则或测试锁住。
- **派生字段不手写，ID 稳定。** `generated: true` 字段与反向索引由生成器写回；契约 ID 发布后不改名，改名用新 ID 并把旧 ID 标为 `deprecated`；跨文件引用只写契约 ID，不写文件路径。
- **变化闭环，破坏性变更先答四问。** 契约、生成物、实现与测试在同一变更中交付；破坏性修改先按 [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md) 回答兼容、版本、迁移与影响面四问，不能掩盖 API 或数据破坏。
- **弃用要留窗口。** API 字段至少保留 90 天，契约条目至少保留一个发布版本；改 ID、删字段、改枚举值或改错误码含义要额外评审并说明影响面。
- **按内聚拆分，为事故沉淀回归。** 一个文件围绕一类事实，不为了行数硬切；反复出错或高风险处补能失败的反例、checker/test，或一条具体可审查的 `do_not`，不能只写口头提醒。`stability` 只表示成熟度，`stable` / `deprecated` 不豁免任何校验。

### 分层与分组边界

```text
view ──> biz ──> data
plug：横切约束，只被引用、不反向依赖业务；plug.inits 是启动入口例外
```

- **data**：处于依赖链末端，描述持久化事实与读写形状；`data/tables/_base.yaml` 与 `data/entities/_base.yaml` 是固定基类，不是实例。
- **biz**：可调用能力、实体状态与触发；协议层只表达暴露/调用差异，不承载业务编排。
- **view**：用户功能与交互结构，只表达“做什么、如何连通”，不规定视觉实现。容器契约只声明 widget 身份、variant、`bind`、动作等结构事实，不声明 `_widgets` 的视觉属性、组件 props/slots 或内部数据映射；实现必须消费并展示 `bind` 指定的全部数据。widget 定义/组件接口/视觉配方在 `_meta/_widgets.yaml`，全局样式词汇在 `_meta/_styles.yaml`。
- **plug**：被所有业务层引用的横切平台约定；`plug.inits` 作为启动入口是例外。无法由字段结构机检的平台约定写进各 `_meta/plug.*.yaml` 的 `do_not`。

## 禁止事项

- 禁止先写实现再补契约；禁止只改契约或只改实现而不同步其余部分。
- 禁止手改生成字段、生成物和投影物；禁止通过修改生成物来消除报错。
- 禁止把 `_meta` 或脚本里已经表达的硬约束再抄进本文件、`do_not` 或注释；重复内容以 `_meta` / 校验为准并删除。
- 禁止把不可机检的建议写进 `_meta.rules`；禁止只写 `rules` 不写 checker/test；禁止为通过校验而删规则、削弱断言或伪造实现。
- 禁止在 `_meta` 下另建 `schema/`、`templates/` 或目录级索引的第二份字段规范；`_meta/<type>.yaml` 是唯一维护点。
- 禁止把需要被引用、执行或校验的业务规则只留在注释、描述或临时计划里；应落到有稳定 ID 的契约锚点。
- 禁止用自报的强度标签代替真实校验；有没有生成器、校验规则和测试，以工具链和测试的实际执行结果为准。
- 禁止新增、删除或改名契约文件/模板，或 `apps` 下的目录/文件后不同步 `index.yaml`；禁止留下过期路径，漏项、缺失、类型不符都由 `contract-check` 拒绝。

## 契约清单

下表覆盖全部契约类型与元契约。先用「选型判据」与「职责」缩小到 1～2 行，再打开契约类型对应的 `_meta` 模板；字段精确形状、默认值、枚举与完整规则仍以模板为准。

- 契约实例的公共文件头为 `id`、`summary`、`schema_version`、`stability`、`do_not`；模块/终端归属型另含 `owner_module` 或 `owner_client`。表内「必填领域字段」只列这些公共字段之外的必填项。
- 「生成命令」和「规则测试」由 `index.yaml` 的 `gen` / `test` 关联按类型聚合；测试文件均位于 `scripts/cmd/internal/check/`。「—」表示该类型没有此类关联。
- 表中「实例位置 / 必填领域字段 / 生成命令 / 规则测试 / 禁止事项」由 `make gen-contract-readme` 从 `_meta` 与 `index.yaml` 生成，不要手改这些列；分组、职责、选型判据由人工维护。
- `data/tables/_base.yaml` 与 `data/entities/_base.yaml` 是固定基类，不是物理表或实体；`data.types` 的类型词汇定义在 [`_meta/_types.yaml`](_meta/_types.yaml)。

<!-- BEGIN GENERATED CONTRACT TABLE (make gen-contract-readme) -->
| 分组 | 契约类型 | 实例位置 | 职责 | 选型判据 | 必填领域字段 | 生成命令 | 规则测试 | 禁止事项 |
|---|---|---|---|---|---|---|---|---|
| data | [`data.tables`](_meta/data.tables.yaml) | `contracts/data/tables/*.yaml` | 物理表：列、约束、索引；表是写形状的源 | 数据库约束/索引可直接表达、需要生成 DDL/迁移/模型的持久化表结构 | `table`, `columns`, `constraints`, `indexes` | `make gen-db`<br>`make gen-model` | `check_test.go` | [设计] 时间列统一用 _types.basics.timestamp.*（应用层按 UTC 处理），不要使用 datetime 族。<br>[设计] 实体 ID 与外键 ID 用 _types.customs.Id；计数、偏移、状态码等非 ID 整数用 _types.basics.integer.32。<br>[设计] 表不存枚举字面量或枚举名：跨端枚举字段只存 integer code，名称映射在 entity。 |
| data | [`data.entities`](_meta/data.entities.yaml) | `contracts/data/entities/*.yaml` | 业务读模型：字段来源、关系、跨字段校验；不新增写模型 | 需要稳定的业务读模型（字段来源、关系、跨字段校验）；实体不是写模型 | `model`, `fields`, `validation` | `make gen-model` | `entities_test.go` | [设计] 实体只投影业务需要的列和关系，不要将整张表的所有列无差别复制成读模型。<br>[设计] 实体字段用读模型语义命名；物理列映射交给 source.column，不要直接把物理列名照搬为字段名。 |
| data | [`data.queries`](_meta/data.queries.yaml) | `contracts/data/queries/*.yaml` | 一次读写的输入、输出与表/索引/缓存/归档引用 | 需要声明一次读写的输入输出与表/索引/缓存/归档访问范围 | `crud`, `queries` | — | `check_test.go` | [设计] 查询契约只表达输入输出形状与列级访问范围；SQL、JOIN 条件、执行计划和调优结果由实现与 review 负责，不写进契约。<br>[设计] 不要为一次性页面展示新增查询或把格式化/展示字段塞进返回；复用读模型，展示投影留在 view sources。 |
| data | [`data.enums`](_meta/data.enums.yaml) | `contracts/data/enums/*.yaml` | 跨端枚举词汇：值、code、名称与生命周期引用 | 跨前后端共享且稳定的值域（值、code、名称、生命周期引用） | `enums` | `make gen-model` | `check_test.go` | [设计] 枚举只收跨端共享且稳定的值域；不要为一次性页面选项、内部常量或仅后端使用的开关建 data.enums。<br>[设计] 状态枚举只表达业务状态，不表达 UI 或异步进度；状态迁移规则在 biz.lifecycles。 |
| data | [`data.storage`](_meta/data.storage.yaml) | `contracts/data/storage.yaml` | 单例：存储引擎、ID 生成、保留、缓存、对象存储、归档 | 声明环境无关的存储拓扑：引擎、ID 生成、保留、缓存、对象存储、归档 | `supported_tables`, `supported_caches`, `supported_objects`, `id_generations`, `tables`, `objects` | `make gen-db` | `rule_coverage_test.go`<br>`storage_objects_test.go` | [设计] storage 只描述环境无关的物理事实；域名、连接串、凭据、实例规格等部署值不写在这里（分别归 plug.env / plug.configs，引擎版本归 plug.versions）。<br>[设计] 引擎、保留、缓存、归档等物理事实只在本契约声明；不要在表或查询契约里再复制一套。 |
| data | [`data.types`](data/types.yaml) | `contracts/data/types.yaml` | 单例：项目级自定义值类型词汇（type + 固定参数） | 跨表复用的项目级值类型（基础类型 + 固定参数） | `customs` | — | — | _types.customs 的值类型只表达值域约束，不承载表名、列名或业务规则 |
| biz | [`biz.services`](_meta/biz.services.yaml) | `contracts/biz/services/*.yaml` | 服务、步骤和本地 schema；同步能力与编排 | 同步、可复用的业务能力与步骤编排；不按页面或 controller 拆薄 service | `mount`, `services`, `rules` | `make gen-graph` | `biz_rules_test.go` | [设计] 每个 service 围绕一个可复用业务能力；不要按 controller、页面或按钮机械拆出只调用一次的薄 service。<br>[设计] 同一业务规则只保留一个规则锚点；不要在多个 step 重复实现同一判断或复制规则文案。 |
| biz | [`biz.lifecycles`](_meta/biz.lifecycles.yaml) | `contracts/biz/lifecycles/*.yaml` | 实体状态机：创建、状态转换、销毁与前置门禁 | 业务实体状态随操作的迁移、创建/销毁与前置门禁 | `enum`, `states`, `subjects`, `create`, `gates` | `make gen-graph` | `biz_rules_test.go`<br>`check_test.go` | [设计] 生命周期只描述业务实体的状态迁移；不要建模 UI 状态、异步任务进度或一次性流程阶段。<br>[设计] 幂等转换用 from 自环表达，不要另建幂等标记或平行的幂等列表。 |
| biz | [`biz.queues`](_meta/biz.queues.yaml) | `contracts/biz/queues.yaml` | 消息队列：事件广播与命令投递、发布者与消费者 | 需要异步、重试或削峰；事件广播或命令投递 | `queues` | `make gen-graph` | `biz_rules_test.go` | [设计] 只有在需要异步、重试或削峰时才引入队列；需要同步结果的能力留在 service 调用。<br>[设计] 消息 payload 只放消费者完成业务所需的最小事实；不要把整页状态、查询对象或大块原文塞进消息。 |
| biz | [`biz.crons`](_meta/biz.crons.yaml) | `contracts/biz/crons.yaml` | 周期任务及其调度、并发和启停关系 | 按 cron 周期触发的任务；一次性任务或外部事件用 service/queue | `crons` | `make gen-graph` | `biz_rules_test.go` | [设计] cron 只描述周期触发，不要用它承载一次性任务或外部事件；同一业务能力需要立即执行时调用其 service。<br>[设计] 不要让多个 cron 的声明顺序成为隐式依赖；需要顺序执行就在同一个 handler/service 内显式编排。 |
| biz | [`biz.routes`](_meta/biz.routes.yaml) | `contracts/biz/routes.yaml` | 协议入口路由策略：client、版本、路径、认证、弃用 | 登记 protocol 入口的路由策略：client、版本、路径、认证、弃用 | `http` | `make gen-http-routes` | `biz_routes_test.go` | [设计] API 版本通过 route 的 version 明确表达；不要用 query/header 或路径别名偷偷表达不兼容版本。 |
| biz | [`biz.protocols.http`](_meta/biz.protocols.http.yaml) | `contracts/biz/protocols/http/*.yaml` | 入站 HTTP 绑定：请求/响应形状到 service 的映射 | 把入站 HTTP 请求/响应形状映射到 service；协议层只表达暴露差异 | `mount`, `paths` | `make gen-graph` | `biz_rules_test.go` | [设计] 按稳定的业务能力/资源动作设计 operation 与路径，不要按当前页面、按钮或菜单位置切分；页面组织变化不应改变 HTTP 身份。<br>[设计] 不要用同一 operation 同时承载多个不相关的业务动作；复合操作在 service 编排，协议保持单一业务语义。 |
| biz | [`biz.protocols.external`](_meta/biz.protocols.external.yaml) | `contracts/biz/protocols/external/*.yaml` | 出站外部协议：请求/响应、鉴权和错误映射 | 调用第三方/外部服务：声明 wire 字段、鉴权与错误映射 | `transport`, `operations`, `constraints` | — | `external_protocol_test.go` | [设计] 不要把供应商 SDK 的对象模型或整段文档搬进契约；只声明实际消费的 wire 字段、鉴权和约束。 |
| view | [`view.routes`](_meta/view.routes.yaml) | `contracts/view/routes.yaml` | client 的路由挂载、重定向、404 与公共错误码的视图处理 | 声明 client 的路由挂载、重定向、404 与公共错误码的视图处理 | `not_found`, `redirects`, `codes`, `clients` | — | `routes_test.go` | [流程] 路由 path/id 是公开地址的一部分；需要改地址时保留旧路径 redirect 或新版本，不要静默替换语义。 |
| view | [`view.pages`](_meta/view.pages.yaml) | `contracts/view/pages/*.yaml` | 页面容器：`info`、`ui`、`sources`、`actions` | 需要独立路由的页面容器与 widget 绑定 | `info`, `ui`, `sources`, `actions` | — | `view_contracts_test.go` | [设计] 页面只绑定实际展示/编辑的字段；不要把 service schema 或实体整表无差别搬进 sources，未用的数据应留在 action/flow 层。 |
| view | [`view.iframes`](_meta/view.iframes.yaml) | `contracts/view/iframes/*.yaml` | 可嵌入、可独立路由的内联页面容器 | 需要独立 URL、嵌入边界或可复用内联内容的容器 | `info`, `ui`, `sources`, `actions` | — | `view_contracts_test.go` | [设计] iframe 只用于需要独立 URL、嵌入边界或可复用内联内容；不要为普通布局分块或样式复用建 iframe。<br>[设计] 不要依赖宿主与 iframe 共享可变全局状态；跨容器数据只通过 params/returns 显式传递。 |
| view | [`view.popups`](_meta/view.popups.yaml) | `contracts/view/popups/*.yaml` | 弹窗/抽屉容器 | 单次上下文内的弹窗/抽屉交互；不用于需要独立 URL 的内容 | `info`, `ui`, `sources`, `actions` | — | `view_contracts_test.go` | [设计] popup 只承载单次上下文内交互；不要把需要独立 URL、可刷新、可分享的页面内容做成 popup（用 pages/iframes）。 |
| view | [`view.flows`](_meta/view.flows.yaml) | `contracts/view/flows/*.yaml` | 用户操作、参数、步骤、导出与前端规则 | 声明用户可执行操作、步骤、参数与前端可判定规则 | `info`, `operations`, `rules` | — | `flows_rules_test.go` | [设计] 一个业务主体一个 flow；不要按页面或按钮拆分同一业务流程，页面应复用 operation。<br>[设计] flow 的 rules 只承载前端可判定规则；不要把后端 service 的步骤、权限目录或状态机复制进 flow。 |
| view | [`view.topics`](_meta/view.topics.yaml) | `contracts/view/topics.yaml` | 按 client 归属的 topic 及订阅关系 | 声明前端运行时 topic 事件广播与订阅；不是后端可靠队列 | `clients` | — | `topics_test.go` | [设计] topic 是前端运行时事件广播，不是后端可靠消息队列；不要用它承载需要确认、重试或削峰的命令。<br>[设计] topic 名称按事件事实命名，不要按页面/组件名命名；载荷只放订阅者需要的数据。 |
| view | [`view.widgets`](_meta/view.widgets.yaml) | `contracts/view/widgets.yaml` | 页面 widget 使用注册（生成物） | 登记页面实际使用的 widget（生成物，不是 widget 定义） | `widgets` | `make gen-widget-usage` | `widget_usage_test.go` | [设计] 该文件只记录页面实际使用的 widget，不是 widget 定义或可用性清单；空列表不表示 widget 不可用，定义看 _meta/_widgets.yaml。 |
| plug | [`plug.inits`](_meta/plug.inits.yaml) | `contracts/plug/inits.yaml` | 系统启动编排：后端初始化与前端恢复流程 | 登记系统启动/恢复编排：后端初始化与前端恢复流程 | `backend`, `frontend` | `make gen-graph` | `plug_inits_test.go` | [设计] 启动方法必须在无请求上下文、无用户会话时也可执行；不要依赖请求参数、登录态或页面状态。<br>[设计] 不要依赖包 init、全局初始化或声明顺序隐式完成有依赖关系的启动；启动步骤及先后必须显式编排。 |
| plug | [`plug.registry`](_meta/plug.registry.yaml) | `contracts/plug/registry.yaml` | 终端与模块注册表：身份、归属和清单 | 登记 client/module 的身份、归属与清单 | `clients`, `modules` | — | `clients_test.go` | [设计] registry 只记录稳定身份与归属；不要在这里写进度、运行状态、环境差异、代码落点或依赖方向。 |
| plug | [`plug.env`](_meta/plug.env.yaml) | `contracts/plug/env.yaml` | 环境清单与部署配置 | 声明部署环境差异清单，按部署环境为粒度 | `backend`, `frontend` | — | `routes_test.go` | [设计] 环境以部署环境（如 dev/staging/prod）为粒度，不要按节点、实例、客户端或临时批次再拆一层；同一部署环境只保留一条完整清单。 |
| plug | [`plug.configs`](_meta/plug.configs.yaml) | `contracts/plug/configs.yaml` | 平台配置参数注册表与默认值/边界 | 登记运行时配置参数、默认值与边界（实现不得另起参数） | `backend`, `frontend`, `remote` | `make gen-config`<br>`make gen-env` | `plug_configs_test.go` | [设计] 运行时配置必须在 plug.configs 登记；实现不得另起参数名或硬编码默认值。 |
| plug | [`plug.errors`](_meta/plug.errors.yaml) | `contracts/plug/errors/*.yaml` | 错误码：wire / backend / frontend 三类 | 登记跨端错误码（wire / backend / frontend）与错误目录 | `errors` | `make gen-errors` | `errors_test.go` | [设计] 业务错误翻译在 service 层完成；tables/queries/lifecycles 不直接决定 HTTP 状态码或用户文案。 |
| plug | [`plug.i18n`](_meta/plug.i18n.yaml) | `contracts/plug/i18n/*.yaml` | 文案、locale 与展示格式 | 登记文案 key、locale 与展示格式 | `strings` | `make gen-i18n-usage` | `i18n_test.go` | [设计] 文案 key 按业务语义命名，不要按页面位置、控件名或英文原文命名；同一语义跨页面复用一条文案。 |
| plug | [`plug.protocol.http.request`](_meta/plug.protocol.http.request.yaml) | `contracts/plug/protocol/http/request.yaml` | HTTP 请求：请求头与传输层头 | 登记跨 operation 复用的 HTTP 请求头与传输层头 | `headers`, `header_values`, `transport`, `forbidden` | — | `http_plug_test.go` | [设计] 请求头注册表只收跨 operation 复用的通用头；不要把单个接口的业务字段塞成 header（能放 path/query/body 的就放那里）。 |
| plug | [`plug.protocol.http.response`](_meta/plug.protocol.http.response.yaml) | `contracts/plug/protocol/http/response.yaml` | HTTP 响应：状态映射、错误码、响应头与码表 | 登记 HTTP 状态映射、响应头、错误码与码表 | `headers`, `status`, `codes`, `errors`, `wire_mapping_fallback`, `wire_mappings` | `make gen-errors`<br>`make gen-graph` | `errors_test.go`<br>`http_plug_test.go` | [安全] 响应只投影稳定的成功/失败语义；不要把内部异常、堆栈、SQL 或上游原文直接作为 msg/data 暴露。 |
| plug | [`plug.protocol.http.middleware`](_meta/plug.protocol.http.middleware.yaml) | `contracts/plug/protocol/http/middleware.yaml` | HTTP 请求管线：中间件顺序与认证/限流/超时/HTTPS/CORS/安全头/CSRF/XSS 语义 | 登记全局 HTTP 中间件管线顺序与认证/限流/安全执行语义 | `chain` | — | `http_plug_test.go` | [安全] 安全、认证与限流是全局入口管线的一部分；不要在单个 handler/service 里写绕过分支，例外必须走显式策略契约。<br>[设计] 中间件只处理横切步骤；不要把业务规则、数据访问或权限点判断塞进中间件。 |
| plug | [`plug.access`](_meta/plug.access.yaml) | `contracts/plug/access.yaml` | 入口限流与审计策略 | 需要为协议入口设计限流与审计事件策略时 | `auths`, `limits`, `audits`, `records` | — | `access_test.go` | [流程] 新增或修改写入口时同步设计访问策略；不要先上线再补审计/限流。 |
| plug | [`plug.rbac`](_meta/plug.rbac.yaml) | `contracts/plug/rbac.yaml` | 权限点目录与 requirements 权限要求索引 | 需要登记权限点，或为 flow/service/route 声明权限要求时 | `permissions`, `requirements` | — | `rbac_test.go` | [设计] 权限点按资源+动作建模，不要按页面、按钮或菜单项拆成一次性权限。 |
| plug | [`plug.logs`](_meta/plug.logs.yaml) | `contracts/plug/logs.yaml` | 实现层日志字段切面与 PII 标记 | 需要约束实现层日志字段集合与 PII 标记时 | `required`, `fields` | — | `observability_test.go` | [设计] 日志字段应可结构化消费；不要用自由文本 key=value、临时别名或把结构化字段塞进 message 代替已登记字段。<br>[安全] pii 为 true 的字段必须在输出前脱敏；不得通过自由文本消息或未登记字段泄露。 |
| plug | [`plug.versions`](_meta/plug.versions.yaml) | `contracts/plug/versions.yaml` | 全仓外部工具链、工具、镜像、服务与依赖版本矩阵 | 需要准入/锁定工具链、工具、镜像、服务引擎、第三方服务、规范或直接依赖版本时 | `toolchains`, `tools`, `services`, `third_parties`, `specs`, `libraries` | — | `versions_test.go` | [设计] forbidden 只记录“相似但不引入”的库及原因；不要把它当许可证/安全漏洞名单或与当前不相关的候选清单。 |
| 元契约 | [`meta.index`](_meta/index.yaml) | `contracts/_meta/index.yaml` | 契约索引字段规范：contracts 目录树、apps 全量清单与关联校验 | 修改索引自身：调整 contracts/apps 树字段或关联校验时 | `contracts`, `apps` | — | `index_test.go` | [流程] 新增、删除或改名 contracts/ 或 apps/ 下的条目时，必须在同一次变更同步索引；不要留下未登记或悬空条目。<br>[设计] 不要把源码依赖方向、import 白名单或目录增长规则写进 apps；apps 只登记目录/文件、约束类别及契约/生成/测试关联。<br>[安全] 不要把 node_modules、dist、coverage.out 等本地/生成产物展开成逐文件清单；用 ignore 标注后只保留目录或文件本身。 |
| 元契约 | [`meta.types`](_meta/_types.yaml) | `contracts/_meta/_types.yaml` | 统一类型词汇：标量族、容器与 schema 节点 | 扩展标量族、容器或 schema 节点的统一类型词汇时 | — | — | — | [设计] 不要在 _types 里新增只服务单表或单页面的类型族/参数；项目级自定义值类型放 contracts/data/types.yaml，一次性值域直接内联基础类型。<br>[设计] 不要新增无人消费的类型族参数或结构；每个新参数必须由生成器、checker 或测试实际消费。 |
| 元契约 | [`meta.styles`](_meta/_styles.yaml) | `contracts/_meta/_styles.yaml` | 全局样式契约：primitive/语义/品牌/主题与配方词汇 | 扩展全局样式 token、语义角色、主题或控件配方词汇时 | — | — | — | [设计] 不要把单个页面、业务实体或某个组件的私有颜色提升为全局 token/theme；全局样式只收可跨页面复用的语义角色和配方词汇。<br>[设计] 全局语义角色按用途命名，不要按具体颜色值或品牌名命名；品牌差异交给 brands/themes。 |
| 元契约 | [`meta.widgets`](_meta/_widgets.yaml) | `contracts/_meta/_widgets.yaml` | widget 契约：分组、渲染、props/triggers 与视觉配方 | 定义或演进 widget 分组、组件接口与视觉配方时 | — | — | — | [设计] widget 的 props/triggers 不要绑定具体页面或业务实体名；组件接口只表达可复用的通用能力，业务语义由页面 sources/bind 注入。<br>[设计] 不要为单个页面复制新 widget 或仅换色的变体；先用已有变体、配方参数和容器布局表达差异。 |
<!-- END GENERATED CONTRACT TABLE -->

## 参考文档

- [`docs/playbooks/contract-change.md`](../docs/playbooks/contract-change.md)：契约变更操作手册（定位、改动、生成与校验）
- [`docs/guides/architecture.md`](../docs/guides/architecture.md)：仓库架构、契约体系与实施进度
- [`docs/guides/contract-do-not-review.md`](../docs/guides/contract-do-not-review.md)：`_meta.do_not` 的分类、落点与审查
- [`docs/guides/testing.md`](../docs/guides/testing.md)：测试策略与质量门槛
- [`docs/index.md`](../docs/index.md)：文档地图
- [`docs/adr/`](../docs/adr/)：已定决策与否决方案
- [`docs/contracts/generated/`](../docs/contracts/generated/)：契约生成的人读视图（禁止手写）
