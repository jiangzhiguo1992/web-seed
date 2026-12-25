---
name: contract-change
description: 修改契约（接口 / 表 / 枚举 / 生命周期 / 页面 / 配置等）的完整流程
targets: [opencode, claude, cursor]
---

# 修改契约

> 适用：任何对 `contracts/` 的改动。
> 不适用：只改文档、只改实现（后者本身违规，见文末）。
>
> 状态：`make contract-check` 覆盖全部契约类型；`make gen` 已接入 DDL / 错误文档 / Go/TS 模型（OpenAPI 投影暂缓）。

---

## 0. 硬前提

1. **契约是唯一真相源**，实现是投影。改行为 = 改契约，不是改代码。
2. **一个 PR 内闭环**：契约 + 生成物 + 实现 + 测试。禁止"先合契约、实现下个 PR 补"。
3. **单次最多改 5 个契约文件**。超过说明任务粒度太大，先拆任务。
4. **写/改前读 `contracts/README.md` + 对应 `_meta/<type>.yaml`**，不要凭字段名猜语义。
5. **生成字段**：`generated: true` 字段由 `make gen-graph` 写回，禁止手写；缺失或漂移先运行 `make gen`，不得再用旧版本迁移脚本补字段。

---

## 1. 定位要改的契约

```bash
# 只在索引里查目录、ID、desc 与关联，不读实现正文
grep -n "<关键词>" contracts/index.yaml
```

或直接沿 `contracts/index.yaml` 的 `contracts` 目录树查找；改 apps 中的目录或文件时同步查看同级 `apps` 清单。

**不要凭记忆写契约 ID 或字段名**——必须打开文件确认；字段语义见 `contracts/_meta/<type>.yaml`。

---

## 2. 判断变更类型

| 类型 | 例子 | 附加动作 |
|---|---|---|
| 新增 | 新端点、新表、新页面 | 新建契约文件 + 登记 `index.yaml` |
| 扩展 | 加可选字段、加枚举值 | 检查是否破坏兼容 |
| 修改语义 | 字段含义变、状态转换变 | **按破坏性变更处理**，走 3.5 演进规则 |
| 删除 | 删端点、删字段 | 先标 `deprecated`，窗口结束再删 |

四问必须回答：

1. 是否破坏兼容？
2. 是否需要新 API 版本（`/v2`）？
3. 是否需要数据迁移？
4. 影响面有哪些？

兼容性红线（评审项；当前 `contract-compat` 只覆盖枚举，错误码/权限点仍需 review）：

- 错误码只增不改：语义变化时新建错误，不复用旧错误码或旧数字 code。
- 权限点只增不改；删除或改语义必须走弃用流程，不复用旧权限码。

影响面（生成器落地后）：

```bash
```

---

## 3. 改契约

按组定位文件：

| 要改什么 | 改哪里 |
|---|---|
| 接口形状 | `contracts/biz/protocols/http/<module>.yaml` |
| 路径版本 / 认证 / 鉴权 | `contracts/biz/routes.yaml`：client → version → 业务路径 → method；业务路径去掉 client 段且不带前导 /；auth=Bearer 时 protocol 的 request.headers 必须声明 Authorization，auth=None 不得声明 |
| 客户端包含哪些接口 | `contracts/plug/registry.yaml` 的 `clients.<client>.protocols.http` |
| 消息队列 | `contracts/biz/queues.yaml` 的 `queues[].consumers`；retry/max_concurrency/execution_timeout/lease_ttl 是消费者属性，队列级 `timeout` 是消息存活时长；capacity 可选且满时策略为 wait/drop |
| 定时任务 | `contracts/biz/crons.yaml`；系统自启动写在 `contracts/plug/inits.yaml` 的 backend 方法 |
| 启动编排 | `contracts/plug/inits.yaml`：backend 直接列 service/cron/rule 方法；frontend 是 client 名 → flow operation/rule 方法列表的 map；rule 为自由文本 |
| 跨模块调用 | `contracts/biz/services/<module>.yaml` |
| 表结构 / 表级物理事实 | `contracts/data/tables/<file>.yaml` + `contracts/data/storage.yaml` 的 `tables.<engine>.<database>.<id>` 普通条目（`table` / `id_generation` / `description` / `retention`，`id_generation` 必填、默认 `auto_increment`，取值来自 `id_generations`）；归档用 `archive_of` 条目（key 是归档表名，`archive_of` 后写 `description` + `promotable` 标明能否回迁，能回迁时必须写 `on_conflict`；不写 `table` 与 `id_generation`） |
| 查询 | `contracts/data/queries/<scope>.yaml` |
| 枚举 | `contracts/data/enums/<module>.yaml` |
| 实体 / 生命周期 / 消息队列 | `contracts/biz/{services,lifecycles}/**` + `contracts/biz/{queues,crons}.yaml` |
| 路由 / 页面 / 跨页流程 / 启动流程 / 规则 | `contracts/view/**` |
| 错误码 / 权限 / 配置 / 环境 | `contracts/plug/**` |

