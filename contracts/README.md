# 契约层（contracts）

> **本目录是本仓库的唯一真相源（Single Source of Truth）。**
> 所有实现——Go 代码、Vue 代码、SQL 迁移、配置、文档、测试——都是本目录的**投影**。
> 契约表达力不足时，**扩展契约**，而不是把真相下沉到实现。

---

## 0. 本文件的范围

本文件只写**契约的元规则**：怎么定义、怎么引用、怎么校验、怎么演进、什么不能做。
它不是教程，也不是操作手册。

| 内容 | 写在哪 |
|---|---|
| 契约元规则、ID、分层、拆分、盲区 | **本文件** |
| 步骤与命令序列 | `docs/playbooks/contract-change.md` |
| 为什么这样设计、否决了什么 | `docs/adr/` |
| AI 跨任务硬约束 | 根 `AGENTS.md` |
| 某条契约的字段与取值 | 各契约文件自身 |
**判断新内容该不该写进本文件**：它是"所有契约都要遵守的规则"吗？是 → 写；只对某一类契约适用 → 写到该组 README 或文件头。

---

## 1. 核心原则

### 1.1 契约大于一切

| 推论 | 具体含义 |
|---|---|
| 实现由契约生成 | 类型、常量、路由、生命周期、DDL 均从本目录产出 |
| 生成物不可手改 | `**/generated/`、`build/contracts/` 与 `apps/api/migrations/` 是产物；手改会被 CI 拦截 |
| 需求变更先改契约 | 禁止"先写代码后补契约" |
| 契约不丢信息 | SQL 特性用结构化字段表达（归档条目、`columns` + `indexes[].expression` 混合表达式索引），禁止塞回原生 DDL |

### 1.2 契约的判定标准

只有同时满足三条才是契约：

1. 跨实现被消费（前后端、应用与模块、代码与运维）
2. 可被机器校验或生成
3. 描述"必须成立的事实"，不描述"如何实现"

不满足的放 `docs/`，不要放本目录。

### 1.3 enforcement 三档

| 档位 | 含义 | 机器证据 |
|---|---|---|
| `generated` | 从契约生成代码，手改即漂移 | `enforcement_gates.generated.<type>` 里的 `make <target>` 必须存在 |
| `tested` | 有测试断言契约 | `enforcement_gates.tested.<type>` 里的测试文件必须存在 |
| `review-only` | 只能靠 review，必须显式标注 | 不登记 gate，风险可见 |

`generated+tested` 同时要求两组证据。`contracts/index.yaml` 的 `enforcement_gates` 是唯一登记处：
按契约类型登记生成目标与测试文件，`contract-check` 校验目标/文件存在，并拒绝声明了
`generated` / `tested` 却没有 gate 的条目。

`generated` 只给被现有 `make gen-*` 消费并产出受检产物的类型（DDL、OpenAPI、errors、
scenarios、HTTP components）；只由 checker 校验、没有生成器消费的契约（queries、lifecycles、
pages、platform.rbac）标 `tested`。`tested` gate 对声明了 `_meta.rules` 的类型要求测试文件
至少断言一条该类型规则；没有 `_meta.rules` 的类型只校验测试文件存在。

**没有 `enforcement` 声明的文件不算契约。**

### 1.4 契约能保证什么、不能保证什么

| 契约 + 闸门能保证 | 契约无法保证 | 靠什么补 |
|---|---|---|
| 接口形状不漂移 | 字段语义是否被正确理解 | `docs/reference/glossary.md` + review |
| 状态转换穷举 | 业务规则是否被正确实现 | `features/flows` 的可执行用例 |
| 表结构与迁移一致 | 事务边界与并发是否正确 | 集成测试 + race |
| 前后端类型一致 | 性能是否退化 | 基准测试 |
| 枚举、权限、错误码一致 | 契约本身是否写错 | review + 真实用例回归 |
| 引用关系不越层 | 时序与重试的真实行为 | 并发与重试测试 |

**结论**：契约决定"能编译什么"，闸门决定"能合入什么"，流程决定"AI 会先做什么"。三者缺一，一致性只是口号。不要指望契约替代测试；契约没覆盖时，先问能否扩展表达力。

---

## 2. 目录结构与契约分组

