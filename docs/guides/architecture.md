# web-seed 架构设计与实施方案

> **版本** v3.5 · **状态** P0/P1 完成；契约层已重构为四组（biz 内含 services/lifecycles/queues/crons/protocols，flows 在 view）；P2 进行中 · **更新** 2026-12-18
> **已定决策**：目录形态 `1A`（`apps/api` + `apps/web`）· UI `2A`（Tailwind + shadcn-vue）· 能力档 `3C`（全家桶，默认关闭）
>
> 本文是模板种子工程自身的架构设计与实施计划，不是派生项目的业务文档。
> 变更本文需同步更新第 0 节的进度与第 9 节的决策记录。

---

## 0. 实施进度

### 0.1 图例

| 标记 | 含义 |
|---|---|
| `[ ]` | 未开始 |
| `[~]` | 进行中 |
| `[x]` | 已完成 |
| `[!]` | 阻塞（原因写在任务后） |

### 0.2 阶段总览

| 阶段 | 目标 | 出口条件 | 状态 |
|---|---|---|---|
| P0 | 技术验证（Spike） | 5 项假设全部有实测结论 | `[x]` 见 0.4 |
| P1 | 仓库骨架 | `make help`/`build`/`lint`/`doctor` 全通过 | `[x]` |
| P2 | 契约生成链 | `make gen` 幂等、CI diff 通过 | `[~]` 契约校验与 DDL 生成已落地；OpenAPI 投影暂缓；sqlc/TS 投影待 P4 |
| P3 | 后端地基 | plug 六件套可用 | `[ ]` |
| P4 | 最小纵切 | account 全链路跑通（DB→API→页面） | `[ ]` |
| P5 | 一致性闸门 | 七道闸门全部生效 | `[~]` 闸门 1–3 原型已验证 |
| P6 | 可选模块 | account/rbac/stats 可摘除地接入 | `[ ]` |
| P7 | 治理与文档 | doctor/ADR/playbooks 齐备 | `[ ]` |

### 0.3 任务清单

#### P0 技术验证（落盘前必须完成）

- [x] **S1** `oapi-codegen` + chi：**可行**，采用 `strict-server` + `OapiRequestValidator`
- [x] **S2** `sqlc` 动态过滤/排序：**可用但有边界**，动态 ORDER BY 只能 `CASE WHEN` 枚举且失去索引
- [x] **S3** `go-arch-lint`：**可行**，需每个业务模块独立 component
- [x] **S4** pnpm workspace + Vite：**可行**，pnpm 12 需 `allowBuilds`
- [x] **S5** Tailwind v4 + 契约变量：**可行**，共享包必须显式 `@source`

### 0.4 P0 实测结论（2026-11-11）

环境：Go 1.27.0 / Node 26.7.0 / pnpm 12.18.0 / chi v5.5.0

| 项 | 结论 | 关键证据与坑 |
|---|---|---|
| S1 | 可行 | `strict-server` 让响应类型由契约封闭；`NewStrictHandlerWithOptions` 可统一输出错误信封；**strict 只 decode 不校验**，必须额外挂 `OapiRequestValidatorWithOptions` |
| S2 | 可行有边界 | `sqlc.narg` 可用；PG 的 timestamptz/uuid 生成 `pgtype.*` 而不是 `database/sql.Null*` → repo 需适配层；动态 ORDER BY 只能用 `CASE WHEN` 枚举，且绕过索引 |
| S3 | 可行 | 必须**每个业务模块独立 component**，单一 `modules` 组件无法表达"模块间禁止"；`cmd` 需允许依赖 `plug`；违规报错带文件:行号 |
| S4 | 可行 | `workspace:*` + `vue-tsc` 跨包类型检查通过；**pnpm 12 配置键是 `allowBuilds`**（v11 起 `onlyBuiltDependencies` 已移除） |
| S5 | 可行有硬配置 | Tailwind v4 **不自动扫描 workspace 共享包**，每个 app 的 CSS 必须 `@source` 每个共享包；`@theme` 变量默认只输出被使用的；包名 `@import` 可解析 |

**闸门原型实测**

| 闸门 | 结果 | 细节 |
|---|---|---|
| 2 路由比对 | 通过 | `api.GetSwagger()` 直接拿内嵌 spec，无需读 YAML；`chi.Walk` 枚举；负向用例（加 `/v1/debug`）可见 |
| 3 响应校验 | 通过 | `additionalProperties: false` 下注入字段被拒；报错含 schema 与值 |
| 请求校验 | 通过 | `title:""` 被 400 拦截，错误可自定义为统一信封 |

**版本陷阱（必须锁定或写进 playbook）**

1. Vue 3.5 SFC 编译器无法解析 `defineProps<VariantProps<typeof button>>()`（cva 复杂类型），改用显式联合类型
2. pnpm 12 用 `allowBuilds: { esbuild: true }`

### 0.5 P1/P2 待验证假设

| # | 假设 | 风险 | 验证时机 |
|---|---|---|---|
| A3 | Tailwind `@source` 在被 `@import` 的包内 CSS 中仍生效 | 不生效则退回 app 内写相对路径 | P1 前端骨架 |
| A4 | `theme.css` 在 app 构建前已由 `make gen-styles` 生成 | 否则 app 构建拿不到 token 变量 | P1 |
| A5 | `golang:1.27-alpine` / `node:26-alpine` 镜像 tag 可用 | 镜像构建失败 | P3 真实 Docker |

> A3 / A4 已于 P1 实测通过：`apps/web/packages/ui-kit/styles.css` 的 `@source "./src"` 生效；`theme.css` 由 `make gen-styles` 生成后再构建 app。

#### P1 仓库骨架

- [x] 根文件：`Makefile` `scripts/hooks/*` `.gitattributes` `.gitignore`；前端 workspace 的 `.nvmrc` 与包管理文件在 `apps/web`
- [x] `docs/{index.md,adr/,playbooks/,guides/,reference/}`
- [x] `contracts/` 五组目录 + `index.yaml` + `README.md`
- [x] `apps/api` 骨架（project-layout：`cmd/admin`、`internal/{app/admin,handler,service,data,pkg,generated}`、`api/`、`assets/`、`configs/`、`init/`、`scripts/`、`test/`、`pkg/`、`tools/`、`third_party/`、`vendor/`、`sqlc.yaml`）
- [x] `apps/web` 骨架（FSD：`src/{app,pages,features,entities,shared}`、`public/`）
- [x] `apps/web/{admin,packages/{api-client,ui-kit,design-system,tsconfig,eslint-config}}`（一 client 一目录 + 共享包）
- [x] `deploys/compose.yaml`（profiles: core/data/mail/object/observability）
- [x] `scripts/{doctor,check-docs,gen-env}.sh` + `make help`
- [x] `Makefile` 预留 `gen` target（P2 实现），空跑时提示未配置

#### P2 契约生成链