改的时候：

- 引用写 **ID**，不写文件路径
- 引用只写在结构化字段（如 `service` / `operation` / `protocol` / `query` / `tables` / `columns` / `source` / `target` / `lifecycles` / `queue`）
- `view/pages/**` 与 `view/flows/**` **禁止**引用 `data.tables` / `data.queries` / `data.storage`
- 新契约文件必须同步 `contracts/index.yaml`

### 3.1 新建骨架

新增表 / 枚举时，先用模板，避免漏字段：

```bash
make contract-new type=data.tables name=note module=notes summary="备注表"
make contract-new type=data.tables name=account_balance module=account summary="账户余额" column_type=decimal
make contract-new type=data.enums name=note_status module=notes
make contract-new type=view.pages name=note_list summary="备注列表页" preset=list
make contract-new type=biz.queues name=token_issued module=token summary="令牌签发"
make contract-new type=biz.routes name=routes summary="协议路由注册表"
make contract-new type=plug.inits name=inits summary="系统启动编排"
```

`column_type` 可选；指定后第一列使用该类型族（生成 `_types.basics.<name>`），并自动带出该族的 required/default 扩展字段（例如 `decimal` 带 `precision` / `scale`）。

生成后替换所有 `<...>` 占位符以及 `TODO`/`FIXME`（`contract-check` 对所有 stability 都检查）；**新表还必须同步在 `contracts/data/storage.yaml` 的 `tables.<engine>` 列表下登记条目**（普通条目必须写 `id_generation`，取值来自 `id_generations`，默认 `auto_increment`；`description` 由 `make gen-graph` 写为表 `summary`；归档条目手写 `description` 说明归档用途；`retention` 按需写在条目内；归档另写 `archive_of` 条目（key 是归档表名，不写 `table` 与 `id_generation`）并声明 `promotable`，不建表契约；`promotable:true` 的归档必须被某个查询的 `archive` 列表引用并写 `on_conflict`；查询侧 `archive` 是自动生成的归档 ID 字符串列表，由 `gen-graph` 按读取的归档源表写入，`age_by` 取自 storage 归档条目），否则 `contract-check` 会报 `[storage-registry]` / `[storage-id-generation]`；`table.entities` / `table.references` / `table.referenced_by` / `table.queries` / `model.includes` / `model.included_by` / `model.queries` / `query.used_by` / `queries[].archive` / `queries[].caches` / `queries[].index_ref[].columns` / `queries[].crud.tables[].archives/caches` / `queries[].crud.{create,delete,update,read}` / `queries[].crud.services` / `queries[].tables[].references`（仅 kind=delete）/ `queries[].tables[].redundancy`（仅 kind=update）/ `constraints[].used_by` / `validation[].used_by`（service step 级） 由 `make gen-graph` 维护，不要手改，由 checker 双向校验。约束/校验的消费方分别写在 query `constraints` 与 service step `validations`；没有消费方的约束/校验会在写回后报 `schema.generated-range`，必须补业务或删除。字段规范：`contracts/_meta/data.tables.yaml`；storage 条目：`contracts/_meta/data.storage.yaml`；类型族：`contracts/_meta/_types.yaml`；项目自定义类型：`contracts/data/types.yaml`。

新增查询时，一张物理表只能属于一个查询文件：`make contract-new type=data.queries` 会拒绝已归属其他文件的表；应在现有 `data.queries.<file>.yaml` 的 `queries` 列表中追加查询项，并同步补 service step 引用。

### 3.2 校验

```bash
make contract-check
```

校验结构、ID、字段顺序（以 `_meta/<type>.yaml` 的 `fields` / `item_fields` 为准）、`table.extends`、基类列、约束/索引命名与字段、`do_not` 具体性、`owner_module` / `owner_client` 写归属与 registry 索引双向校验、`table.entities` / `table.references` / `table.referenced_by` / `table.queries` / `model.includes` / `model.included_by` / `model.queries` / `query.used_by` / `service.used_by` / `constraints[].used_by` / `validation[].used_by` / `enums[].used_by` / 生命周期动作、`gates[].implemented_by` 对账（以上为生成物）；`gates[].values` 声明独立前置检查允许的条件值，不与动作源状态绑定，以及手写的 query `constraints` / service step `validations` 前向引用；`queries[].errors` 必须覆盖约束 `on_violation` 与 `index_ref` 所引用索引的 `on_violation`，数据层错误引用必须属于自身 `owner_module` 或 `plug.errors.base` / `plug.errors.system`；`columns[].references` / `columns[].redundancy` 按 `group` 分组并校验组内 `on_delete` / `source` 一致；关系字段 `source.join.from/to` 为等长列列表并覆盖同一 reference group，多对多 `through.from/to` 等长并按位置引用 join 列。不通过不要进入生成。