```
contracts/
├── README.md                 # 本文件：规范正文
├── index.yaml                # 契约地图：所有条目的 ID / 路径 / 消费者 / 强度
├── _meta/                    # 契约元规范（非业务契约，不登记 index）
│   ├── README.md             #   AI 入口：写前读什么、写后跑什么
│   ├── _types.yaml           #   共享类型族（值域参数）
│   ├── data.tables.yaml      #   物理表字段树 + 值域 + 规则（单一源）
│   ├── data.storage.yaml     #   存储拓扑字段树 + storage-* 规则
│   ├── data.entities.yaml    #   实体字段树 + 值域 + 规则
│   ├── data.queries.yaml     #   查询字段树 + 值域 + 规则
│   └── data.enums.yaml       #   枚举字段树 + 值域 + 规则
├── project.yaml              # 项目元信息 + 应用组合（derive 的唯一输入）
│
├── data/                     # ① 数据契约（模型、边界与取舍见 data/README.md）
│   ├── tables/<file>.yaml    #   物理表（_base.yaml 为基类，不是物理表）
│   ├── entities/<file>.yaml  #   业务读模型（_base.yaml 为基类）
│   ├── queries/<scope>.yaml  #   读写形状：入参/返回/索引引用，不含 SQL
│   ├── enums/<module>.yaml   #   跨端枚举：按 owner_module 拆分，integer code ↔ 名称
│   ├── storage.yaml          #   单例：引擎归属 / ID 生成方式 / 条目化的保留 / 归档 / 多 key 缓存
│   ├── types.yaml            #   单例：项目级值类型词汇（type + 固定参数）
│   └── migrations/           #   迁移策略契约（占位；生成 SQL 在 apps/api/migrations）
│
├── capabilities/             # ② 能力层：services + lifecycles + queues/crons + protocols
│   ├── services/<module>.yaml #   服务：services + schemas（interface 名由 owner_module + file 派生）
│   ├── lifecycles/<dimension>.yaml # 状态机生命周期：subjects(entity+field)、states、create/destroy/transitions，锚到 service step
│   ├── queues.yaml               #   消息队列：event 广播 / command 点对点，不按模块拆分
│   ├── crons.yaml            #   周期任务：全部 cron，不按模块拆分
│   ├── http_route.yaml       #   HTTP 路由注册表：client / version / 业务路径 / auth
│   └── protocols/
│       ├── http/<module>.yaml #   HTTP 绑定：只写协议差异，service 指回 service
│       ├── socket/            #   占位：协议契约待设计
│       ├── websocket/         #   占位：协议契约待设计
│       ├── rpc/               #   占位：协议契约待设计
│       └── graphql/           #   占位：协议契约待设计
│
├── features/                 # ③ 功能契约（面向用户）
│   ├── routes.yaml           #   路由、菜单、布局
│   ├── pages/<page>.yaml     #   页面：info、ui（widget/字段）、sources、actions
│   ├── widgets.yaml          #   全局 widget 使用注册（页面引用 → widget/pages/variants）
│   └── flows/<flow>.yaml     #   多条 pipelines + operation 的 input/output/steps（每步 rules） + 分层规则
│
├── scenarios/                # ④ 验收证据（query / HTTP / 页面三层）
│   ├── tables/<file>.yaml        # query 入参 → 返回 → 表数据
│   ├── protocols/http/<file>.yaml # operation → 请求/响应 → 表数据（引用 tables）
│   └── pages/<file>.yaml         # 页面动作 → 页面/数据 → 表数据（引用 protocols）
│
├── platform/                 # ⑤ 平台契约（工程约束）
│   ├── inits.yaml            #   系统启动编排：后端初始化方法 + 前端 client 方法 map
│   ├── env.yaml              #   环境清单与部署配置（域名、连接串、密钥占位、安全开关）
│   ├── logs.yaml             #   实现层日志字段切面（queries / services / protocols / flows / actions）
│   ├── monitoring/           #   占位（.gitkeep）：监控契约待实现
│   ├── access.yaml           #   入口限流与审计策略
│   ├── rbac.yaml             #   RBAC：权限点目录与 requirements 三组权限要求索引
│   ├── quality.yaml          #   测试策略与门槛
│   ├── protocol/http/{request,response,middleware}.yaml
│   ├── registry.yaml         #   终端与模块注册表
│   ├── configs.yaml          #   平台配置参数注册表（backend / frontend）
│   ├── errors/               #   _base.yaml + 按模块拆分；errors[] + kind: frontend|wire|backend
│   ├── versions.yaml        #   全仓外部版本矩阵（工具链 / 工具 / 镜像 / 服务引擎 / 规范 / 直接依赖）
│   ├── architecture.yaml      #   架构约束：只负责 apps 目录（规则优先目录树 + apps 内映射 + 目录级单向依赖树）
│   └── i18n/                 #   _base.yaml + 按模块拆分的文案文件
```

人读视图（`lineage.md` / `data.md` / `errors.md` / `rbac.md`）在 `docs/contracts/generated/`。
机器投影物（OpenAPI / 验收场景）由 `make gen-openapi` / `make gen-scenarios` 写入 `build/contracts/`，不入库；见 4.7。

### 2.1 组 README 索引

契约元规则在本文件；各组的类型规范在各组 README，按任务取用：

