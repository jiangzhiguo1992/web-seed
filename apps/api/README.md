# apps/api

Go API 应用目录，按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的**适用子集**规划；该仓库明确说明自己不是 Go 官方标准，原则是“只保留需要的目录，不要整套照搬”。

## 目录取舍

| 目录 | 本应用取舍 | 说明 |
|---|---|---|
| `cmd/admin/` | 采用 | 一个可执行程序一个目录，`main.go` 只做启动、信号与退出；目录名对应 client `admin`，不重复写 `api` 后缀。 |
| `internal/app/admin/` | 采用 | project-layout `/internal/app/<app>`：admin client 的 composition root（依赖装配、路由接线、生命周期）。 |
| `internal/handler/` | 采用（分层） | 入站适配器：`http/<client>/` 按 HTTP 契约放 adapter，`queue/` 放入站队列消费者；只做请求/消息到 `service` 的映射。 |
| `internal/service/` | 采用（分层） | 业务服务：每个领域模块一个子目录（`identity/catalog/attachment/audit`），放 service、lifecycle、rules 与仓储接口；不访问 `net/http` 与具体数据库。 |
| `internal/data/` | 采用（分层） | 出站数据适配器：按模块放 PostgreSQL 仓储、对象存储、SMS/通知等具体实现；实现 `internal/service` 定义的接口。 |
| `internal/pkg/` | 采用 | project-layout `/internal/pkg` 语义：跨模块共享、与业务无关的私有基础设施（config、httpserver、database、cache、storage、queue、scheduler、access、rbac、observability、i18n、idgen、validate、trace）。 |
| `internal/generated/` | 采用（生成物） | 契约生成物（Go 模型、错误码、配置、sqlc 输出）；只读，禁止手改。 |
| `scripts/` | 采用（脚本目录） | project-layout `/scripts` 承载构建/安装/分析操作脚本；按约定本应用将原 `db/` 整体改名为 `scripts/`，集中放数据库操作资产：`scripts/schema.sql`、`scripts/migrations/`、`scripts/queries/`。`sqlc.yaml` 留在 module 根并指向这些路径。后续应用级操作脚本也放这里，根 `Makefile` 保持入口。 |
| `test/` | 采用（规划） | 外部集成测试与测试数据位置；与实现强绑定的单元测试仍按 Go 惯例与源码同包。 |
| `pkg/` | 预留 | 顶层 `/pkg` 是外部项目可导入的公共库；当前无稳定对外 API，只保留 README 说明启用条件。 |
| `configs/` | 采用（映射） | 配置真相源在 `contracts/plug/{configs,env}.yaml`，`env.example` 固定生成到 `apps/build/contracts/`；这里只记录映射，不复制模板。 |
| `api/` | 采用（说明+预留） | project-layout `/api` 放 OpenAPI/Swagger、JSON Schema、协议定义；本仓库协议真相源唯一在根 `contracts/biz/protocols/`，这里只放目录说明，不复制第二份定义；应用级协议资产后续可加到此目录并对账。 |
| `init/` | 采用（模板） | project-layout `/init` 的 systemd/upstart/sysv、runit/supervisord 配置；容器部署走 `deploys/`，当前提供 `init/systemd/admin.service.example` 的宿主机托管示例。 |
| `tools/` | 采用（预留） | project-layout `/tools` 的项目支撑工具，可 import 本 app 的 `internal` 与 `pkg`；每个工具一个独立 `main` 包子目录；根 `scripts/cmd` 仍是契约工具链。 |
| `third_party/` | 采用（预留） | project-layout `/third_party` 的外部辅助工具/fork 代码/第三方工具；普通 Go 依赖走 `go.mod`/`vendor`；当前无内容。 |
| `assets/` | 采用（预留） | project-layout `/assets` 的图片、徽标、文档插图等仓库/服务资产；运行时前端静态资源仍在 `apps/web/admin/public`；当前无内容。 |
| `vendor/` | 采用（本地产物，忽略） | project-layout `/vendor` 放应用依赖，`go mod vendor` 生成；本项目使用 Go Modules + 代理，`.gitignore` 忽略 `apps/api/vendor/`，不提交依赖副本，也不展开逐文件索引。 |
| `build/`、`deployments/`、`docs/`、`examples/`、`website/` | 不复制 | 仓库根已有固定 `apps/build/`、`deploys/`、`docs/`；`examples/`、`website/` 当前无需求。 |
| `migrations/`、`queries/`、`schema.sql`（app 根） | 已归并到 `scripts/` | 原 `db/` 改名后的数据库资产统一放 `scripts/`，不再散落在 app 根。 |