- [ ] OpenAPI 投影与 Go/TS 接口类型生成（当前契约设计阶段暂缓，相关实现已移除）
- [x] `data/tables/*.yaml` → PostgreSQL `scripts/schema.sql` + `scripts/migrations/0001_baseline.sql`（增量 diff 仍 P5）
- [x] 数据契约重构：`tables/_base` 基类、`data/storage.yaml`、account/auth_* 拆分（契约已落盘）
- [x] 契约元规范：`_meta/<type>.yaml` 覆盖全部契约类型 + `make contract-new` + `make contract-check`（结构 / ID / 约束 / 索引 / 引用 / 数据流 / 类型级规则）
- [ ] `data/queries/*.yaml` → `scripts/tables/*.sql` → sqlc 代码
- [ ] `data/enums/<module>.yaml` → Go 常量 + TS union + entity 整数映射
- [ ] `plug/errors/*.yaml` + `plug/rbac.yaml` → 两端常量
- [x] `plug/configs.yaml` → `apps/build/contracts/env.example`（`make gen-env`，gitignored）+ Go 默认值投影 `config_gen.go`（`make gen-config`）
- [x] `_meta/_styles.yaml` → CSS variables / design-system.json / 样式指南 / 预览（`make gen-styles`）
- [ ] `biz/{lifecycles,queues,crons}` + `view/flows/**` → 生命周期常量 / 状态常量 + 断言 + 测试骨架
- [ ] `view/**` → 路由表 + 页面骨架 + 类型
- [ ] 结构化依赖 → 按需生成 graph；`lineage.md` → `docs/contracts/generated/lineage.md`（已生成 `plug.configs` 参数 `applies_to` 应用关系，其余契约族待补）
- [x] `make gen` 幂等：连续两次生成结果一致

#### P3 后端地基（`internal/pkg` 与 `pkg` 公共契约包）

- [ ] `config`：env 加载 + fail-fast + 测试断言 key 集合与 schema 一致
- [ ] `httpserver`：中间件链（request-id / recover / logging / CORS / 安全头 / 超时 / 体积限制 / 请求校验）
- [ ] `httpserver`：统一错误信封 + error-codes 映射
- [ ] `database`：`pgx` pool + `WithTx(ctx, fn)` + querier 注入
- [ ] `observability`：slog（字段契约）+ RED 指标 + OTel hook（默认 `exporter=none`）
- [ ] `security`：JWT 签发/校验（audience 区分）+ 密码哈希 + CORS 白名单
- [ ] 优雅关闭：信号 → 停收 → 等在途 → 关池
- [ ] `/healthz`（不查依赖）与 `/readyz`（查 DB）分离

#### P4 最小纵切（示例领域 account）

- [ ] 由 `data/tables/_base.yaml` + `account.yaml` 生成 schema 与迁移（含软删、乐观锁、部分唯一索引）
- [ ] 由 `data/queries/account.yaml` 生成 `.sql` 并跑 sqlc
- [ ] `internal/service/{account,auth,token,verification}`（按契约域拆包：service + lifecycle + 仓储接口）
- [ ] `internal/handler/http/admin/*.go`（admin client 的 HTTP adapter，service 不反过来依赖 transport）
- [ ] `internal/data/{account,auth,token,verification}`（PostgreSQL 仓储、通知与短信出站 adapter）
- [ ] `routes_test.go`：路由集合 == 契约集合 + 响应 schema 校验
- [ ] 由 `view/**` 生成路由与页面骨架，补齐四态

#### P5 一致性闸门（详见附录 A）

- [x] 闸门 0：锚点图校验（重复 ID / 悬空 / 越层 / 循环）——原型脚本已跑通
- [x] 闸门 1：`make gen && git diff --exit-code`（生成确定性已在 S1 验证）
- [x] 闸门 2：路由集合 == 契约集合（含负向用例）
- [x] 闸门 3：响应 schema 校验（含注入字段负向用例）
- [ ] 闸门 4：OpenAPI breaking change 检测（OpenAPI 投影暂缓）
- [ ] 闸门 5：前端 client 方法覆盖断言
- [ ] 闸门 6：禁止手改 `generated/`（文件头 + lint）
- [ ] 闸门 7：禁止绕过 client 直连（`no-restricted-imports`）

#### P6 可选模块与能力（默认非自动生成）

> 当前 registry 模块：`system / common / stats / account / notice`；`stats` / `notice` 已登记但实现为空。以下为尚未实现的路线图项（不代表新增 registry 模块）；`auth` 已并入 `account`，`audit` 已并入 `stats`，`notification` 已并入 `notice`。

- [ ] `rbac`：角色/权限点 + `usePermission()`
- [ ] `stats`：审计与统计（who/what/when/before/after）
- [ ] `notice`：站内信 + 邮件（默认不装）
- [ ] `upload`：S3 接口抽象 + 预签名（默认不装）
- [ ] `webhook`：收/发/签名/重试（默认不装）
- [ ] `user` 终端：资料与偏好（终端/应用，不是 registry 模块；模板默认不装，派生按需）

#### P7 治理与文档

- [ ] `scripts/doctor.sh`：生成物漂移、文档路径失效、孤儿模块、依赖漏洞
- [ ] `scripts/check-docs.sh`：文档内路径/链接有效性
- [ ] CI：api / web / e2e / docs / self 五路并行，目标 < 5 分钟
- [ ] ADR 六篇（见第 9 节）
- [ ] playbooks：`contract-change` `add-app` `add-endpoint` `add-table` `add-view` `rename-project`
- [ ] `AGENTS.md`（根 + `apps/api` + `apps/web`）

---

## 1. 定位与设计纲领

### 1.1 定位

通用脚手架 / 基础底座模板，**可复制派生**，用于快速新建 Web + API 项目。不是业务项目，是模板种子工程。

复制模板后项目独立演化，模板不承诺上游回灌，只提供 `CHANGELOG` 供人工拣选。

### 1.2 三条纲领

1. **可执行规约 > 散文文档**
   每条约束尽量落到机器可校验处：分层 → 架构 linter；API 形状 → 生成；表结构 → 契约生成 migrations；配置 → schema。

2. **可摘除设计（removable by construction）**
   可选能力在任何地方都不被引用，只通过一处显式注册表接入。删除 = 删目录 + 删一行注册。

3. **薄校验优先，生成器克制**
   能用测试/脚本比对的，不写代码生成器。生成器上限 **6 个**：db、biz、view、plug、graph 等（OpenAPI 投影暂缓）。超过则维护成本压过收益。

### 1.3 四防目标

| 目标 | 典型失效 | 机制 |
|---|---|---|
| 保真 | AI 凭记忆实现，与契约不符 | 类型由契约生成，不符合即编译失败 |
| 防漂移 | 文档/生成物/实现三者不一致 | 生成物 diff + 文档路径校验 + 路由比对 |
| 防幻想 | 编造字段/函数/已实现功能 | 禁止手改 `generated/`、playbook 强制查证现状、依赖准入 |
| 防扩散 | 顺手重构、越界改文件 | 范围条款 + 一任务一 playbook + PR 改动清单 |