| README | 何时读 |
|---|---|
| `_meta/README.md` | 写 / 改任何契约字段前 |
| `data/README.md` | 加表 / 写查询前 |
| `capabilities/README.md` | 加 API / 生命周期 / 异步任务 / 跨模块 service 前 |
| `features/README.md` | 改页面 / 流程 / 规则前 |
| `scenarios/README.md` | 改 query / HTTP / 页面验收场景前 |
| `platform/README.md` | 改错误码 / 权限 / 配置 / 观测约定前 |

---

## 3. 锚点机制

### 3.1 ID 规范

```
<group>.<type>.<scope>.<name>[.<item>]
```

| 组 | 示例 |
|---|---|
| data | `data.tables.account`、`data.tables.account.columns.number`、`data.tables.account.constraints.ck_account_deleted_consistent`、`data.enums.account.enums.account_status`、`data.queries.account.queries.get_account`、`data.storage`、`data.tables.base` |
| capabilities | `cap.services.account.services.get`、`cap.lifecycles.account`、`cap.crons.crons.purge_expired`、`feature.flows.account.rules.number_format`、`cap.queues.queues.token_issued`、`cap.http_route`、`cap.protocols.http.account.paths.admin.v1.account.post` |
| features | `feature.routes.admin.account_list`、`feature.pages.account_list` |
| platform | `platform.errors.account.errors.ACCOUNT_NOT_FOUND`、`platform.rbac.permissions.account_read`、`platform.rbac.permissions.account_create` |

规则：

- 只用小写、数字、下划线、点分隔；`feature.routes.<client>` 的 client 段允许连字符（取 platform.registry.clients.<client> 中已登记的 client 名）
- **ID 一旦发布不可改名**；改名 = 新 ID + 旧 ID 标 `deprecated`
- 跨文件引用一律写 ID，**禁止写文件路径**

**集合契约 vs 项契约**：一个文件可以承载一组同类契约。每个可寻址项必须有显式 `id`，或由文件 ID + 显式 `name` 确定性派生；禁止从文件内容猜名称。`data.queries` 的项采用后者：`name` 显式，项 ID = `<文件 id>.<snake_case(name)>`。

| 集合文件 | 文件 ID | 项 ID |
|---|---|---|
| `data/types.yaml` | `_types` | `_types.customs.<id>` |
| `data/tables/<file>.yaml` | `data.tables.<file>` | `data.tables.<file>.columns.<column>` / `data.tables.<file>.constraints.<name>` |
| `data/queries/<scope>.yaml` | `data.queries.<scope>` | `data.queries.<scope>.queries.<id>`（id 显式） |
| `data/enums/<module>.yaml` | `data.enums.<module>` | `data.enums.<module>.enums.<id>`（id 显式；跨文件全局唯一） |
| `platform/rbac.yaml` | `platform.rbac` | `platform.rbac.permissions.<id>` |
| `platform/errors/<module>.yaml` | `platform.errors.<module>` | `platform.errors.<module>.errors.<CODE>`（code 全局唯一，模块参与身份） |

`platform.errors` 的项 ID 是 `platform.errors.<module>.errors.<CODE>`：文件 stem 即模块，code 归属由文件决定；文件 stem 必须与 `platform.registry.modules` 一一对应，`owner_module` 必须登记且等于 `platform.registry.modules.<stem>`。kind 为 `frontend | wire | backend`：wire 必须映射 HTTP code，backend 仅后端并经 `wire_mappings` 转换，frontend 为前端自产生错误。业务码的分配真相源是 `platform/protocol/http/response.yaml` 的 `code_mapping_rules.<module>.codes`（已下线码进 `reserved`），`codes` 登记每个 wire 错误的 `code / status`，status 来自 `status_mapping_rules`。

所有带 `owner_module` 的契约文件（capabilities / data / platform.errors / platform.i18n）都必须指向已登记模块；`cap.services` / `cap.lifecycles` / `cap.protocols.*` 与 data 的 queries/entities/tables/enums 还必须登记在 `platform.registry.modules.<module>` 的对应列表，`module-inventory` 双向校验。`feature.pages` / `feature.flows` / `cap.protocols.*` 的 `owner_client` 必须是已登记 client，并分别登记在 `platform.registry.clients.<client>.pages/flows/protocols`，`client-inventory` 双向校验；协议同时登记到 module 的 `protocols`。

`data.storage` 是单例契约，但表/缓存/对象条目有 ID：`data.storage.tables.<engine>.<database>.<id>` / `data.storage.caches.<engine>.<key>` / `data.storage.objects.<engine>.<bucket>.<object>`；`tables/_base.yaml` 的 ID 固定为 `data.tables.base`，由 checker 写死识别。

### 3.2 唯一顺序：单向链

```
feature ──> capabilities ──> data
              ├── services ──> data.queries
              ├── services ──> lifecycles / rules / queues
              ├── lifecycles ──> services（step 锚点）
              └── queues / crons ──> services

platform.inits ──> services / crons（backend 方法）/ feature.flows operation（frontend 方法）
```