## 依赖方向

```text
cmd/admin → internal/app/admin → internal/handler/http/admin → internal/service → internal/data → internal/generated
                                         └────────→ internal/pkg          └──→ internal/pkg
scripts/ 由 make gen-db 与 sqlc 消费；不参与 Go import
```

- `internal/app/<client>` 只做依赖构造、路由注册与生命周期，不写业务分支。
- `internal/handler` 是入站适配器（HTTP/队列），只调用 `service` 接口与 `pkg` 传输设施；`handler` 之间不互相 import。
- `internal/service/<module>` 是业务层，不 import `handler`、`app` 或 `data` 具体实现；仓储接口由服务模块定义。
- `internal/data/<module>` 实现服务模块定义的接口，可使用 `internal/generated/db` 与 `scripts/` 中的 SQL 输入。
- `internal/pkg` 不 import 业务层；`service`、`data` 可以 import `pkg`，不能反向。
- 生成物在 `internal/generated/`，禁止手改；数据库操作资产统一在 `scripts/`。

## 扩展点：新增 client / module 要改哪些地方

### 新增一个 client（例如 `web`）

1. 协议契约：先在 `contracts/plug/registry.yaml` 的 `clients` 登记，并在 `contracts/biz/protocols/http/`、`contracts/view/` 声明该 client 的契约（由契约工具链校验）。
2. 进程入口：新建 `apps/api/cmd/<client>/main.go`（一个 client 一个 main）。
3. 装配根：新建 `apps/api/internal/app/<client>/`（`app.go`、`routes.go`；如需队列/周期任务再加 `consumers.go`、`crons.go`），复用 `internal/service`、`internal/data`，不复制业务代码。
4. HTTP 入口：新建 `apps/api/internal/handler/http/<client>/`，每个 HTTP 协议契约放一个文件（如 `account.go`），只写参数解析/响应映射。
5. 前端（如需要）：新建 `apps/web/<client>/`，沿用 `admin` 的 FSD 五层；不要改 `apps/web/admin` 的结构来塞新 client。
6. 同步 `contracts/index.yaml` 的 `apps` 树与契约覆盖；更新测试。

### 新增一个业务 module（例如 `order`）

1. 契约：新增 `data/tables`/`data/queries`/`data/entities`/`biz/services` 等源文件并登记 `contracts/index.yaml`。
2. 业务层：新建 `apps/api/internal/service/<module>/` 目录，放 `service.go`（编排）、`lifecycle*.go`（状态机）、可选的 `import.go` 等；文件按业务能力增长。
3. 数据层：新建 `apps/api/internal/data/<module>/` 目录，放 PostgreSQL 仓储（可拆 `postgres*.go`）与出站适配器；实现 `service` 模块定义的仓储接口。
4. 入口层：在 `apps/api/internal/handler/http/<client>/` **新增文件** `<module>.go`（不建新分层目录；如果该 client 不需要暴露，则不加）；有异步消费时在 `handler/queue/` 新增 `<module>.go`。
5. 数据库：在 `apps/api/scripts/queries/` 新增 `<module>.sql`（每个 `data.queries.<module>` 一个文件）；迁移由生成器在 `apps/api/scripts/migrations/` 生成，不手写。
6. 装配：在对应 `apps/api/internal/app/<client>/routes.go` 注册已实现的 adapter；必要时在 `modules.go`/`consumers.go`/`crons.go` 增加显式接线。**只新增注册行，不复制既有 module 的代码。**
7. 同步 `contracts/index.yaml` 的 apps 树、契约反向引用与测试；`internal/pkg` 只有在多个 module 共同需要且与业务无关时才扩展。

> 当前只有 `admin` client 与 `identity` 的账号最小纵切真正接通；其余目录是明确标注的实现落点。新增 module/client 时以上扩展点以本 README、`docs/adr/0069` 与 `contracts/index.yaml` 的 `extension` 标注为准。