修改 `rules` 的 `implemented_by` 后，运行 `make gen-rule-ids` 更新 `rule_ids_gen.go`；`make contract-check` 会拒绝过期的生成文件。

service step 的 `lifecycles` 使用 lifecycle ID 字符串列表；非 read query 写入生命周期字段时，调用步骤必须声明所属生命周期的正确动作或门禁。`errors` 必须覆盖 query、子 service、lifecycle requires、validation `on_violation`、queue 全部消费者错误闭包、cron handler 错误闭包与 external protocol 的 `plug_error` 闭包，本步自身产生时写 `sources: [self]`，派生项写精确 `sources` 并由 `gen-graph` 自动补齐；`rules` 是 `list<string>`，只引用本文件顶层 `rules` 中当前 step 自身规则，不继承生命周期/子服务规则。lifecycle 只声明被 step 引用的 `gates`，`gates[].implemented_by` 由 `make gen-graph` 写回；gate 保留 `id`、`values` 与 `implemented_by`，是独立前置检查，可单独引用或与任意动作并存，`values` 不从动作推导；`states.values` 与 `subjects` 由 gen-graph 从枚举/实体字段生成并双向对账；`requires[].description` 为软约束描述，`requires[].subject` 是 `subjects[].id` 的引用列表。每个队列至少一个消费者；cron 的 `start_by` / `stop_by` 由 `make gen-graph` 从 plug.inits backend 方法与外部 kind=cron_start / kind=cron_stop step 的 `cron` 引用反推；`start_by` 至少一项；`stop_by` 可为空；启停步骤不得位于 handler service。

---

## 4. 生成

```bash
make gen
```

按需单独执行：

```bash
make gen-db        # data/tables/* → PostgreSQL schema.sql + migrations
make gen-graph     # 结构化依赖 → used_by；graph/lineage 按需生成
make gen-model     # data/entities + data/enums → Go/TS 模型
```

> **契约投影物不入库**：`contracts/` 只保留源；当前契约设计阶段不构建 OpenAPI 投影，`apps/build/contracts/` 仅承载 `env.example` 等构建产物。其他生成物（`apps/api/internal/generated/`、`apps/api/scripts/migrations/`、前端 `shared/generated/`）仍入库。**禁止手改任何生成物。**

---

## 5. 修编译错误（关键步骤）

生成后必然出现编译失败，这些失败就是"实现还没跟上契约"的清单：

| 报错 | 含义 | 正确做法 |
|---|---|---|
| `*Server` does not implement `StrictServerInterface` | 新端点没实现 | 在所属 `internal/handler/http/<client>/<domain>.go` 适配器补 HTTP 映射，并在 `internal/app/<client>` 注册；业务留在 `internal/service/<module>` |
| 字段未定义 / 类型不匹配 | 结构体与契约不符 | 改实现，不改生成物 |
| TS 类型缺失 | 前端未接新接口 | 用 `apps/web/packages/api-client` 的生成类型 |
| sqlc 参数类型不符 | 查询契约改了 | 改 `data/queries`，不要手改 `.sql` |

**不要通过改生成物来消除报错。**

---

## 6. 跑闸门

```bash
make contract-check          # 结构 / ID / 约束 / 索引 / used_by
make contract-compat        # enum append-only（默认对比 HEAD^1）
make gen-check              # 入库生成物是否同步
make test-api                # 路由集合比对 + 响应 schema 校验
make test-web                # Playwright 组件验收（Table / Dialog）；无 chromium 时加 PLAYWRIGHT_CHANNEL=chrome
```

任一失败都不允许提交。

> 锚点图/影响面（P2）尚未实现，当前不提供占位命令；`contract-compat` 覆盖枚举 id/value/code 的 append-only；OpenAPI 兼容对比在投影实现暂缓期间不执行；当前闸门是 `contract-check` 与 `gen-check`。

枚举改名的影响：

- 枚举 `id` 本身就是 PascalCase 的 Go/TS 类型名，枚举 `value` 同样是 PascalCase 的 wire 值、Go 常量后缀与 TS 对象键（`gen_model` 直接使用，不再做大小写转换），决定 Go 类型名、常量前缀（`<Type><Value>`）以及 `Parse<Type>` / `String` / `MarshalJSON` / `UnmarshalJSON` 方法名，同时决定 TS `export const` 与 `export type` 名。
- 改名不会改变 JSON wire 上的 value 字符串，但会破坏 `apps/api/internal/generated/model` 与 `apps/web/packages/api-client/src/generated/model.ts` 的消费者；前端编译/类型检查会暴露。
- `contract-compat` 拒绝无补偿的删除/改名；枚举 `id` / `value` 仅大小写或下划线差异视为同一标识符的命名迁移（例如 `pending` → `Pending`、`auth_status` → `AuthStatus`），不视为删除；其他情形下，如果旧枚举的全部 `value` + `code` 都原样保留在新增枚举中（允许拆分或改名），则该次删除按枚举拆分放行。拆分/改名仍会改变生成的 Go/TS 类型名并可能破坏代码消费者，必须同步更新生成物与所有消费者。