除 `platform.inits` 这个启动入口例外，契约依赖只有这一条链，**没有反向**。capabilities 内部允许 `services → lifecycles/rules/queues`（业务依据）；`lifecycles/rules` 允许引用 `data.entities.*` 作为业务主体，但禁止引用 `data.tables` / `data.queries` / `data.storage`。

| 环节 | 职责 | 锚点写在哪 |
|---|---|---|
| feature | 定义用户功能 | 锚 `capabilities`（service / lifecycle / rule / event） |
| capabilities | 实现 + 业务规格 | service 锚 `data`（steps → queries；写表由 query 反向推导）；service 锚 `lifecycles/rules/queues` |
| data | 持久化 | 无下游 |

**所有跨层关系只在上游写一处**：

| 边 | 写在 | 字段 |
|---|---|---|
| feature → capabilities | 页面契约 | `actions.steps[].operation`（flow operation）；`visible` / `enable` 守卫动作 |
| capabilities/protocols → capabilities/services | protocol operation | `service` |
| capabilities/services → capabilities/services | service steps | `kind: service` + `service` |
| capabilities/services → features/flows | service steps | `kind: logic/when` + `rules` |
| capabilities/services → capabilities/lifecycles | service steps | `lifecycles[]`（create/destroy/transitions.<id>） |
| capabilities/lifecycles → capabilities/services | lifecycle action | `implemented_by`（由 step.lifecycles 生成） |
| capabilities/services → capabilities/queues.yaml | service steps | `kind: queue` + `queue` |
| capabilities/crons → capabilities/services | cron 声明 | `service` 只执行；`start_by` 至少一项，指向 `platform.inits.backend.<id>` 或外部 `kind: cron_start`；`stop_by` 回写外部 `cron_stop`，可为空 |
| capabilities/queues.yaml + crons.yaml → capabilities/services | consumers/crons | `service` |
| capabilities/services → data | service 契约 | `steps[].query` / query `errors` |
| data.queries → data.tables | 查询项 | `tables`（kind/columns）/ `crud` / `index_ref` / `constraints` / `caches` / `archive` |
| data.entities → data.tables | 实体 | `model.tables` / `source.column` / `type` + `source.join.from/to` |
| data.tables → 上游（反向） | 表文件 | `table.entities` / `table.references` / `table.referenced_by` / `table.queries`（生成物，checker 校验） |
| data.entities → 上游（反向） | 实体文件 | `model.includes` / `model.included_by`（`{field, entity, cardinality}` 生成物）/ `model.queries`（生成物） |
| data.queries → 上游（反向） | 查询项 | `used_by`（生成物，指向 `cap.services.*`，不得为空） |

### 3.2.1 capabilities 的业务规格引用

capabilities 契约内部按业务主体引用 `rules` / `states` / `queues`，不再有 `business.*`：

| 不要写 | 改写为 |
|---|---|
| `returns: data.entities.account` | `returns: data.entities.account` |
| `emits: cap.queues.*` | 由 `queues[].emitted_by` 声明；service 的 `kind: queue` step 用单值 `queue` 引用 |
| `service 条目声明 preconditions` | 由 `feature.flows.*.implemented_by` 声明；service 的 `kind: logic/when` step 用 `rules` 引用规则 |

理由：service 是规则的实现，**实现不反向声明"我实现了谁"**——那由 `implemented_by` / `emitted_by` 锚点。两处都写必然漂移。

capabilities 内部允许 `services → lifecycles/rules/queues/crons`：`kind: logic/protocol` 的 `rules`、任意 kind 的 `lifecycles`、`kind: queue` / `kind: cron_start` / `kind: cron_stop` 的单值目标。`kind: protocol` 必须写 `cap.protocols.external.<file>.operations.<id>` 并指向已声明的外部协议 operation（契约类型 `cap.protocols.external`，目录 `contracts/capabilities/protocols/external/`）；`kind: cron_start` / `cron_stop` 是外部启停步骤，不得位于 handler service。这是同组内的业务依据，不是跨层引用。

`lifecycles` / `rules` 允许引用 `data.entities.*` 作为业务主体（生命周期的 `subjects[].entity`、规则的实体），但禁止引用 `data.tables` / `data.queries` / `data.storage`。生命周期必须同时写 `subjects[].field`：一个契约描述一个状态机，`subjects[]` 可列出共享该状态机的多个实体状态字段（同枚举、同 `owner_module`）；同一 `(entity, field)` 只能被一份契约声明。`business.*` 已全部移除。

### 3.3 图校验（⬜ P2）

以下为 P2 目标；`make contract-graph` / `make contract-impact` 当前是占位目标（`exit 1`），尚未产生保护。

```bash
make contract-graph     # 校验 + 按需生成 graph / lineage
make contract-impact id=data.tables.account.columns.number
```

