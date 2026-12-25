# web-seed

通用 Web + API 脚手架 / 基础底座模板。**可复制派生**，用于快速新建项目；它不是业务项目，是模板种子工程。

后端 Go · 前端 Vue 3 · 单仓库多应用 · 契约优先。

> 当前进度：**P0 技术验证、P1 仓库骨架、契约层五组重构已完成**；P2 契约工具链（`_meta` + `contract-check`）试点完成，生成器进行中。
> 完整设计与实施清单见 [`docs/guides/architecture.md`](docs/guides/architecture.md)，AI 入口见 [`docs/index.md`](docs/index.md)。

---

## 1. 设计原则

1. **契约是一等公民**
   API、数据库、配置、错误码、权限点、基础样式值、语义颜色与品牌配色都有唯一真相源，代码从契约生成；实现必须通过探测证明自己符合契约。

2. **可执行规约 > 散文文档**
   分层规则交给架构 linter，API 形状交给 OpenAPI，表结构交给契约生成 migrations。文档只解释"为什么"。

3. **可摘除设计**
   可选模块在任何地方都不被引用，只通过一处显式注册表接入。删除 = 删目录 + 删一行注册。

### 四防机制

| 目标 | 机制 |
|---|---|
| 保真 | 类型由契约生成，不符合即编译失败 |
| 防漂移 | 生成物 diff + 路由集合比对 + 响应 schema 校验 |
| 防幻想 | 禁止手改 `generated/`、playbook 强制查证、依赖准入 |
| 防扩散 | 范围条款 + 一任务一 playbook + PR 改动清单 |

---

## 2. 目录总览

`[C]` 已落地 · `[P]` 规划中 · `[O]` 可选（派生时可删）

```
web-seed/
├── AGENTS.md                    [C] AI 宪法：优先级链、硬约束
├── README.md                    [C] 本文件
├── Makefile                     [C] 唯一任务入口，make help 自文档
├── scripts/hooks/               [C] 仓库跟踪 git hooks（pre-commit / pre-push）；scripts/install-hooks.sh 安装
├── .gitattributes .gitignore
│
├── contracts/                   [C] 契约层：唯一真相源
│   ├── README.md                #   契约规范：原则、ID、分层、拆分、工作流
│   ├── index.yaml               #   契约索引：contracts 树 + apps 全量清单（kind/contracts/gen/test/skeleton）
│   ├── _meta/                   #   契约字段规范 + 类型级 do_not + index 节点 schema
│   ├── data/                    #   ① 数据：tables / entities / queries / enums / storage / types
│   ├── biz/                     #   ② 能力：services / lifecycles / queues / crons / protocols / routes
│   ├── view/                    #   ③ 功能：flows / pages / popups / iframes / routes / topics / widgets
│   └── plug/                    #   ④ 横切：registries / versions / errors / i18n / HTTP / config / rbac
│
├── docs/                        [C] 文档层（面向 AI + 人）
│   ├── index.md                 #   唯一地图，AI 先读
│   ├── guides/architecture.md   #   架构设计与实施进度
│   ├── adr/                     #   决策记录（含否决方案）
│   ├── playbooks/               #   步骤化操作手册
│   └── reference/               #   命名、术语、依赖清单
│
├── apps/
│   ├── api/                     [C] Go 后端模块化单体（单 module）
│   │   ├── cmd/admin/           #   admin client 入口：只做启动、信号与退出
│   │   ├── internal/app/admin/  #   composition root：显式装配，不写业务
│   │   ├── internal/handler/http/admin/  # 入站 HTTP adapter（按 biz.protocols.http.<domain> 一文件）
│   │   ├── internal/queue/      #   入站队列消费者：与 handler、cron 同级
│   │   ├── internal/cron/       #   周期任务触发 adapter：与 handler、queue 同级
│   │   ├── internal/service/    #   业务层：account/auth/token/verification/dictionary/unit/attachment/audit（按契约域，不再有 identity/catalog 聚合）
│   │   ├── internal/data/       #   出站适配：按同一契约域放 PostgreSQL/通知/短信；sqlc/ 为生成物落点
│   │   ├── pkg/                 #   公共契约包（外部可导入）：model（generated 读模型）/ errcode（generated 错误目录）/ apperr
│   │   ├── internal/pkg/        #   私有共享技术设施（project-layout /internal/pkg）：config/httpserver/database/cache/storage/queue/scheduler/...
│   │   ├── internal/pkg/config/config_gen.go     # generated
│   │   ├── pkg/errcode/errors_gen.go             # generated
│   │   ├── api/ assets/ configs/ init/ test/ tools/ third_party/  # project-layout 适用子集（README/示例/模板）
│   │   ├── init/systemd/admin.service.example  # 宿主机进程托管模板，关联 plug.inits
│   │   ├── scripts/             #   schema.sql / migrations/ / queries/（数据库操作资产；sqlc.yaml 指向这里）
│   │   ├── vendor/              #   go mod vendor 忽略产物（free）
│   │   └── sqlc.yaml go.mod go.sum .dockerignore
│   │
│   └── web/                     [C] 前端 workspace：.nvmrc / package.json / pnpm-workspace.yaml / pnpm-lock.yaml
│       ├── admin/               [C] 管理端前端（模板默认端）
│       │   ├── public/          #   Vite 原样静态资源（favicon/robots）
│       │   ├── src/             #   Feature-Sliced Design：app → pages → features → entities → shared
│       │   ├── src/app/         #   FSD App：App.vue、main.ts、styles、layouts、providers、router
│       │   ├── src/pages/       #   FSD Pages：每页一个 slice（ui/ + index.ts 公共 API）
│       │   ├── src/features/    #   FSD Features：每域一个 slice（api/model/ui + index.ts）
│       │   ├── src/entities/    #   FSD Entities：session/account/dictionary/attachment/unit
│       │   ├── src/shared/      #   FSD Shared：api / ui / lib / locales / generated
│       │   └── vite.config.ts  tsconfig.json
│       └── packages/            [C] 前端共享包
│           ├── api-client/      [C] 生成模型、错误类型、ApiTransport 与 endpoints 边界
│           ├── ui-kit/          [C] primitives（Button、cn、styles）
│           ├── design-system/   [C] _meta/_styles.yaml + _meta/_widgets.yaml → theme.css / design-system.json（make gen-styles）
│           ├── tsconfig/        [C] 共享 TS 配置
│           └── eslint-config/   [P] ESLint flat config（P7 接入）
│
├── apps/build/                 [C] 唯一 README 跟踪；contracts/artifacts/cache/reports 为忽略的输出分区
├── deploys/                     [C] 部署资产：compose.yaml + api/web Dockerfile（构建上下文在 apps 内）
├── scripts/                     [C] hooks / doctor / check-docs / check-deploys / gen-env / pre-commit / install-hooks / contract / cmd
└── .github/                     [C] CI（contract/api/web/docs/tools）+ PR 模板
```