**硬规则**：任何 AI 会话要做的任务，必须存在对应 playbook；没有就先写 playbook 再动手。

---

## 2. 契约体系

> 契约判定、分组导览、总体建议与全局禁止事项见 [`contracts/README.md`](../../contracts/README.md)；字段与机器规则见 `_meta/<type>.yaml`。本节只保留设计意图与生成链。

### 2.1 为什么是一等公民

契约解决的不是"文档没人看"，而是**改动成本不对称**：改契约要生成、修编译、同步前端；改实现只要加几行。没有约束时，AI 永远选便宜的路。契约 + 生成 + 闸门的作用，是给"绕过契约"加税。

每类契约必须具备三件事：**有校验、有 playbook、有删除路径**，缺一即会腐烂。

### 2.2 四组结构

| 组 | 职责 | 真相源 |
|---|---|---|
| `data/` | 物理表（含 `_base` 基类）、逻辑实体、查询、存储约束、冗余关系、逻辑外键、迁移规则（不感知业务） | `data/tables/*.yaml`（migrations 由此生成）+ `data/storage.yaml` |
| `biz/` | 能力层：`services` 服务、`lifecycles` 状态机、`queues/crons` 消息与周期任务、`protocols` 协议绑定 | `biz/**` |
| `view/` | 功能定义：路由、页面（info/ui/datas/actions）、流程（operations/rules/steps） | `view/**` |
| `plug/` | 横切：环境、版本、错误、枚举、HTTP 约定、配置、设计、观测、埋点、安全 | `plug/**` |

`index.yaml` 是按 contracts 目录树组织的契约索引与关键关联（id、模板、生成命令、测试），并在 `apps` 中逐项登记 `apps/` 下全部目录和文件及其契约/生成关系；`apps/build/contracts/` 是契约投影物（gitignored）。详见 [`contracts/README.md`](../../contracts/README.md)。

### 2.3 生成链

```
data/tables/*.yaml ──> gen-db ──> PostgreSQL schema.sql + migrations/*.sql


plug/errors/*.yaml + plug/protocol/http/response.yaml#codes + plug/i18n/*.yaml ──> gen-errors ──> Go catalog / Web map / docs/contracts/generated/errors.md

biz/services/*.yaml ──> (P2) Go interface / usecase / handler
biz/queues.yaml ──> (P2) 队列常量 / payload 类型 / worker 注册表
data/queries/*.yaml ──> (P2) queries/*.sql ──> sqlc
biz/{lifecycles,queues,crons} + view/flows/** ──> (P2) 生命周期 / 流程 / 常量 / 测试骨架；invariant.assert 与 policy.decision.when 已由 rulesdsl 执行
view/routes.yaml + view/pages/*.yaml ──> (P2) 前端路由/页面骨架（暂不生成 apps 代码）
view/flows/*.yaml invariant.assert 与 policy.decision.when ──> rulesdsl（checker 解析 + 测试执行）
view/** ──> (P2) 业务 operation / 页面元素 / 类型 / 校验函数
plug/** ──> (P2) 配置校验 / 常量 / CSS 变量

结构化依赖 ──> 按需 graph + docs/contracts/generated/lineage.md
```

当前契约设计阶段不构建 OpenAPI 投影；`apps/build/contracts/` 仅承载 `env.example` 等构建产物，gitignored，不入库；入库生成物由 `make gen-check` 做 diff 校验。

### 2.4 锚点机制

- ID 规范：`<group>.<type>.<scope>.<name>[.<item>]`
- 跨文件引用写 ID，不写路径
- **唯一顺序**：`view → biz → data`（单向链，无反向）
- **锚点只在上游写**：`view --biz--> biz`，`biz --implemented_by--> biz`，
  `biz --persists_via--> data`
- **biz 内部按业务主体组织**：`services` 的 steps 引用 `view.flows` / `biz.lifecycles` / `biz.queues`；`implemented_by` / `emitted_by` 是反向锚点，不重复声明
- 图校验禁止任何 `biz.*` → `business.*`（business 层已移除）；`services → lifecycles/rules/queues` 是允许的同组边
- 影响面：手工检索（P2 目标）

**引用必须写在结构化字段里**（`ref` / `refs` / `biz` / `use` / `emits` / `page` / `route` / `x-*`）。
写在注释或 `description` 里的 ID 不参与校验——那不是引用，只是文字。
这条规则决定了图校验能否真正生效。

---

## 3. 目录结构

`[C]` core · `[O]` optional · `[E]` example

2026-12-25 起目录按 **四类 kind**（`infra` / `contract` / `generated` / `free`）与契约域重新设计；每项的 kind、contracts、gen/test、skeleton 以 `contracts/index.yaml` 的 `apps` 树为准，本图只表达结构：

```
web-seed/
├── AGENTS.md  README.md  Makefile  .gitattributes  .gitignore
├── scripts/hooks/{pre-commit,pre-push}     # 仓库跟踪 hooks；scripts/install-hooks.sh 设置 core.hooksPath
├── contracts/                              # 唯一真相源
│   ├── index.yaml                          # 契约树 + apps 全量清单（kind/contracts/gen/test/skeleton）
│   ├── _meta/                              # 字段规范 + 类型级 do_not + index 节点 schema
│   ├── data/ biz/ view/ plug/              # 契约实例
├── docs/                                   # why / playbooks / ADR / 生成的人读视图
├── apps/
│   ├── api/                                # 单 Go module，模块化单体
│   │   ├── cmd/admin/main.go
│   │   ├── internal/app/admin/             # composition root
│   │   ├── internal/handler/http/admin/    # HTTP 入站 adapter（每 biz.protocols.http.<domain> 一文件）
│   │   ├── internal/queue/                 # 队列入站消费者（与 handler/cron 同级）
│   │   ├── internal/cron/                  # 周期任务触发 adapter（与 handler/queue 同级）
│   │   ├── internal/service/<domain>/      # account/auth/token/verification/dictionary/unit/attachment/audit
│   │   ├── internal/data/<domain>/         # 同域出站 adapter；sqlc/ 为生成物落点
│   │   ├── pkg/model/model_gen.go          # generated：公共读模型
│   │   ├── internal/pkg/                    # 私有共享技术设施：config/httpserver/database/cache/storage/queue/...
│   │   ├── internal/pkg/config/config_gen.go           # generated
│   │   ├── pkg/errcode/errors_gen.go                    # generated
│   │   ├── scripts/{schema.sql,migrations/,queries/}  # data 源/生成物落点
│   │   ├── init/systemd/admin.service.example          # plug.inits 约束的宿主机模板
│   │   └── api/ assets/ configs/ test/ tools/ third_party/  # project-layout 适用子集
│   ├── web/
│   │   ├── admin/                     [C] 模板默认端
│   │   │   ├── public/                # Vite 原样静态资源
│   │   │   ├── e2e/  playwright.config.ts
│   │   │   └── src/                   # Feature-Sliced Design（app → pages → features → entities → shared）
│   │   │       ├── app/               # App 层：App.vue、main.ts、styles、layouts、providers、router
│   │   │       ├── pages/<page>/      # Pages 层：每页一个 slice（ui/ + index.ts 公共 API）
│   │   │       ├── features/<domain>/ # Features 层：api/ model/ ui/ + index.ts 公共 API
│   │   │       ├── entities/<entity>/# Entities 层：model/types、session、topics
│   │   │       └── shared/            # Shared 层：api、ui、lib、locales、generated
│   │   └── packages/{api-client,ui-kit,design-system,tsconfig,eslint-config}
│   └── build/                              # README 跟踪；contracts/artifacts/cache/reports 为忽略输出区
├── deploys/                                # compose.yaml + api/web Dockerfile
├── scripts/                                # doctor / check-docs / check-deploys / gen-env / pre-commit / install-hooks / contract / cmd
└── .github/                                # CI + PR 模板
```

