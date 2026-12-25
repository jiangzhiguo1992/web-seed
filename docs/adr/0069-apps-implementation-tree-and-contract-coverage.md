# 0069 apps 按 project-layout 与 FSD 规划，契约与实现双向对账

- 状态：Accepted（2026-12-25 已实施）
- 日期：2026-12-25
- 关联：`apps/api/README.md`、`apps/api/internal/**`、`apps/api/scripts/**`、`apps/web/admin/src/**`、`contracts/index.yaml`、`contracts/_meta/index.yaml`、`scripts/cmd/internal/check/index_apps.go`、`scripts/cmd/internal/check/index_test.go`

## 背景

前几版目录的问题：

1. 最初只列现有文件，111/114 个契约叶无实现落点；账号 handler 直接拿 `sql.DB` 拼响应，路由 `/v1/account/admin` 还与契约 `/admin/v1/account` 漂移。
2. 之后的版本保留 `internal/plug`、`internal/modules/<registry>/<domain>`、`src/{iframes,popups,view}`，并按契约类型铺占位文件，是“为覆盖率凑目录”。
3. 再往后按 project-layout 与 FSD 重排了，但 Go 仍把 `identity/catalog/attachment/audit` 直接放在 `internal/` 根、`handler` 放在 `composition`/feature 内；数据库文件 `queries/`、`migrations/`、`schema.sql` 散落在 app 根；`adminapi` 在 `apps/api/cmd` 与 `internal/app` 下重复了目录已表达的 `api`；索引也没有表达“扩展点”（新增 client / module 应加哪类目录或文件）。
4. 前端已选 FSD，但依赖方向曾被破坏（`shared/api` import entities），跨 slice 直接引用内部 `ui/*.vue` 而非公共 API；这些已修正。

## 外部指导与边界