### 各层职责

| 层 | 职责 | 禁止 |
|---|---|---|
| `contracts/` | 唯一真相源 | 写实现细节、散文 |
| `docs/` | 解释为什么、怎么做 | 与契约冲突 |
| `apps/api/cmd` | 启动与关闭 | 业务逻辑 |
| `apps/api/internal/app/admin` | project-layout `/internal/app/<client>`：composition root，构造依赖、注册已实现路由、生命周期 | 业务分支、直接查询业务表 |
| `apps/api/internal/handler` + `queue` + `cron` | 入站适配器：HTTP `http/<client>/<domain>.go`、队列消费者、周期触发；三者同级 | 业务规则、直接查询数据库 |
| `apps/api/internal/service` | 业务层：按契约域 `<domain>/{service,lifecycle,...}.go` 与仓储接口 | import handler/app/data 具体实现；自造 identity/catalog 聚合 |
| `apps/api/internal/data` | 出站适配：同一契约域 `postgres.go`、notifier、sms；通用对象存储统一在 `platform/storage` | 反向定义业务规则；把通用 storage 当某业务专属 |
| `apps/api/internal/pkg` | 私有共享技术设施（project-layout `/internal/pkg`）：config/httpserver/database/cache/storage/queue/... | 依赖 service/data/app |
| `apps/api/pkg` | 公共契约包（project-layout `/pkg`）：`model`、`errcode`、`apperr`；只依赖标准库与契约生成物 | 放数据库/HTTP/队列等运行时适配器或 import `internal/*` |
| `apps/api/scripts` | project-layout `/scripts` 操作脚本目录；本应用集中放数据库资产（schema/migrations/queries） | 把 SQL/迁移散落到 app 根或业务层 |
| `apps/api/{api,init,tools,third_party,assets}` | project-layout 的协议定义、宿主 init 模板、支撑工具、第三方辅助、仓库资产；当前以 README/示例占位 | 把运行时前端资源/普通 Go 依赖错放进去 |
| `apps/api/vendor` | `go mod vendor` 生成的应用依赖副本（gitignore，不入索引逐文件） | 手改依赖或提交模块代理时代的依赖副本 |
| `apps/web/admin/src/app` | FSD App 层：应用壳、路由、布局、全局样式与启动编排 | 业务规则、页面实现 |
| `apps/web/admin/src/pages` | FSD Pages 层：每页一个 slice，组合 features/entities/shared | 同层跨 slice import、直接 fetch |
| `apps/web/admin/src/features` | FSD Features 层：用户操作、API 边界与局部 UI | 同层跨 slice import、访问更高层、直接访问 `data.*` |
| `apps/web/admin/src/entities` | FSD Entities 层：业务实体类型、模型与实体事件 | 同层跨 slice import、访问 features/pages/app |
| `apps/web/admin/src/shared` | FSD Shared 层：API 传输、通用 UI、lib、locales、生成物 | import 任何业务层（app/pages/features/entities） |
| `apps/web/packages/ui-kit` | 无业务的基础组件 | 业务组件、请求 |