设计边界：

- **infra**：与具体契约无关的技术设施（`cmd`、`internal/app`、`internal/pkg`、项目文档/预留目录、构建配置）。可被业务层依赖，不能反向依赖业务。
- **contract**：受契约约束的骨架/实现，AI 填充；路径与公开骨架由脚本锁定。Go/TS/Vue 文件声明 `skeleton` 摘要；只锁 package / 导出声明签名 / contract-id 锚点，函数体与内部 helper 可自由实现。
- **generated**：完全由契约生成（`model_gen.go`、`config_gen.go`、`errors_gen.go`、`schema.sql`、迁移、前端 model/errors/theme/widgets 等），`make gen-check` 校验字节级一致，禁止手改。
- **free**：`ignore=git/all` 的本地/构建产物（vendor、coverage、dist、node_modules）；不展开逐项、不得声明 contracts。

**契约 ↔ apps 双向对账**：每个 `contracts` 叶必须被至少一个真实存在、非忽略且 kind=contract|generated 的 apps 节点直接引用；模板的 `apps` 字段（从原 `impl` 更名而来）必须精确等于反向引用该模板的 apps 路径集合；`app_props.extension` 已删除，kind + contracts 承载全部约束维度。每个模板只能指向 kind=contract|generated 的真实 apps 路径。

## 4. 多应用架构

### 4.1 依赖方向与职责

```
cmd/<app>/main.go              只做启动：解析配置 → 构造 → 运行 → 关闭
internal/app/<client>/         composition root：构造依赖、注册已实现 adapter、生命周期
internal/handler/http/<client>/ HTTP 入站 adapter：每个 biz.protocols.http.* 契约一个文件
internal/queue/                队列入站消费者：每个 biz.queues consumer 一个文件（与 handler 同级）
internal/cron/                 周期任务触发 adapter：每个 biz.crons 任务一个文件（与 handler 同级）
internal/service/<domain>/     业务层：契约域 = 包名；service、lifecycle、规则与仓储接口
internal/data/<domain>/        出站 adapter：PostgreSQL 仓储、通知、短信；通用存储在 internal/pkg/storage
pkg/model/                    generated：契约生成的公共读模型
internal/pkg/                  私有共享技术设施；不得 import 业务层
```

### 4.2 硬边界

1. `cmd/*` 只 import `internal/app/<client>` 等启动所需包，不直接访问 service 实现、仓储或数据库
2. 分层依赖只能是 `app → handler|queue|cron → service → data`；`internal/pkg` 可被各层使用但不能反向 import 业务层；跨域协作走显式 service 接口或由 `internal/app/<client>` 编排
3. `internal/app/<app>` 只允许“选择 + 组装 + 配置 + 注册路由”，出现业务分支即违规
4. `apps/web/<client>/src` 内 FSD 只允许上层 import 下层（`app → pages → features → entities → shared`），同层 slice 禁止互引，所有跨 slice 引用必须经过目标 slice 的 `index.ts` 公共 API；共享包走 `apps/web/packages/*`，client 间不得互相 import
5. 业务 service 不接收 `net/http` 的请求对象；HTTP adapter 位于 `internal/handler/http/<client>/<domain>.go`，只做请求到 service 的映射；sqlc 产物在 `internal/data/sqlc`，只由 `internal/data` 仓储实现引用

### 4.3 装配方式

- 模块构造全显式手写，禁止 `init()` 自注册
- 禁止 wire / fx（此规模属过度）
- HTTP adapter 位于 `internal/handler/http/<client>/`（如 `admin/account.go`），仅依赖 `internal/service` 接口与 `internal/pkg` 传输设施
- 加一个 client = 契约 + `internal/app/<newclient>/` 装配 + `internal/handler/http/<newclient>/` + `cmd/<newclient>/`，既有 `internal/service` 与 `internal/data` 复用

### 4.4 每客户端一组契约

业务契约按模块拆分，与 API 应用解耦；客户端在 `plug.registry.clients` 声明自己包含哪些 HTTP 契约：

```yaml
# contracts/plug/registry.yaml（clients 段）
clients:
  admin:
    name: "管理端"
    protocols:
      http: [biz.protocols.http.auth, biz.protocols.http.account]
```

`clients.<client>.protocols.http` 是 HTTP 契约归属的唯一清单（`client-inventory` 双向对账）；当前契约设计阶段不生成 OpenAPI 投影。
新增客户端 = 在 `plug.registry` 登记 client 与 `protocols.http` + 新的 `internal/app/<client>` 装配 + `internal/handler/http/<client>/` + `cmd/<client>/`，既有 service/data 与模块契约零改动。

### 4.5 多应用待决问题

| 问题 | 影响 | 倾向 |
|---|---|---|
| 未来新增 user 端时登录态是否共享 | JWT issuer/audience 策略 | 默认不共享（各 app 独立签发） |
| 新增端是否与 admin 共库 | 迁移归属、只读账号 | 默认共库，模块自治表 |
| SPA 的 SEO 取舍 | 是否留 Nuxt 迁移路径 | 默认 SPA，ADR 记录代价 |

---

## 5. 后端设计

### 5.1 技术默认值

| 关注点 | 默认 | 备选 | 理由 |
|---|---|---|---|
| HTTP | `chi` + `oapi-codegen strict-server` | stdlib / gin | 响应类型由契约封闭；strict 只 decode，校验由 `OapiRequestValidator` 补齐 |
| 数据 | `pgx` + `sqlc` | GORM | 编译期类型安全，SQL 可见 |
| 迁移 | `goose` | atlas | 纯 SQL、可 embed、只前进 |
| 契约生成 | `oapi-codegen` | swaggo | design-first 防漂移 |
| 日志 | `slog` | zap | 标准库 |
| 追踪 | OTel SDK（`exporter=none`） | — | 能力预留，不默认外发 |

### 5.1.1 契约生成模式（已实测）