- **Go**：用户指定 [golang-standards/project-layout](https://github.com/golang-standards/project-layout)。该仓库明确声明**不是 Go 官方标准**，也不是所有项目都要用全部目录；本仓库取其适用子集并结合本项目的 handler/service/data 分层。Go 官方 [Organizing a Go module](https://go.dev/doc/modules/layout) 只要求 `cmd/`、`internal/` 这类工具链边界。
- **Web**：采用 [Feature-Sliced Design（FSD）](https://feature-sliced.design/docs/get-started/overview)。它与框架无关，并提供明确的 layers / slices / segments 与单向依赖规则；[Bulletproof React](https://github.com/alan2207/bulletproof-react/blob/master/docs/project-structure.md) 是 React 专用指南，仅作参考不照搬；Vue 官方不强制目录树。
- **不能完全照搬**：`deploys/`、`apps/build/`、`scripts/`、`docs/`、`contracts/` 是仓库根既定设施，保持固定。`apps/api` 内按 project-layout 补齐 `vendor/`、`api/`、`init/`、`scripts/`、`tools/`、`third_party/`、`assets/`；`build/`、`deployments/`、`docs/`、`examples/`、`website/` 等不重复。`apps/web/admin` 之外不因本决策新增其他 app。

## 决策：Go 侧

### 1. 顶层按 project-layout 适用子集

```text
apps/api/
├── README.md                 # 目录取舍、依赖方向、扩展点（新增 client/module）
├── configs/README.md         # 配置映射：真相源在 contracts/plug/*，env.example 生成到 apps/build/contracts
├── cmd/admin/main.go         # 每个 client 一个命令目录；名字 = client，不再写 adminapi
├── internal/
│   ├── app/admin/            # /internal/app/<client>：composition root
│   ├── handler/
│   │   ├── http/admin/       # HTTP 入站适配器：每 biz.protocols.http.<domain> 一个文件
│   │   └── queue/            # 队列入站消费者：每事件/命令域一个文件
│   ├── service/
│   │   ├── identity/ catalog/ attachment/ audit/   # 每业务 module 一个子目录
│   ├── data/
│   │   ├── identity/ catalog/ attachment/ audit/   # 每业务 module 一个出站 adapter 子目录
│   ├── pkg/                  # /internal/pkg 私有共享基础设施（config/httpserver/database/cache/storage/queue/...）
│   └── generated/            # 契约生成物（config/errors/model/db），禁止手改
├── api/README.md             # /api 协议定义位置：真相源在根 contracts/，不复制 OpenAPI
├── assets/README.md          # /assets 图片/徽标/文档插图预留
├── init/                     # /init 宿主机 init 模板（systemd/admin.service.example）
├── scripts/                  # /scripts 操作脚本目录：schema.sql、migrations/、queries/、README
├── tools/README.md           # /tools 支撑工具预留（可 import internal/pkg）
├── third_party/README.md     # /third_party fork/外部辅助工具预留
├── vendor/                   # /vendor go mod vendor 生成物（gitignore，不展开索引）
├── test/README.md            # 外部集成测试与测试数据位置
├── pkg/README.md             # 顶层 /pkg 对外公共库预留（当前无对外稳定库，不造假库）
├── sqlc.yaml                 # 工具配置，路径指向 scripts/
├── go.mod  go.sum  .dockerignore
```

- **补齐 project-layout 应用目录**：`api/` 放协议定义说明（真相源唯一在根 `contracts/biz/protocols/`，不复制第二份 OpenAPI/JSON Schema）；`init/` 放 systemd 等宿主机进程托管模板（容器走 `deploys/`）；`tools/` 放可 import `internal`/`pkg` 的应用级工具；`third_party/` 放 fork/外部辅助工具；`assets/` 放图片/徽标/文档插图；`vendor/` 是 `go mod vendor` 的依赖副本，由 `.gitignore` 忽略、不逐文件展开索引。
- **`scripts/` 承接原 `db/`**：按用户明确约定，原 `db/` 整体改名为 `scripts/`；`schema.sql`、`migrations/`、`queries/` 作为数据库操作资产放在 `scripts/` 下；`sqlc.yaml` 留在 module 根并指向 `scripts/schema.sql`、`scripts/queries`。生成器 `gen_db` 同步输出到 `scripts/schema.sql` 与 `scripts/migrations/0001_baseline.sql`。`scripts/README.md` 说明它同时承担 project-layout 的构建/分析操作脚本位置，根 `Makefile` 仍为总入口。
- **`adminapi` 收敛成 `admin`**：`cmd/admin`、`internal/app/admin`、`internal/handler/http/admin`；`admin` 与 `plug.registry.clients.admin` 对应，目录自身已说明 api，不再写冗余后缀。Dockerfile、Makefile、quality 检查、docs 全部同步。
- **内部按 handler/service/data 分层，业务域作为层内模块**：
  - `internal/handler/http/<client>/<domain>.go` 是入站适配器；`handler/queue/<domain>.go` 是队列消费者。只做参数解析/响应映射或消息解码，调用 `service` 接口。
  - `internal/service/<module>/` 是业务层：`account.go` 等 service、`lifecycle*.go` 状态机、`verification_purpose.go` 规则、仓储接口与输入类型。`identity` 负责 account/auth/token/verification；`catalog` 负责 dictionary/unit；`attachment`；`audit`。
  - `internal/data/<module>/` 是出站适配器：PostgreSQL 仓储、notifier、SMS、对象存储等具体实现，实现 service 定义的接口。
  - `internal/pkg/` 是技术基础设施，不得 import 业务包。
  - 业务域不再出现在 `internal/` 根（不以 `internal/attachment`、`internal/audit` 等作为顶层包）；`identity` / `catalog` 也分别放 `service` 与 `data` 下。
- **账号最小纵切已按此迁移**：`handler/http/admin/account.go` → `service/identity`（`Service` 含 Get/List/Create/Update/Delete/Activate/Suspend/NotifyDeleted + `Repository` 接口）→ `data/identity/postgres.go`（实现仓储）与 `notifier.go`（实现 DeleteNotifier）。路由仍为 `/admin/v1/account`，`app/admin/routes_test.go` 锁定。
- 没有实现的 handler/service/lifecycle 文件是标注清楚的占位边界，未注册路由；不伪造成功响应。

### 2. 扩展点（显式，不靠猜）

- **新增 client**：在根 `contracts/plug/registry.yaml` 登记 client 与协议后，新增 `cmd/<client>/main.go`、`internal/app/<client>/`、`internal/handler/http/<client>/`；`internal/service` 与 `internal/data` 复用；如需独立前端，新增 `apps/web/<client>/`（FSD 五层）。不改既有 `admin` 目录。
- **新增业务 module**：新增 `internal/service/<module>/` 与 `internal/data/<module>/`；在需要的 `internal/handler/http/<client>/` **新增文件** `<module>.go`，在 `internal/handler/queue/` 新增消费文件，在 `scripts/queries/` 新增 `<module>.sql`，生成器会新增 `scripts/migrations/` 文件；在 `internal/app/<client>/routes.go`、`modules.go` 等装配文件加显式接线；不改既有 module 代码。
- **新增技术组件**：`internal/pkg/<component>/`（例如一个新的共享 adapter）；不能放业务 module。
- **新增前端 slice**：`pages/<slice>/`、`features/<slice>/`、`entities/<slice>/`；`shared/<segment>/` 放跨功能通用能力；不得新增跨层依赖。
- 这些维度在 `contracts/index.yaml` 的 `apps` 目录属性中用 `extension: client|module|directory|file|slice|none` 标注，`_meta/index.yaml` 约束枚举。

### 3. 索引中的目录/文件与契约关系

- 每个实现叶子的 `contracts` 明确写它实现/约束/生成的契约 ID 或模板 ID：如 `handler/http/admin/account.go → biz.protocols.http.account`，`service/identity/account.go → biz.services.account`，`data/identity/postgres.go → data.queries.account`，`scripts/queries/account.sql → data.queries.account`，`scripts/migrations/0001_baseline.sql → data.tables.* + data.storage`。
- 目录 `$props` 说明负责层级/流程；`contracts` 可在目录级表示聚合约束（如 handler 目录关联全部 protocol 契约）。`extension` 说明该目录按 client/module/file/slice 扩张。所有 `desc` 在 `contracts/index.yaml` 中采用双引号 YAML 字符串。
- 契约 ↔ 实现双向校验与前面相同：`index-apps-tree` 查索引/文件/引用悬空与类型，`index-contract-coverage` 要求除 `index` 外每个契约叶至少被一个存在且非 `ignore: git/all` 的 apps 节点引用；模板可经 `impl` 传递覆盖；忽略节点不得声明 `contracts`。测试覆盖无落点、忽略冒充、真实仓库完整性。

## 决策：Web 侧（FSD）

```text
src/
├── app/                  # App 层：App.vue、main.ts、styles、layouts、providers、router
├── pages/<page>/         # Pages 层：16 个 slice（ui/ + index.ts 公共 API）
├── features/<domain>/    # Features 层：api/ + model/ + ui/ + index.ts
├── entities/<entity>/    # Entities 层：session/account/dictionary/attachment/unit
└── shared/               # Shared 层：api、ui、lib、locales、generated
```

- 采用 FSD 的 layer 统一定义，slices 按业务域，segments 按用途（ui/api/model/lib/config）。层间只允许 `app → pages → features → entities → shared`；同层 slice 不得互引；跨 slice 引用只能走目标 slice 的 `index.ts`。
- `shared` 不能 import entities：`shared/api/client.ts` 提供 `configureApiAuth`，`app/providers/bootstrap.ts` 注入 `entities/session` 的 token provider。
- `src/stores/` 顶层删除，会话归 `entities/session`；`src/generated/` 删除，错误表生成到 `shared/generated/errors.ts`（`gen_errors` 路径同步）；`src/style.css` 与入口归 `app/`。
- 当前不预建 `widgets` 层：FSD 不要求用全所有层，待出现跨页面复合块再加。路由目前由 `app/router/routes.ts` 显式映射 `view.routes`；未注册独立 URL 的 page_in 容器不作为路由。
- 统一页面/弹窗/iframe 的入口都经 page slice 或 shared/feature 的公共 API；`app` 不直接 import 内部 `ui/*.vue`。

## 否决方案

- **照抄 project-layout 所有目录**：会重复根级 build/deployments/scripts/docs/contracts 并制造双源；`apps/api` 内只按用户要求补齐上述应用目录，根级部署/构建/文档目录不复制。
- **保留把业务域直接放 internal 根**：`internal/attachment`、`internal/audit`、`internal/identity` 等让分层靠目录名“看契约”而非真正分层；已统一迁到 `handler/service/data` 下。
- **保留分散的 queries/migrations/schema**：三个数据库资产散落 app 根，移动/生成/说明都割裂；已先合并到 `db/`，现按用户要求整体改名为 `scripts/`。
- **用 `adminapi` 及类似重复后缀**：目录已有 `api` 语境，改为 `admin` 与 client 对应；Dockerfile/Makefile 同步。
- **只照搬 Bulletproof React**：它是 React 专用指南；Web 选 FSD。
- **只为覆盖率造目录/空文件/假公共库**：覆盖只认可存在且非忽略节点，并明确“落点存在 ≠ 业务实现完成”。

## 后果与边界

- 当前真正接通的是 `admin` client 的账号最小纵切（7 条 `/admin/v1/account` 端点）；其他 handler/service/data、页面/feature/entity 仍为占位边界，需要后续业务实现与测试。
- 新增/改名任何 app 文件须同步 `contracts/index.yaml` 的 apps 树；新增契约必须有真实落点，否则 `make contract-check` 以 `index-contract-coverage` 失败；删目录/漏引用会以 `index-apps-tree` 失败。
- 生成物路径：Go `internal/generated/**`、DB `scripts/schema.sql` + `scripts/migrations/**`、前端 `shared/generated/errors.ts`，均禁止手改；`make gen-check` 校验。
- 根级 `deploys/`、`apps/build/`、`scripts/`、`docs/`、`contracts/` 保持既定位置。只修改了 deploy Dockerfile 中的编译路径 `./cmd/admin` 以匹配改名。