| 检查 | 失败 |
|---|---|
| ID 重复 | 报错 |
| 悬空引用（dangling ref） | 报错 |
| 越层引用 | 报错 |
| 循环依赖（未标 `bidirectional: true`） | 报错 |
| 孤儿契约（无入边，白名单除外） | 警告 |
| 生成物与契约不一致 | CI 失败 |

血缘**自动推导，不手写**：

```
feature.pages.account_list
  ├─ cap.protocols.http.account.list ─service→ cap.services.account.list
  │    └─ kind=logic → data.queries.account.queries.list_accounts
  └─ cap.protocols.http.account.paths.admin.v1.account.post ─service→ cap.services.account.create
       ├─ kind=logic → data.queries.account.queries.create_account
       └─ rules → feature.flows.account.rules.*
            └─ implemented_by → cap.services.account.create

cap.lifecycles.account ─subjects(status)→ data.entities.account ─table→ data.storage.tables.postgres.webseed.account
```

### 3.4 契约变更流程

改任何契约前必须回答四问：

1. 是否破坏兼容？是 → 升版本或走弃用流程
2. 是否需要新版本？URL major（`/v1` → `/v2`）
3. 是否需要数据迁移？先改 `data/tables`，再生成迁移
4. 影响面是什么？`make contract-impact id=<id>` 输出受影响的 API、页面、测试、生成物（⬜ P2 未实现，当前靠人工检索）

**变更必须原子**：一个 PR 内同时包含 契约 + 生成物 + 实现 + 测试。
禁止"先合契约、实现下个 PR 补"——那会让 CI 长期红，闸门失效。

评审分级：

| 变更类型 | 要求 |
|---|---|
| 改 ID、删字段、改枚举值、改错误码含义 | 额外 review + 影响面报告 |
| 新增可选字段 / 新端点 / 新契约文件 | 常规 review；新文件必须同步 `index.yaml` |
| 修改 `do_not`、`summary`、注释 | 无需额外 review |

### 3.5 演进规则

| 规则 | 说明 |
|---|---|
| ID 不可改名 | 改名 = 新 ID + 旧 ID 标 `deprecated` |
| `schema_version` | 每个契约文件带版本；格式升级写批量迁移脚本，禁止新旧格式长期共存 |
| 废弃窗口 | API 字段 ≥90 天；契约条目 ≥1 个发布版本 |
| 契约总量 | 业务契约 ≤60 个文件；超出说明拆太细或范围失控 |
| 只增不改 | `additive_only`：加字段 / 加端点合法，改语义不合法 |

---

## 4. 单文件规范

### 4.0 index.yaml 的 path 约定

`index.yaml` 中的 `path` **相对 `contracts/` 目录**，例如 `data/tables/account.yaml`。
生成器与校验器统一按此规则拼接，避免仓库绝对路径进入契约。

`_meta/` 是契约字段规范与脚本入口，不登记 `index.yaml`；`build/contracts/` 是构建投影物，不在本目录，也不登记为业务契约。

每个 entry 必填 `id` / `path` / `summary` / `consumers` / `enforcement` / `stability`：`path` 是相对 `contracts/` 的干净路径（禁止绝对路径、`..`、冒号与首尾空白），`consumers` 是非空去重标签列表（允许大小写；段内允许 `_`，段间允许 `-` / `/` / `.`，如 `api`、`web/admin`、`Web/Admin`），`enforcement` 只能是 generated / generated+tested / tested / review-only，`stability` 只能是 stable / draft / deprecated；顶层 `schema_version` 必须为 1；未知键与非法值由 `contract-check` 报 `schema.*`。

### 4.1 文件结构（按职责分层）

| 层 | 位置 | 内容 |
|---|---|---|
| 类型规范 | `_meta/<type>.yaml` | 字段树 + 值域 + 可机器校验的类型级 `rules` |
| 类型指导 | `<group>/README.md` 或 `<type>/_base.yaml` 的 `do_not` | 不可机器化的通用反例 |
| 实例元数据 | 文件正文 | `id` / `summary` / `stability` / 实例级 `do_not` |
| 人类注释 | 文件第一行 | 一句 `# <用途>`，不承载机器信息 |

```yaml
# 账号主表。表结构真相源，migrations 由本文件生成。

id: data.tables.account
summary: "账号主表"
stability: stable
do_not:                        # 只写实例级；通用约束见组 README 或 _base
  - "number 唯一索引必须全局唯一，不加 live_only"

table:
  name: account                  # 物理表名；必须显式声明，本仓库保持单数
  ...
```