---

## 3. 技术栈

| 层 | 选型 | 状态 |
|---|---|---|
| 后端语言 | Go 1.27 | 已用 |
| HTTP | chi + net/http | 已用 |
| 契约生成 | graph / errors / db / model / config / env 等生成器（OpenAPI 投影暂缓） | 已用 |
| 数据访问 | pgx + sqlc | ⬜ P2 |
| 迁移 | goose | ✅ 0001_baseline / 增量 P5 |
| 日志 | slog（JSON） | 已用 |
| 前端 | Vue 3.5 + Vite 7 + TypeScript 5.9 | 已用 |
| 样式 | Tailwind v4（CSS-first） | 已用 |
| 组件 | shadcn-vue（primitives 落在 `apps/web/packages/ui-kit`） | P3 |
| 状态与数据 | Pinia + TanStack Query | P3 |
| 包管理 | pnpm 12 workspace | 已用 |
| 测试 | Go testing / Vitest / Playwright | P4/P7 |

---

## 4. 快速开始

前置：Go 1.27+、Node 26+、pnpm 12+、Docker 24.0+ 与 Docker Compose 2.20+（仅本地依赖需要）；
完整版本基线以 `contracts/plug/versions.yaml`（`plug.versions`）为准。

```bash
pnpm -C apps/web install   # 只在前端 workspace 安装依赖；Node 版本见 apps/web/.nvmrc；根目录不得出现 node_modules
make build            # 构建 Go + 前端（样式产物由 make gen-styles 生成）
make lint             # go vet + gofmt + vue-tsc
make doctor           # 仓库健康检查
```

启动：

```bash
make compose-up       # 启动 PostgreSQL + Redis（可选）
make api-dev          # API: http://localhost:8080
make web-dev          # Web: http://localhost:5173
```

验证 API：

```bash
curl -i http://localhost:8080/healthz   # 200，不查依赖
curl -i http://localhost:8080/readyz    # 200，P3 起查 DB
```

构建产物：

```bash
make build-api        # apps/api 编译
make build-web        # apps/web/dist
```

---

## 5. 常用命令

