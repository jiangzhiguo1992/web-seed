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

4. **copy-on-derive**
   派生后项目独立演化，模板不承诺上游同步，只提供 CHANGELOG 供人工拣选。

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
├── lefthook.yml                 [C] 提交/推送钩子（Lefthook 根目录约定）
├── .gitattributes .gitignore
│
├── contracts/                   [C] 契约层：唯一真相源
│   ├── README.md                #   契约规范：原则、ID、分层、拆分、工作流
│   ├── index.yaml               #   契约地图（AI 唯一入口，只放摘要）
│   ├── _meta/                   #   契约字段规范 + 类型默认值（data.tables / data.enums / _types / _widgets / _styles）
│   ├── project.yaml             #   项目元信息（derive 唯一输入）
│   ├── data/                    #   ① 数据：tables（真相源）/ entities / queries
│   ├── capabilities/            #   ② 能力层：methods / flows + protocols/http
│   ├── capabilities/               #   ③ 服务 / 规则 / 状态机 / 事件 / 协议
│   ├── features/                #   ④ 功能：routes / pages / flows
│   └── platform/                #   ⑤ 横切：环境/版本矩阵/错误/HTTP/质量/配置/架构
│
├── docs/                        [C] 文档层（面向 AI + 人）
│   ├── index.md                 #   唯一地图，AI 先读
│   ├── guides/architecture.md   #   架构设计与实施进度
│   ├── adr/                     [P] 决策记录（含否决方案）
│   ├── playbooks/               [P] 步骤化操作手册
│   └── reference/               [P] 命名、术语、依赖清单
│
├── apps/
│   ├── api/                     [C] Go 后端（单 module，多 cmd，多应用装配）
│   │   ├── cmd/adminapi/         #   管理端 API 入口
│   │   ├── internal/
│   │   │   ├── platform/        #   基础设施：config、httpserver（P3 扩 database/observability/security）
│   │   │   ├── modules/         [P] 业务模块：service + repo，不依赖 HTTP
│   │   │   ├── composition/adminapi/ #   应用装配 + handlers/[P] 契约适配器
│   │   │   └── generated/       [P] 生成物（openapi / db / capabilities / features / 常量）
│   │   ├── migrations/          [P]
│   │   ├── queries/             [P]
│   │   └── go.mod  .dockerignore
│   │
│   └── web/                     [C] 前端 workspace：.nvmrc / package.json / pnpm-workspace.yaml / pnpm-lock.yaml
│       ├── admin/               [C] 管理端前端（模板默认端）
│       │   ├── src/app/         [P] router / providers / layouts
│       │   ├── src/pages/       [P] 路由级视图
│       │   ├── src/features/    [P] 用户动作
│       │   ├── src/shared/      [P] ui / api / lib
│       │   └── vite.config.ts  tsconfig.json
│       └── packages/            [C] 前端共享包
│           ├── api-client/      [C] 契约生成的客户端（P2 填充）
│           ├── ui-kit/          [C] primitives（Button、cn、styles）
│           ├── design-system/   [C] _meta/_styles.yaml + _meta/_widgets.yaml → theme.css / design-system.json（make gen-styles）
│           ├── tsconfig/        [C] 共享 TS 配置
│           └── eslint-config/   [P] ESLint flat config（P7 接入）
│
├── deploys/                     [C] 部署资产：compose.yaml + api/web Dockerfile（构建上下文在 apps 内）
├── scripts/                     [C] derive / doctor / check-docs / gen-env / contract / cmd
└── .github/                     [C] CI（contract/api/web/e2e/docs/self）+ PR 模板
```

### 各层职责

| 层 | 职责 | 禁止 |
|---|---|---|
| `contracts/` | 唯一真相源 | 写实现细节、散文 |
| `docs/` | 解释为什么、怎么做 | 与契约冲突 |
| `apps/api/cmd` | 启动与关闭 | 业务逻辑 |
| `apps/api/internal/composition` | 选模块、挂路由、聚合 handler | 业务分支、直接访问 DB |
| `apps/api/internal/modules` | 业务能力 | 依赖 HTTP 契约、跨模块横向 import |
| `apps/api/internal/platform` | 基础设施 | 依赖业务 |
| `apps/web/*/src/app` | 应用装配 | 业务规则 |
| `apps/web/packages/ui-kit` | 无业务的基础组件 | 业务组件、请求 |

---

## 3. 技术栈

| 层 | 选型 | 状态 |
|---|---|---|
| 后端语言 | Go 1.27 | 已用 |
| HTTP | chi + net/http | 已用 |
| 契约生成 | 4 个生成器：graph / errors / db / openapi | 已用 |
| 接口生成 | oapi-codegen（`strict-server`）+ openapi-typescript | ⬜ P2 |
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
完整版本基线以 `contracts/platform/versions.yaml`（`platform.versions`）为准。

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
make build-web        # apps/web/admin/dist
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
| `make gen-openapi` / `gen-db` / `gen-graph` / `gen-client` | 分项生成（P2） |
| `make gen-styles` / `gen-styles-check` | 样式契约 → `theme.css` / `design-system.json` / 样式指南 / 预览；校验生成物 |
| `make contract-new type=data.tables name=note` | 从 `_meta` 生成契约骨架 |
| `make contract-check` | 校验契约结构、ID、约束/索引、`used_by`、`owner_module` 写归属、`persistence.queries`（data.tables / data.enums 试点） |
| `make check-index` | 校验 `index.yaml` 全类型登记及 renderer/targets ID 一致 |
| `make contract-graph` | 锚点图校验（P2） |
| `make contract-impact id=<id>` | 影响面分析（P2） |
| `make contract-compat` | 破坏性变更检测（P5） |
| `make db-verify` | 迁移与契约目标态比对（P5） |
| `make doctor` | 编译、格式、文档、生成物健康检查 |
| `make check-docs` | 校验文档关键路径与相对链接 |
| `make compose-up` / `down` | 本地 PostgreSQL + Redis（`deploys/compose.yaml`） |
| `make versions-report` | 打印全仓外部版本矩阵摘要；发现漂移时提示需同步的 `platform.versions` 条目 |
| `make deploy-check` | 校验 Dockerfile 构建上下文与 `deploys/compose.yaml` 配置 |
| `make deploy-build` | 实际构建 API / Web 镜像（需要 Docker daemon 与镜像仓库网络） |
| `make derive` | 派生新项目（读取 `contracts/project.yaml` 的 `derive` 区块） |
| `make derive-smoke` | 派生烟雾测试（临时目录派生后跑 `contract-check` + `gen-check-core`） |

---

## 6. 契约工作流

目标流程（P2 起生效）：

```
1. 读 contracts/index.yaml 定位相关契约（只看摘要）
2. 写/改前读 contracts/_meta/README.md + _meta/<type>.yaml
3. 新建契约：make contract-new ...（生成骨架，替换占位符）
4. 改契约（2-5 个文件）
5. make contract-check  # 结构 / ID / 约束 / 索引 / used_by
6. make gen             # 生成类型 / DDL / 常量 / 图
7. 修复编译错误（类型由契约生成）
8. 跑闸门：锚点图 / 路由比对 / 响应校验 / oasdiff
9. 同一个 PR 内提交：契约 + 生成物 + 实现 + 测试
```

硬规则：

- 契约是唯一真相源，**migrations / queries 由 `data/` 生成**，禁止手写
- 禁止先写实现后补契约
- 禁止手改 `generated/`
- 禁止绕过 `apps/web/packages/api-client` 直连 `fetch`
- 禁止在 `features` 契约里直接引用 `data.*`（页面必须走 capability）
- CI 必须 `make gen && git diff --exit-code` + `make contract-check` + `make contract-graph`

当前已可用的闸门见 `docs/guides/architecture.md` 附录 A。

---

## 7. 派生新项目

派生入口：

```bash
make derive project=<name> module=<go module> scope=<npm scope> [display=<展示名>] [dry_run=1]
```

1. 复制仓库，删除 `.git` 后重新 `git init`
2. 修改 `contracts/project.yaml` 的 `derive.go` / `derive.web` / `derive.replace` / `derive.delete_after_derive`——**唯一输入**
3. 先预览：`make derive ... dry_run=1`
4. 执行：`make derive ...`
   - 替换 `derive.go.module`、`derive.web.package_scope`、项目名与展示名
   - 追加执行 `derive.replace` 中的额外替换（`<your-module>` / `<your-scope>` / `<your-project>` 占位符会先解析）
   - 删除 `derive.delete_after_derive` 列出的模板文件
   - 写 `docs/DERIVED.md`，记录来源模板版本与派生参数
   - 安全边界：跳过 `.env` / `.env.local` / `.env.*.local`、符号链接、硬链接及超过 16 MiB 的文件，避免改写仓库外文件或无界占用内存
5. 删除示例契约与实现（未列入 `delete_after_derive`，按需手工清理）：`data/tables/{account,token,auth_pwd,auth_phone,auth_email,verification_body,verification_action}.yaml`、`data/entities/{account,token,auth_pwd,auth_phone,auth_email,verification_body,verification_action}.yaml`、`data/queries/{account,auth,token,verification}.yaml`、`capabilities/protocols/http/{account,auth}.yaml`、`capabilities/services/{account,auth,token,verification}.yaml`、`capabilities/lifecycles/{account,auth_contact,auth_pwd,token,verification}.yaml`、`capabilities/{topics,crons,dispatches}.yaml` 中的示例项、`features/{pages,flows}/account_*.yaml` 及对应代码
6. 执行 `make gen-env` 生成 `apps/build/contracts/env.example`（gitignored 参考模板），按需配置环境变量（`.env.local` 不会被自动加载，需显式注入）

---

## 8. 文档地图

| 文档 | 何时读 |
|---|---|
| [`docs/index.md`](docs/index.md) | AI 进入仓库的第一站 |
| [`docs/guides/architecture.md`](docs/guides/architecture.md) | 架构、契约体系、实施进度 |
| [`contracts/README.md`](contracts/README.md) | 改契约前 |
| [`contracts/data/README.md`](contracts/data/README.md) | 加表 / 写查询前 |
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

## 9. 明确不做

多租户 · Outbox · SSR/Nuxt · 微服务 · K8s manifests · CDN · 备份 · 告警平台 · 完整 i18n · 低代码 · GraphQL · gRPC · monorepo 编排工具（turbo/nx）。

---

## 10. 许可证

见 [`LICENSE`](LICENSE)。