- 契约文件名与物理表名解耦：文件名决定契约 ID；物理表名必须显式声明；本仓库统一单数
- `stability` 流转见 `contracts/_meta/README.md` §5.1：`stable` 只能用户手动设置/降级，生成器只产出 `draft`；`stable` 前必须替换 TODO 并跑 `make contract-check`
- 类型由文件级 ID 推导（`data.tables.account` → `data.tables`；`data.enums` 等按完整 ID 匹配 `_meta/<type>.yaml`；`data.storage` 是单文件契约，字段树见 `_meta/data.storage.yaml`，由 `storage-*` 规则校验；`data.tables.base` / `data.entities.base` 由 checker 固定识别），实例文件无需声明 `type`
- 生效元数据 = `_meta/<type>.yaml` + 继承的 `_base` 字段 + 文件字段覆盖
- **通用约束不要复制到每个文件**：复制即漂移
- **不写 `refs`**：依赖关系由脚本从 `service` / `operation` / `protocol` / `query` / `tables` / `columns` / `source` / `target` / `lifecycles` / `topic` / `dispatch` / `cron` 等结构化字段自动推导

### 4.2 拆分与行数

| 类型 | 拆分单位 | 建议上限 |
|---|---|---|
| `data/tables/*` | 一物理表一文件 | **不限** |
| `data/entities/*` | 一逻辑实体一文件 | 150 |
| `capabilities/services/*` | 一模块一文件（services + schemas；interface 名由 owner_module + file 派生） | 250 |
| `capabilities/queues.yaml` / `crons.yaml` | 单文件，按触发源拆分 | 不限 |
| `capabilities/protocols/http/*` | 一模块一文件；>15 接口按子域再拆 | 200 |
| `capabilities/lifecycles/*` | 一个状态机一文件 | 150 |
| `features/flows/*` | 一业务主体一 flow（pipelines + operations + rules + steps） | 300 |
| `features/pages/*` | 一页面一文件 | 150 |
| `scenarios/tables/*` | 一数据层场景文件 | 200 |
| `scenarios/protocols/http/*` | 一协议层场景文件 | 250 |
| `scenarios/pages/*` | 一页面场景文件 | 250 |
| `platform/**` | 一关注点一文件 | 150 |
| `index.yaml` | 只放摘要 | 400 |
| 各组 `README.md` | 规范正文（含图示与对照表） | 450 |

行数是可读性建议，不是机器闸门；按业务内聚拆分，不为行数强行拆文件。

### 4.3 防过度拆分

拆完每个文件 < 20 行，或必须同时读 5 个以上文件才能理解一个概念 → 合并。

### 4.4 示例必填

每个契约至少提供：

- **1 个正例**：合法输入 + 期望输出
- **1 个反例**：最容易被 AI 写错的用法

没有示例的契约视为不完整——AI 会自行编造"合理但错误"的用法。反例写 `do_not`（实例级）；通用反例写组 README 或 `_base`。

### 4.5 约束写在哪里

四层，按"适用范围从大到小"放：

| 层 | 位置 | 例子 | 维护 |
|---|---|---|---|
| **类型级（可执行）** | `_meta/<type>.yaml` 的 `rules` | "所有表必须写 table.queries" | 机器校验 |
| **类型级（指导）** | `<group>/README.md` 或 `<type>/_base.yaml` 的 `do_not` | "所有表不要手写 migrations" | 一处定义，全类继承 |
| **组级** | `<group>/README.md` | "features 不引用 data"、"实体在 data 层" | 手写，稳定 |
| **实例级** | 契约正文 `do_not` | "account.status 使用 integer；枚举只在 entity"、"游标分页要有 tiebreaker" | 就近，只写本文件特有约束 |
| **全局** | `index.yaml` 的 `global_notes` | "错误响应由生成器注入" | 跨文件坑，极少 |

例外：`features/flows/*` 的 `rules` 是领域规则集正文，不是类型规则清单；除此以外具体契约禁止顶层 `rules`；嵌套的数据属性可以叫 `rules`，不视为契约规则。

**不建目录级 index 汇总约束**，原因：

1. 与 `index.yaml` 功能重叠——后者已是全局索引
2. 手写必漂移，生成则多一层间接
3. 违反就近原则：约束离定义越远，越容易在改动时被遗忘
4. 组级规范已有 `README.md` 承载

判断标准：**改这个契约时会看到它的约束吗？** 会 → 写在该文件；不会 → 上移一层。

### 4.5.1 `do_not` 的去重规则

每条 `do_not` 必须包含**该契约的具体标识**（表名、字段名、枚举 name、方法名、规则名、页面名）。

| 写法 | 判定 |
|---|---|
| `account.status 使用 integer；枚举只在 entity` | ✅ 含字段名，实例级 |
| `游标分页必须有唯一 tiebreaker（created_at, number）` | ✅ 含字段名，实例级 |
| `不要手写 migrations` | ❌ 所有表都适用 → 上移组 README 或 `_base` |
| `不要绕过软删过滤` | ❌ 所有软删表都适用 → 上移 |