| 命令 | 说明 |
|---|---|
| `make help` | 列出全部目标 |
| `make build` | 构建 Go + 前端 |
| `make lint` | 静态检查（Go + 前端类型 + 样式扫描） |
| `make test` | 运行测试（Go + 契约工具） |
| `make test-web` | Playwright 组件验收（Table / Dialog；默认需 chromium，或设 `PLAYWRIGHT_CHANNEL=chrome`） |
| `make lint-web-styles` | 禁止 Vue/TS/CSS 中的裸色值与任意 Tailwind 值 |
| `make gen` | 重新生成全部契约产物 |
| `make gen-db` / `gen-graph` | 分项生成（P2） |
| `make gen-skeleton` / `gen-skeleton-check` | 从契约生成 service/query/queue/cron 占位骨架，并写入/校验 kind=contract 代码文件的 skeleton 摘要（修改公开骨架必须显式执行） |
| `make gen-styles` / `gen-styles-check` | 样式契约 → `apps/web/packages/design-system/theme.css` / `design-system.json` / 样式指南 / 预览；校验生成物 |
| `make contract-new type=data.tables name=note` | 从 `_meta` 生成契约骨架 |
| `make contract-check` | 校验契约结构、ID、约束/索引、`used_by`、`owner_module` 写归属，`apps` 四类 kind 与契约/模板 apps 双向对账、代码骨架摘要（无落点、悬空引用或骨架被改即失败） |
| `make quality-check` | 校验质量策略：覆盖率范围与必测文件（读取 `scripts/quality/quality.yaml`） |
| `make coverage-api` | API 覆盖率门槛（读取 `scripts/quality/quality.yaml`） |
| `make contract-compat` | 破坏性变更检测（P5） |
| `make doctor` | 编译、格式、文档、生成物健康检查 |
| `make hooks-install` | 设置 `core.hooksPath=scripts/hooks`，让每次 `git commit` 必然经过契约/目录对账 |
| `make check-docs` | 校验文档关键路径与相对链接 |
| `make compose-up` / `down` | 本地 PostgreSQL + Redis（`deploys/compose.yaml`） |
| `make versions-report` | 打印全仓外部版本矩阵摘要；发现漂移时提示需同步的 `plug.versions` 条目 |
| `make deploy-check` | 校验 Dockerfile 构建上下文与 `deploys/compose.yaml` 配置 |
| `make deploy-build` | 实际构建 API / Web 镜像（需要 Docker daemon 与镜像仓库网络） |

---

## 6. 契约工作流

目标流程（P2 起生效）：

```
1. 读 contracts/index.yaml 定位相关契约（只看摘要）
2. 写/改前读 contracts/README.md + _meta/<type>.yaml
3. 新建契约：make contract-new ...（生成骨架，替换占位符）
4. 改契约（2-5 个文件）
5. make contract-check  # 结构 / ID / 约束 / 索引 / used_by
6. make gen             # 生成类型 / DDL / 常量 / 图
7. 修复编译错误（类型由契约生成）
8. 跑闸门：锚点图 / 路由比对 / 响应校验
9. 同一个 PR 内提交：契约 + 生成物 + 实现 + 测试
```

硬规则：

- 契约是唯一真相源，**migrations / queries 由 `data/` 生成**，禁止手写
- 禁止先写实现后补契约
- 禁止手改 `generated/`
- 禁止绕过 `apps/web/packages/api-client` 直连 `fetch`
- 禁止在 `view` 契约里直接引用 `data.*`（页面必须走 biz）
- CI 必须 `make gen && git diff --exit-code` + `make gen-check` + 全量工具测试

当前已可用的闸门见 `docs/guides/architecture.md` 附录 A。

---

## 7. 文档地图

| 文档 | 何时读 |
|---|---|
| [`docs/index.md`](docs/index.md) | AI 进入仓库的第一站 |
| [`docs/guides/architecture.md`](docs/guides/architecture.md) | 架构、契约体系、实施进度 |
| [`contracts/README.md`](contracts/README.md) | 契约总说明：分组导览、总体建议与禁止事项（改契约前） |
| [`contracts/index.yaml`](contracts/index.yaml) | 契约索引与关键关联：contracts 树、apps 全量清单、契约 ID、模板/生成/测试 |
| [`docs/playbooks/contract-change.md`](docs/playbooks/contract-change.md) | 改任何契约前（**已就绪**） |
| `docs/playbooks/` 其余 | 新增端点 / 表 / 应用 / 页面（P7） |
| `docs/adr/` | 想改架构前（P7） |

文档与契约的分工：

| 维度 | `contracts/` | `docs/` |
|---|---|---|
| 内容 | schema、配置、规则常量 | why、流程、决策、术语 |
| 读者 | 工具链 + 人 | 人 + AI |
| 是否真相源 | 是 | 否，只引用 |

文档冲突时的优先级：

```
局部 AGENTS.md > 根 AGENTS.md > playbooks > ADR > guides
```

---

## 8. 明确不做

多租户 · Outbox · SSR/Nuxt · 微服务 · K8s manifests · CDN · 备份 · 告警平台 · 完整 i18n · 低代码 · GraphQL · gRPC · monorepo 编排工具（turbo/nx）。

---

## 9. 许可证

见 [`LICENSE`](LICENSE)。