- `strict-server` 为默认：`StrictServerInterface` 返回 `XxxResponseObject`，响应形状由契约封闭，返回未声明类型会在运行时被拒
- 请求校验单独挂 `OapiRequestValidatorWithOptions`（strict 只 decode，不校验 `minLength`/`format`）
- 错误统一走 `StrictHTTPServerOptions` 的两个 handler，输出 `{code, message, data}` 信封
- 入库生成物由 CI `make gen-check` 校验同步；当前契约设计阶段不构建 OpenAPI 投影
- HTTP adapter 落在 `internal/handler/http/<client>/<domain>.go`（如 `admin/account.go`），只依赖 `internal/service` 接口，不直接查库；多 client 的 spec 差异由 `internal/app/<client>` 选择性注册 adapter 解决

### 5.2 错误处理

- HTTP 层统一信封：成功 `{code: 0, msg: "ok", data: <resource>}`，错误 `{code: <biz_code>, msg, data: null}`；HTTP status 保留 4xx/5xx
- `code` 取 `plug.protocol.http.response.errors` 的整数 `code`；成功码固定 0
- HTTP writer 只接受错误 code；wire 错误直接取 `status/biz_code/message`，backend 错误按协议转换表（`wire_mappings`）输出为 wire 并记录后端 code + cause；frontend 错误为前端自产生、不进入 HTTP 协议；表约束产生的 `INFRA_DB_CONSTRAINT_VIOLATED` 由平台映射到 `COMMON_INTERNAL`
- 认证使用 JWT：access/refresh 都通过响应体下发，客户端用 `Authorization: Bearer` 携带 access token；服务端不保存认证状态；token 表只存 JWT 哈希用于吊销/轮换/审计
- 浏览器 JWT 存储：access JWT 只放内存；refresh JWT 放 `localStorage["web-seed.auth.refresh"]`（明确取舍，靠 CSP 降低 XSS）；登出时清空两者
- 移动端 JWT 存储：refresh JWT 放 Keychain/Keystore；access JWT 只放内存
- 不返回的 error 必须记录（含栈 + 上下文）

### 5.3 事务边界

- `database.WithTx(ctx, fn)`，repo 从 ctx 取 querier
- 禁止把 `*sql.Tx` 当参数层层传递
- 事务只在 service 层开启，handler 不开事务

### 5.4 数据层实现约定

契约层规则（基类五列、枚举映射、唯一性、引擎分组、表达式索引）以 `contracts/_meta/data.*.yaml` 与 `contracts/data/{tables,entities}/_base.yaml` 为准；模块职责与放置判据见 [`contracts/README.md`](../../contracts/README.md) 的 data 分组。本节只列实现侧约定：

- 业务表可选 `version` 做乐观锁；不是基类字段
- 软删默认过滤（`deleted_at IS NULL`），必须在 repo 层统一，禁止每处手写
- 迁移只前进；零停机三步：加可空列 → 回填 → 加约束
- 存储拓扑：`data.storage.tables.<engine>.<database>.<table>` 增加 database 层（当前 `postgres.webseed`）；`data.storage.objects.<engine>.<bucket>.<object>` 增加 bucket 层（当前 `huawei_obs.webseed.attachment` 与 `huawei_obs.webseed-staging.attachment`），对象契约 ID 同时作为 key 前缀，不再有独立 `key_prefix` 字段。`objects` 的 `table` 绑定 `data.tables.attachment`，所有对象类别共用固定元数据列映射（`object_key`/`original_name`/`content_type`/`size_bytes`/`sha256`/`visibility`），并声明必填 `max_bytes`、`allowed_types` 与可选 `url_ttl_min`（分钟，省略不设上限）、`obj_expire_days`（省略不设过期限制），以及 `storage_class`、`encryption` 通用策略；SHA-256 摘要与分片上传策略由实现固定；对象字节由客户端预签名直传，数据库不存 URL 与字节
- 出站外部协议统一放在 `contracts/biz/protocols/external/`（`biz.protocols.external`，原 `internal` 目录已改名），用于登记外部微服务 RPC 与三方云服务 API 的传输、鉴权、字段、错误码与对接限制，由 service step 的 `kind: protocol` 引用；它不进入 `biz.routes`。当前 `biz.protocols.external.huawei_sms` 定义华为云短信发送协议（`POST /sms/batchSendSms/v1`、X-WSSE 鉴权、PasswordDigest 签名、表单请求字段与结果码）。service step 的 `kind: protocol` 引用 operation 时，输入/输出按 wire name 的 snake_case 归一与 operation request/response 字段一一校验，required 请求字段必须覆盖；`biz.services.verification.send` 的 `send_sms` 步骤已按此契约调用华为云短信发送验证码

### 5.5 请求治理

| 项 | 约定 |
|---|---|
| 请求 ID / 追踪 ID | 服务端收到请求时分别生成 requestId 与 traceId（32 位小写十六进制），贯穿 context 与结构化日志；出站 HTTP 用 `traceparent` 传播 traceId；忽略客户端 `X-Request-Id` / `traceparent`，不进入响应头与 CORS，不回传客户端 |
| 超时 | server read/write、handler context、外部调用三层各有默认值 |
| 体积 | 请求体上限可配，超限返回 413 |
| 幂等 | 由 API 内部按业务语义决定，不使用客户端幂等键 |
| 健康 | `/healthz` 不查依赖；`/readyz` 查 DB |
| 关闭 | 信号 → 停收 → 等在途 → 关池 |
| 版本 | URL major `/v1`；弃用用 `Deprecation` / `Sunset` header |

---

## 6. 前端设计

### 6.1 FSD 分层（app → pages → features → entities → shared）

```
src/
├── app/            FSD App 层：App.vue/main.ts、router、layouts、providers、styles
├── pages/<page>/   FSD Pages 层：每页一个 slice（ui/ + index.ts 公共 API）
├── features/<域>/  FSD Features 层：api/ + model/ + ui/ + index.ts；承载 view.flows.*
├── entities/<实体>/ FSD Entities 层：model/types、session、业务事件
└── shared/         FSD Shared 层：api、ui、lib、locales、generated
```