**同一句话只能出现一次**：在组 README / `_base` 或某个契约文件里，不能两处都有。
`make contract-check` 的 `schema.do-not-duplicate` 会检查重复并报告。

### 4.5.2 `fields` 的排版

所有契约的顶层 `fields` 一律竖排（每个键一行）；嵌套 `item_fields` 不限制。`contract-check` 的 `schema.fields-style` 会拦住括号写法，避免 AI 在两种风格间来回切换。

### 4.6 人读视图自动生成

`docs/contracts/generated/` 下的视图由契约生成，**禁止手写**（`errors.md` ✅；其余 ⬜ P2）：

| 文件 | 来源 | 状态 |
|---|---|---|
| `errors.md` | `platform/errors/*.yaml` | ✅ `make gen-errors` |
| `rbac.md` | `platform/rbac.yaml` | ✅ `make gen-rbac` |
| `data.md` | `data/tables/*.yaml` | ⬜ P2 |
| `lineage.md` | `make gen-graph`（当前含 `platform.configs` 参数 `applies_to` 应用关系） | ✅ |

AI 读 YAML，人读 Markdown，单一源。手写视图必然与契约漂移。

### 4.7 投影物（`build/contracts/`）

`contracts/` 只保留源。机器投影物写入仓库根 `build/contracts/`，该目录 gitignored，禁止手改；人读视图在 `docs/contracts/generated/`。

| 产物 | 来源 | 消费者 | 生成 |
|---|---|---|---|
| `openapi/admin.yaml` | `capabilities/protocols/http/*.yaml` + `platform/protocol/http/{request,response,middleware}.yaml` + services/entities/enums/errors/queues | `gen_openapi_types`（读取 `build/contracts/openapi/admin.yaml`）、`contract-compat`（临时生成）、oapi-codegen、Swagger UI/Scalar | `make gen-openapi` |
| `scenarios/tables.yaml` | `scenarios/tables/*.yaml` | table/seed 测试；独立 query runner（规划中） | `make gen-scenarios` |
| `scenarios/protocols/http/manifest.yaml` | `scenarios/protocols/http/*.yaml` | `acceptance_http` | `make gen-scenarios` |
| `scenarios/pages.yaml` | `scenarios/pages/*.yaml` | Playwright runner | `make gen-scenarios` |

已删除的投影物：

| 产物 | 原因 |
|---|---|
| `async/manifest.yaml` | 没有 worker 消费者；内容只是 ID/name/排序。worker 落地时再从 `cap.queues` / `cap.crons` 生成。 |
| `features/flow-closure.yaml` | 没有代码消费者；属于人读视图，按需生成，不入库。 |

`graph.json` 仍按需生成（临时目录 / CI）；`lineage.md` 等人读文档统一进 `docs/contracts/generated/`。
`db` 产物（`schema.sql`、`migrations/*.sql`）输出到 `apps/api/`，不在 `contracts/`。

`make gen` 是聚合入口；`make gen-check` 对其余入库生成物做 diff 校验，OpenAPI/scenarios 通过重新生成校验。

---

## 5. 契约层的 AI 规则

阅读顺序与读取预算见 `docs/index.md` §1；本节只写契约层特有的内容。

契约不足 → 先改契约，再实现；禁止"先写代码后补契约"。
`make gen` 是契约 → 产物，不是生成契约；新建契约用 `make contract-new`。

### 5.1 生成器（已实现）

| 生成器 | 输出 | 状态 |
|---|---|---|
| graph | `used_by` 写回；rules/states/queues 锚点；`lineage.md`（当前含 `platform.configs` 的 `applies_to` 应用关系） | ✅ 写回 / ⬜ 全量 lineage |
| errors | `platform/errors/*.yaml` → 错误码文档 | ✅ |
| db | DDL / migrations / sqlc 输入 | ✅ `schema.sql` + `0001_baseline.sql`；增量 diff ⬜ P5 |
| openapi | 合并 spec 并展开 service schemas | ✅ |
| model | `data.entities` / `data.enums` → Go/TS 模型 | ✅ |
| scenarios | `scenarios/{tables,protocols/http,pages}/*.yaml` → `build/contracts/scenarios/` 三层验收清单 | ✅ |
| web | `features/routes.yaml` + `features/pages/*.yaml` → 前端代码 | ⬜ P2（暂不生成 apps 代码） |
| features | 流程/规则到校验函数、类型 | ⬜ P2 |
| platform | 配置校验、常量、CSS 变量 | ⬜ P2 |
| flows/lifecycles | `feature.flows` / `cap.lifecycles` → 校验函数 / 生命周期 | ⬜ P2 |
| service / usecase / handler / worker | apps 代码生成 | ⬜ P2 |

apps 代码生成属于实现层，不在契约阶段生成。

### 5.2 反例优先

AI 对负向约束的敏感度高于正向描述。