pre-commit 只对已暂存的枚举内容执行 append-only（基线 `HEAD`，不读工作区）；CI 默认用 PR merge commit 的第一父或 `GITHUB_BASE_REF` 的远端分支做基线；PR 事件拿不到远端 base 时直接失败并提示设置 `CONTRACT_BASELINE_REF`，只有非 PR 的初始提交/浅克隆才跳过。因此 CI 必须使用 `fetch-depth: 0`。

---

## 7. 数据变更的额外步骤

改了 `data/tables/*` 或 `data/queries/*` 时：

```bash
make gen-db
```

- 表结构先改 `data/tables`（需要时改 `data/storage`）契约，再由生成器产出迁移；不要手写迁移 SQL，也不要直接改数据库。
- 迁移文件名沿用 `<utc_timestamp>_<snake_case_name>.sql`；`contracts/data/migrations/` 只预留迁移策略契约，不放 SQL。
- 生成器无法表达时（如 `CREATE INDEX CONCURRENTLY`），允许人工调整并标：
  ```sql
  -- manual-adjust: CONCURRENTLY 无法在事务内执行
  ```
- 破坏性变更按“扩展 → 回填 → 切换读 → 收缩”推进：不要直接 `DROP COLUMN` / `RENAME COLUMN` / 原地改类型，也不要给已有数据的表直接加无默认值的 `NOT NULL`。
- 时间列、ID 类型与枚举存储等类型级软约束见 `_meta/data.tables.yaml` 的 `do_not`。

### 7.1 外部版本升级

升级外部版本后，在恢复一致性前先运行 `make versions-report` 查看漂移报告与需要同步的声明点；不要凭记忆猜哪些 manifest、镜像或部署文件需要更新。

---

## 8. 提交

PR 必须包含：

- [ ] 契约改动
- [ ] 生成物（`make gen` 产出）
- [ ] 实现改动
- [ ] 测试改动
- [ ] 影响面报告（手工列出；自动报告为 P2 未实现目标）
- [ ] 若新增约束：说明本次沉淀了哪条（见 `contracts/README.md` 的“入口”表：约束形态 → 唯一落点）

PR 描述模板已包含上述清单。

---

## 9. 完成定义（DoD）

- [ ] `make gen` 幂等（连续两次无 diff）
- [ ] `make gen-check` 通过
- [ ] `make contract-check` 通过
- [ ] 编译通过（Go + TS）
- [ ] 测试通过（含路由比对、响应 schema）
- [ ] 破坏性变更已升版本或走弃用流程
- [ ] 数据变更已通过迁移重放与目标态比对（自动校验为 P5 未实现目标）
- [ ] `index.yaml` 已同步（新增/删除契约文件时）
- [ ] 生成物未被手改

---

## 10. 常见错误

| 错误 | 后果 | 正确做法 |
|---|---|---|
| 先写代码后补契约 | 契约变成事后描述，必然漂移 | 先改契约 |
| 手改 `generated/` | 下次生成被覆盖，且 CI 失败 | 改契约后重新生成 |
| 手写 migrations | 与契约目标态不一致 | 改 `data/tables`，跑 `gen-db` |
| 在页面契约里写 `data.*` | 前端绕过 API 语义 | 引用 `service` / `operation` |
| 在注释里写契约 ID | 图校验无法检测，等于没写 | 写到 `service` / `operation` / `query` 等结构化字段 |
| 一个 PR 只改契约 | CI 长期红，闸门失效 | 同一 PR 闭环 |
| 删除契约文件不同步 index | 图校验报孤儿/悬空 | 同步 `index.yaml` |
| 用 mock 验证契约一致性 | mock 永远符合契约，测不出漂移 | 真实 handler + `httptest` |
| 凭字段名猜语义（如 `extends`） | 写成 PG `INHERITS` / 外键 / 组合 | 读 `_meta/<type>.yaml` 的 `description` / `rules` |

---

## 11. 相关

- 契约总说明：[`contracts/README.md`](../../contracts/README.md)
- 契约索引与关联：[`contracts/index.yaml`](../../contracts/index.yaml)
- 类型规范：[`contracts/_meta/`](../../contracts/_meta/)
- 一致性机制：[`docs/guides/architecture.md`](../../docs/guides/architecture.md) 附录 A
- 数据字段规范：`_meta/data.tables.yaml`；迁移步骤：本手册 §7