引入 [Feature-Sliced Design](https://feature-sliced.design/docs/get-started/overview) 作为 Web 侧唯一方法论：上层只能 import 下层；同层 slice 禁止互引；跨 slice 只能通过目标 slice 的 `index.ts` 公共 API；`app` 与 `shared` 直接分 segment，其余层先 slice 后 segment。当前不预建 `widgets` 层（还没有跨页面复合块），按 FSD 规则不造空层。

### 6.2 约定

- 类型只能来自 `apps/web/packages/api-client`，禁止手写 API 类型
- 页面只能通过 `biz` 引用接口，禁止直接写 URL，更禁止引用 `data.*`
- 禁止绕过 client 直连 `fetch`
- 遵守 FSD 单向依赖：`app → pages → features → entities → shared`；禁止同层 slice 互引；`shared/api` 不 import entities（token provider 由 `app/providers` 注入）
- 时间统一 UTC 传输、本地展示；金额整数分 + 币种
- 四态（loading/empty/error/forbidden）使用共享组件，禁止各页自造
- 路由表当前在 `app/router/routes.ts` 显式映射 `contracts/view/routes.yaml`（生成器未接入）；禁止出现未登记的页面/容器路由
- 运行时配置由 `public/config.js` 注入，前端启动时 zod 校验 → 同一镜像多环境
- 主题走 CSS 变量，暗色模式为 token 的第二组值
- **Tailwind v4 不自动扫描 workspace 共享包**：由 `apps/web/packages/ui-kit` 自备 `styles.css`（内含 `@source "./src"`），app 只 `@import "@webseed/ui-kit/styles.css"`，避免路径耦合；`@theme` 变量默认只输出被使用的

### 6.3 埋点

| 层 | 载体 | 默认 |
|---|---|---|

| 后端指标 | `contracts/plug/monitoring/`（占位，暂未实现） | — |
| 审计 | `stats` 模块（含审计） | 开启 |

规则：事件名 `<domain>.<past_tense>`；属性 snake_case；`pii: true` 字段生成时剔除；未登记事件编译失败。

---

## 7. 工程治理

### 7.1 工具链

| 项 | 选择 | 说明 |
|---|---|---|
| 任务入口 | `Makefile` | 唯一入口，`make help` 自文档 |
| 钩子 | 原生 git hooks（scripts/hooks + core.hooksPath） | 无外部依赖，commit 必然执行 |
| Go lint | `golangci-lint` | |
| 前端 lint | ESLint + Prettier | 待接入；不保留无消费者的 eslint-config 包 |
| 架构校验 | `go-arch-lint` / `dependency-cruiser` | |
| 契约兼容 | enum append-only（`contract_compat`） | 当前不做 OpenAPI breaking 对比 |
| 测试 | testify / Vitest / Playwright | |
| 前端包管理 | pnpm 12 workspace | `allowBuilds` 显式放行 esbuild 等构建脚本 |

### 7.2 CI

五路并行，目标 < 5 分钟：

```
contract: gen-diff → contract-check → contract-compat
api:      lint → arch-lint → test → build → schema-verify
web:      lint → typecheck → test → build → client-coverage
e2e:      compose up → playwright
deploys:  deploy-check（Dockerfile 上下文静态检查 + compose config）→ deploy-build（手动/发布前，需 daemon + registry）
docs:     check-docs
self:     doctor（模板自身健康）
```

### 7.3 模板治理

- `scripts/doctor.sh`：生成物漂移、文档路径失效、孤儿模块、依赖漏洞
- 模板自带 `template-selftest.yml`，防止模板本身腐烂

### 7.4 版本锁定

`contracts/plug/versions.yaml`（`plug.versions`）是全仓外部版本唯一真相源，按外部依赖的消费方式分为六类：`toolchains`（语言运行时/包管理器 go/node/pnpm，与 go.mod 的 go 指令、`.nvmrc`、package.json engines/packageManager 双向对账）、`tools`（宿主/容器化工具最低版本：docker 24.0、docker_compose 2.20.0、nginx 1.27；`scripts/check-deploys.sh` 通过 `versions-report -check-tools` 校验未声明 `dockers` 的本机 CLI，声明 `dockers` 的容器化工具不要求本机安装）、`services`（自建或可部署的外部运行时引擎语义版本 `postgres 17`、`redis 8`，与 `data.storage.supported_tables` / `supported_caches` 双向对账，且与 dockers 镜像 tag 的主版本一致）、`third_parties`（托管第三方服务集成，与 `services` 分离：`huawei_sms` 华为云短信发送、`sentry` 错误与性能监控、`huawei_obs` 华为云对象存储 OBS（与 `data.storage.supported_objects` 双向对账））、`specs`（契约输出规范版本，当前 openapi 3.1.0，唯一来源为本契约；OpenAPI 投影实现暂缓）与 `libraries`（只约束 `apps/` 下的依赖版本，按 manifest 前两段目录分组为 `apps.api` / `apps.web` 等，组内写 `id`/`description`/`source`/`version`/`manifests`/`forbidden`，与 apps go.mod require、apps package.json 非 workspace 依赖逐条对账，跨组共享依赖在各组分别登记；`scripts/cmd` 等非 apps 清单不在矩阵内）。顶层 `images` 已移除：容器镜像通过 `toolchains`/`tools`/`services`/`third_parties` 条目的可选 `dockers` 映射（镜像标识 → tag，可多个，不使用时省略）登记；Dockerfile FROM、compose 与 CI 的 `image:` 必须与 `dockers` 双向对账（含 `golang`/distroless、`node`、`nginx`、`postgres:17-alpine`、`redis:8-alpine`）。
`ecosystem` 由 manifest 文件名推导不再声明。条目标识为 `id`、用途 `description` 不超过 20 字符；不登记项目自有版本（HTTP API vN、契约 schema_version）、锁文件负责的传递依赖、尚未选定供应商的托管端点（如 OTLP）以及未在仓库声明的宿主工具。
条目保持单行 flow mapping 展示，`description`、`source` 与 `forbidden[].reason` 使用双引号，`manifests` 列表项无引号，其余普通值无引号（仅 YAML 语法必需时保留双引号，例如 `toolchains[node].version` 的 `"26"`、`services[].version` 的 `"17"`、`third_parties[].version` 的 `"7"`、`tools[].version` 的 `"24.0"`）。
`contract-check` 将矩阵与 `go.mod`、`apps/web/.nvmrc`、`apps/web/package.json`、Dockerfile 的 FROM、`deploys/compose.yaml`、`.github/workflows` 的 `image:` 声明、`data.storage` 的引擎集合双向对账；`third_parties` 的每个 manifest 必须存在且提到集成 id，`data.storage.supported_objects` 必须在 `third_parties` 中有同 id 登记，托管第三方集成不得同时登记进 `services`；未登记或版本漂移直接失败。`go.sum` / `pnpm-lock.yaml` 仍负责精确传递依赖锁定。
版本矩阵属平台契约（`plug/versions.yaml`）。
`apps/` 目录与文件清单在 `contracts/index.yaml` 的 `apps` 中逐项登记：目录用 `$props`，文件用直接属性，二者都声明 `desc`/`kind`/`ignore`/`contracts`/`gen`/`test`；`kind` 区分 `infra`（项目基建目录和文件）、`contract`（契约约束和派生的目录或文件，必须声明 `contracts` 与 `gen`）、`free`（无约束的自由目录或文件）；`ignore` 取 `none`/`git`/`ai`/`all`，`git`/`all` 条目可不存在且目录不展开子项。`make contract-check` 校验清单与真实 `apps/` 双向一致、契约 ID/生成命令/测试文件引用有效。

升级提示：升级 Go/Node/pnpm、依赖、镜像、服务引擎、第三方服务集成或 Docker 工具最低版本后运行 `make versions-report`；它打印矩阵摘要（工具链/工具/镜像/服务引擎/第三方服务/契约规范/各分组依赖数），并对漂移给出 `source`/`version`/manifest 与必填字段提示（`versions-*` 规则同样出现在 `make contract-check` 输出）。`scripts/hooks/pre-commit` 调用 `scripts/pre-commit.sh`，按暂存路径触发 `contract-check`、`quality-check`、`lint-tools` 与文档检查；完整 `gen-check` 放在 `scripts/hooks/pre-push`，全量工具测试由 CI tools job 与 `make test-tools` 执行。

部署校验：`make deploy-check` 运行 `deploy_check` 静态解析 Dockerfile 的构建上下文与 `COPY` 源路径，通过 `versions_report -check-tools` 校验未声明 `dockers` 的本机工具（Docker / Docker Compose）版本不低于 `plug.versions.tools[].version`，声明 `dockers` 的容器化工具（nginx）仅做镜像登记对账，并执行 `docker compose --profile core -f deploys/compose.yaml config -q`；CI `deploys` job 执行这一步。`make deploy-build`（`scripts/check-deploys.sh --build`）额外执行真实 `docker build`，需要 Docker daemon 与镜像仓库网络，作为手动/发布前验证。

---

## 8. 明确不做

多租户 · Outbox · SSR/Nuxt · 微服务 · K8s manifests · CDN · 备份 · 告警平台 · 完整 i18n · 低代码 · turbo/nx · GraphQL · gRPC · 分库分表 · 多主 · 跨地域。

**"完整"的定义**：不是功能全量，而是所有横切面都有明确归属——做 / 不做 / 留口，没有"没人管"的地带。

---

## 9. 决策记录（ADR 索引，待补）

| 编号 | 决策 |
|---|---|
| 0001 | 采用 ADR 记录架构决策（含 Rejected alternatives） |
| 0002 | **契约层为唯一真相源**：migrations / queries / 类型 / 路由均由契约生成 |
| 0003 | 四组契约模型：`data / biz / view / plug`（biz 内含 services/lifecycles/queues/crons/protocols） |
| 0004 | 锚点机制：全局 ID + 结构化引用 + 分层约束 + 图校验 |
| 0005 | 模块化单体 + 多应用装配层 + 每应用契约组合 |
| 0006 | 复制后独立演化，不承诺上游同步 |
| 0007 | 薄校验优先，生成器上限 6 个 |
| 0008 | SPA 而非 SSR（记录 SEO 代价） |
| 0009 | 模板默认 admin 端；user 端派生时按需新增 |
| 0010 | 生命周期按状态机建模：一个契约 = 一组共享同枚举的 `{entity, field}`；`states` 对象声明 values/initial/final；每个 state 必须可达，跨维度前提用 `requires: [{lifecycle, states}]`；create/destroy 锚到 service 并投影 events |

---

## 10. Skills 与 AI 能力沉淀

### 10.1 定位：skills 不保证一致性

一致性由编译、测试、CI 闸门保证；skills 只能降低 AI 走错路的概率。
不要写"提醒 AI 改契约"的 skill 当作机制——提醒不可靠，闸门才可靠。

### 10.2 跨工具原则：正文工具无关，适配层可生成

团队里 agent 不统一（OpenCode / Claude Code / Cursor / Codex / Gemini），各工具的 skill 路径不同。
解决办法不是选一个工具，而是分层：

| 层 | 位置 | 工具无关 | 作用 |
|---|---|---|---|
| 硬规则 | 根 `AGENTS.md` | 是（事实标准） | 不可协商的约束 |
| 流程正文 | `docs/playbooks/*.md` | 是 | 步骤、验证、完成定义 |
| 适配层 | 使用方本地（不随模板入库）：`<tool>/skills/` | 否 | 每个 10–20 行的薄入口 |
| 生成器 | `scripts/sync-agents.sh` | 是 | 从 playbook frontmatter 生成适配层（P7 实现） |

判断标准：**`AGENTS.md` 是底线，skills 是增强。** 即使成员不用任何 skill，靠 AGENTS.md + playbooks 也能完整工作。

### 10.3 单一源格式

playbook 顶部带 frontmatter：

```yaml
---
name: add-endpoint
description: 新增 API 端点的完整流程
targets: [opencode, claude, cursor]
---
```

`make agents` 生成各工具入口，内容只有四段：触发条件 → 必读 playbook 路径 → 必跑命令 → 完成定义。

生成物示例：

```markdown
<!-- <tool>/skills/add-endpoint/SKILL.md（生成物，禁止手改） -->
---
name: add-endpoint
description: 新增 API 端点的完整流程
---
1. 读 docs/playbooks/add-endpoint.md
2. 按其中步骤执行
3. 跑 make verify
```

### 10.4 三条纪律

1. **不用 symlink**：Windows checkout 需要开发者模式，跨团队必踩坑；用生成 + CI diff
2. **CI 校验生成物无 diff**：与契约生成同一套思路
3. **不承诺全工具支持**：只维护团队实际在用的 2–3 个，其余靠 `AGENTS.md` 兜底

### 10.5 建议的 skill 清单

| skill | 触发场景 | 随派生保留 |
|---|---|---|
| `contract-change` | 改 HTTP 契约 / 错误码 / 权限点 | 是 |
| `add-endpoint` | 新增 API 端点 | 是 |
| `add-table` | 新增表 / 迁移 | 是 |
| `add-app` | 新增 api / web 应用 | 是 |
| `verify` | 提交前跑全套闸门 | 是 |
| `template-doctor` | 模板自身健康检查 | 否，派生即卸 |

复制模板时删除 `template-*`，其余保留。

### 10.6 反模式

- 用 skill 复制一份契约内容 → 必然漂移
- 用 skill 代替 CI 检查
- **把正文写在工具适配目录里** → 换工具即失效
- 为每个 CRUD 端点写一个 skill → 爆炸

## 附录 A：契约与实现的一致性机制

> 当前处于契约设计阶段，OpenAPI 投影及依赖它的探测实现已暂缓；本附录中与 OpenAPI 相关的闸门和示例仅作为后续规划记录。

> 目标：解决两类漂移——①契约改了实现没改；②实现改了契约没改。

### A.1 核心原则：单向生成 + 双向校验

**不要双向生成。** 两份真相源必然漂移。正确结构是：

```
契约 ──生成──> 类型/桩/客户端        （契约 → 实现，编译期约束）
实现 ──探测──> 与契约比对，不符即失败 （实现 → 契约，测试期发现）
```

生成解决"实现不知道契约变了"，探测解决"契约不知道实现变了"。

### A.2 八道闸门

| # | 闸门 | 检测的漂移 | 时机 | 成本 | 强度 |
|---|---|---|---|---|---|
| 0 | **锚点图校验**（P2 未实现） | 悬空引用、越层引用、重复 ID、孤儿契约 | CI | 低 | 100% |
| 1 | `make gen && git diff --exit-code` | 契约改了，生成物没更新 | CI | 极低 | 100% |
| 2 | **路由集合 == 契约集合**（Go 测试枚举 chi 路由树，与 OpenAPI `paths` 求对称差） | 新增/删除端点两边不同步 | 单测 | 低 | 100% |
| 3 | **响应 schema 校验**（`openapi3filter` 挂测试中间件，实际响应必须过契约） | 多返回字段、类型变、必填缺失 | 单测 | 中 | 高 |
| 4 | OpenAPI 兼容对比（暂缓） | 破坏性变更未走版本/弃用流程 | CI | 极低 | 100% |
| 5 | **前端 client 覆盖断言**（契约 operation ↔ client 方法一一对应） | 前端漏接新端点 | 单测 | 低 | 100% |
| 6 | 禁止手改 `generated/`（文件头 + lint + 重新生成 diff） | AI 直接改生成物而非改契约 | CI | 低 | 100% |
| 7 | 禁止绕过 client 直连（`no-restricted-imports` 禁 `fetch`/`axios`） | 前端自造请求，逃逸类型检查 | 编译 | 低 | 100% |

> `make contract-check`（结构 / ID / 约束 / 索引 / 引用 / 数据流 / 类型级规则）是闸门 0 的前置校验，已接入 pre-commit 与 CI；锚点图校验（P2）尚未实现，当前不提供占位命令。
> `apps ↔ contracts` 双向对账由 `index-apps-tree` 与 `index-contract-coverage` 在 `make contract-check` 中执行：前者查索引/文件/引用悬空，后者查契约反向无实现落点；它只证明落点存在，不等同于路由集合或业务语义校验（见 ADR 0069）。

**闸门 2 是性价比最高的一道**：一个测试函数即可覆盖"新增端点没写契约"和"契约加了端点没实现"两个方向。实现要点：

```
遍历 OpenAPI paths → {(method, path)}
遍历 chi 路由树 → {(method, path)}
对称差非空 → t.Fatal
```

**实测实现要点（已验证）**

- `api.GetSwagger()` 返回内嵌 spec，闸门直接用它，不读 YAML
- OpenAPI 侧用 `swagger.Paths.Map()` 取 `method + path`；实现侧用 `chi.Walk`
- 响应校验用 `routers/legacy.NewRouter(swagger).FindRoute(req)` + `openapi3filter.ValidateResponse`
- 负向用例必须进 CI：故意加未登记路由、故意返回注入字段，断言闸门变红

**闸门 3 依赖契约纪律**：响应 schema 必须 `additionalProperties: false`，否则多字段检测不到。

**不要用契约生成的 mock 做一致性测试**：mock 永远符合契约，测试永远通过，真实 handler 可能早已违背。
闸门 3 必须挂**真实 handler** + `httptest`；MSW mock 只用于开发期解耦，e2e 必须打真实后端。

### A.3 检测矩阵

| 漂移形态 | 谁会失败 |
|---|---|
| 契约加字段，实现没加 | 闸门 1（生成物）、编译（Go 结构体缺字段仅在使用时）、闸门 3 |
| 契约加端点，实现没加 | 闸门 1、**编译**（`ServerInterface` 未实现）、闸门 2 |
| 实现加端点，契约没加 | 闸门 2 |
| 实现多返回字段 | 闸门 3（需 `additionalProperties:false`） |
| 实现读契约外 query 参数 | 请求校验中间件 + arch-lint（禁止直接读 `r.URL.Query()`） |
| 前端用未定义字段 | **TS 编译失败**（类型来自契约） |
| 前端自己 fetch | 闸门 7 |
| 契约破坏兼容 | 闸门 4 |
| 改了 `generated/` 手写补丁 | 闸门 6 + 闸门 1 |
| 契约引用悬空或越层 | 闸门 0（图校验） |

### A.4 非 API 契约的一致性

| 契约 | 机制 |
|---|---|
| env schema | Go/TS 各写一个测试：代码注册的 key 集合 == schema key 集合 |
| 错误码 | 生成常量 + lint 禁止裸字符串错误码 |
| 权限点 | 生成常量 + lint 禁止裸字符串 |
| design styles | `_meta/_styles.yaml` 生成 CSS 变量与组件类；checker 校验 token/引用/主题/配方/覆盖率/对比度；`make lint-web-styles` 禁止实现层裸色值与任意 Tailwind 值 |
| 埋点事件 | 生成 TS 类型，未登记事件编译失败 |
| 页面契约 | widget 必须来自注册表；page/ui 五槽位、字段 bind、顶层 sources、actions.steps 控制流；四态缺一即校验失败 |
| 架构分层 | linter 本身 |
| 数据库 | 迁移由 `data/tables` 生成；空库重放后 dump 必须等于契约目标态 |
| 锚点关系 | 图校验：ID 唯一、引用可解析、分层合法、无孤儿 |

### A.5 流程约束（针对 AI）

技术闸门之外，必须有行为约束，写进根 `AGENTS.md`：

1. **改行为前先改契约**，禁止"先写代码后补契约"
2. **禁止手改 `generated/` 与 `migrations/`**，只允许 `make gen` 重建
3. **禁止在 handler 里直接读 `r.URL.Query()` / `r.Header.Get()`**，只能用生成的参数结构体
4. **禁止在页面契约里引用 `data.*`**，必须走 biz
5. **禁止凭记忆写契约 ID 或字段**，必须读 `index.yaml` 与目标文件
6. **新增依赖必须说明**"标准库/现有依赖为何不够"，记入 `docs/reference/dependencies.md`
7. **任何契约改动必须走 `contract-change` playbook**：改契约 → gen → 修编译 → 图校验 → 影响面报告
8. **PR 必须列出改动文件清单**，超出任务范围需说明

### A.6 落地优先级

先做三件，覆盖约 80% 漂移：

1. `make gen` + CI diff（1 小时）
2. 锚点图校验（半天）
3. 路由集合比对（半天）
4. 响应 schema 校验（半天）

再加：OpenAPI 兼容对比（暂缓）、前端覆盖断言（2 小时）、两道 lint（各 1 小时）。

### A.7 已知盲区（诚实边界）

自动闸门无法覆盖：

- **语义漂移**：字段类型没变但含义变了（如 `status` 从"订单状态"变成"支付状态"）
- **契约本身的错误**：契约写错了，生成和校验都会一致地错
- **时序与并发**：契约不描述事务边界、竞态
- **性能退化**：响应变慢但形状不变
- **业务逻辑错误**：符合契约但算错了

这些只能靠单测、集成测试、review 和 ADR 约束。**不要指望闸门替代测试。**

### A.8 一句话总结

> 契约决定"能编译什么"，闸门决定"能合入什么"，流程决定"AI 会先做什么"。
> 三者缺一，一致性就只是口号。