- 每个契约必须有 `do_not`；没有实例级反例时写空列表
- **优先记录已经发生过的错误**，而不是想象出来的风险
- `index.yaml` 的 `common_mistakes` 是跨文件反例索引，AI 可先扫这一层

### 5.3 漂移回归

每次发现 AI 写错（绕过 API 直接查表、手写状态判断、改生成物、用未登记错误码），必须做且只做其中一件：

1. 在对应契约的 `do_not` 加一条
2. 或新增一条能失败的测试断言 / `contract-check` 规则

并在 PR 描述里注明"本次沉淀了哪条约束"。

**契约要随事故变强**，而不是靠人一次写全。

---

## 6. 数据契约的特殊说明

**生成的迁移 SQL（`apps/api/migrations/*.sql`）是产物，不是真相源；`data/migrations/` 只放迁移策略契约，不放 SQL。**

```
data/tables/_base.yaml + tables/*.yaml ──> apps/api/schema.sql（目标态）
                                             ├─ diff 当前 DB ──> apps/api/migrations/<ts>_<name>.sql
                                             └─> sqlc 输入
data/storage.yaml ──> 按引擎分组的表条目 + 表级物理事实
```

`data/migrations/` 预留给迁移顺序、回滚、零停机与破坏性变更窗口等策略契约（尚未定义契约类型），不参与 `gen-db` 生成。

| 规则 | 说明 |
|---|---|
| 禁止手写迁移 | 改 `tables/*.yaml` 后跑 `make gen-db` |
| 目标引擎 | PostgreSQL 权威表 + Redis 缓存；`gen-db` 产出 PostgreSQL `schema.sql`，`live_only` 仅唯一索引可设为 true，用 `WHERE deleted_at IS NULL` partial unique index；非唯一索引需要 live 前导时显式写 `deleted_at` 列 |
| 允许受控调整 | 仅限生成器无法表达的操作（如 `CONCURRENTLY`），必须标 `-- manual-adjust: <原因>` |
| CI 双向校验（⬜ P5） | ① 空库 apply 全部迁移后 schema 必须等于契约目标态；② 契约变更必须有对应迁移 |
| 结构化 DDL | 归档用 `archive_of` 条目（`promotable` 标明能否回迁，能回迁时必须写 `on_conflict`），混合表达式索引用 `columns` + `indexes[].expression`（纯表达式索引不支持）；大表索引的并发策略由运行时迁移配置决定；**不设未结构化 DDL 字段** |

### 6.1 迁移禁止操作

生成器落地后（P2），以下操作直接报错、不产出迁移；在此之前靠 review 拦截：

| 禁止 | 替代做法 |
|---|---|
| `DROP COLUMN` | 先标 deprecated，停止写入一个版本后再删 |
| `RENAME COLUMN` | 加新列 → 双写 → 回填 → 切读 → 删旧列 |
| 给已有数据的表加 `NOT NULL` 且无默认值 | 加可空 → 回填 → 加约束 |
| 原地改列类型 | 新列 + 回填 + 切换 |

迁移文件名：`<utc_timestamp>_<snake_case_name>.sql`。

**诚实边界**：生产环境的在线 DDL（大表加索引、数据回填）无法全自动。契约约束**最终态**，迁移**过程**允许人工介入，并用 `-- manual-adjust: <原因>` 显式声明。

---

## 7. 不设契约与按需扩展

| 对象 | 理由 |
|---|---|
| CI 流水线 | 本身就是 YAML，再抽象是双源 |
| Makefile / Dockerfile / 组件树 / 样式 | 实现细节 |
| playbooks / ADR | 流程与决策记录 |
| 依赖版本 | lockfile 是唯一真相源 |
| 算法、并发实现 | 技术决策；影响行为的已进 tables / rules |
| 日志格式 | 字段名进契约，格式不进 |

按需扩展（有真实需求再建）：`capabilities/integrations.yaml`、`platform/compliance.yaml`、`platform/features.yaml`、`platform/notifications.yaml`。错误文案的 locale 目录由 `platform/i18n` 按模块拆分承担；只有 `platform.errors` 契约引用全路径 `platform.i18n.<module>.strings.<id>`，页面文案不进入该目录。

---

## 8. 当前阶段

契约与 `contract-check` 已可用；契约产物生成器覆盖 graph/errors/db/openapi/model/scenarios，apps 代码生成待实现（逐项状态见 §5.1）。OpenAPI 与 scenarios 是 `build/contracts/` 下的构建产物，不入库。

`generated` / `tested` 是当前值，不是目标值：没有 gate 的契约只能声明 `review-only`，否则
`contract-check` 报 `schema.enforcement`。data 层的 enforcement 见 `contracts/index.yaml`，进度见 `docs/guides/architecture.md`；命令入口见 `data/README.md §7`。

`_meta/<type>.yaml` 是字段规范，不是实例契约，不登记 `index.yaml`，也不产生投影物。
