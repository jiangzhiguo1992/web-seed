# 0070 apps 目录按四类 kind 与契约域重构，索引双向对账并锁定骨架

- 状态：Accepted（2026-12-25 已实施）
- 日期：2026-12-25
- 关联：`contracts/index.yaml`、`contracts/_meta/index.yaml`、`scripts/cmd/internal/check/index.go`、`scripts/cmd/internal/check/index_apps.go`、`scripts/cmd/internal/skeleton/skeleton.go`、`scripts/cmd/gen_skeleton/main.go`、`scripts/hooks/*`、`apps/api/README.md`、`README.md`、`docs/guides/architecture.md`

## 背景：旧目录为什么不可接受

旧索引把 `apps` 下 392 个节点标成 `infra`，只有生成物标成 `contract`，`free` 仅用于忽略产物；`extension` 字段自报扩展点；`_meta` 模板的 `impl` 指向契约树而不是 apps 路径；模板覆盖可以代替具体契约落点。它暴露出的结构问题：

1. `contracts` 树叶子只有 `id/desc/meta/gen/test` 的隐式约定，`impl` 只给模板用，没有在 `_meta/index.yaml` 用节点 schema 定义，AI 可以写任意字段。
2. 旧 `contract` 实际等于 generated，缺少“契约生成骨架、AI 填充、脚本锁骨架”的 contract 模式。
3. `extension` 是并行自造的维度，不参与真实校验逻辑，且与 kind/contracts 重复。
4. `service/identity`、`service/catalog`、`data/identity`、`data/catalog` 是自造的聚合名，契约里没有 identity/catalog 文件，无法与契约一一对应。
5. `apps/api/init` 是宿主机启动模板，却没有关联 `plug.inits`；很多文件没有契约归属。
6. 只靠目录级引用和模板 `impl` 可能掩盖具体契约没有实现落点；`view.widgets` 只有目录引用可用。
7. `data/attachment/storage.go` 把通用对象存储适配放进附件域，和 `internal/pkg/storage/obs.go` 重复。
8. `internal/generated` 把模型、错误、配置、sqlc 全塞在一个无业务归属的目录。
9. 顶层 `pkg/` 与 `internal/pkg/` 必须保留清晰边界：`internal/pkg` 是私有技术设施，顶层 `pkg` 承担可外部导入的契约公共类型（`model`/`errcode`/`apperr`），不能把二者删除或合并。
10. `handler/queue` 把队列消费者当作 HTTP handler 的下级；`biz.crons` 只有装配代码，没有同级触发适配。
12. 本地没有 lefthook 二进制时，`.git/hooks` 里的脚本静默返回 0，提交根本不跑契约对账。

## 决策

### 1. 索引字段由 `_meta/index.yaml` 的节点 schema 定义

`_meta/index.yaml` 的 `nodes` 明确三种 `contracts` 叶子：

- `nodes.contract_leaf`: `id, desc, meta, gen?, test?`
- `nodes.meta_leaf`: `id, desc, apps`
- `nodes.doc_leaf`: `desc`

checker 用 `validateDoc` 按节点 schema 校验，未知字段（例如旧 `impl`）直接报 `schema.unknown-field`，不再维护第二份硬编码字段表。

模板的 `impl` 更名为 `apps`：值是 **apps 树内的真实路径列表**（写成 `apps/...`，如 `apps/api/pkg/model/model_gen.go`）。`apps` 节点继续用 `contracts` 反向声明契约/模板 ID。校验规则 `index-template-apps`：模板 `apps` 必须精确等于所有 `contracts` 中包含该模板的 apps 路径集合；每项必须存在、kind 只能是 `contract` 或 `generated`、且该节点反向包含模板；除 `meta.index` 外每个模板非空，`meta.index` 必须为空。旧 `impl` 的契约树覆盖语义被删除，不再用模板引用代替具体契约实现落点。

### 2. kind 改为四值，删除 extension

| kind | 含义 | 必填/禁止 |
|---|---|---|
| `infra` | 与具体契约无关的技术设施（构建配置、cmd、composition root、platform、README/预留目录） | 禁止 `contracts`、`gen` |
| `contract` | 契约约束下的骨架/实现，AI 填充 | 必须有 `contracts`；`gen` 可选；代码文件必须有 `skeleton` |
| `generated` | 契约完全生成，禁止手改；由 `gen-check` 逐字节校验 | 必须有 `contracts` 与 `gen` |
| `free` | git 忽略的本地/构建产物 | `ignore` 只能是 `git/all`，禁止 `contracts`/`gen` |

`ignore=git/all` 只能是 `free`；只有 `contract`/`generated` 可以声明 `contracts`；`app_props` 不再有 `extension` 字段。扩展点由目录命名、契约域与模板 `apps` 表达，并仍由 `index-apps-tree` 的全量覆盖保证新增目录/文件没有漏登记。

**skeleton**：`kind=contract` 的代码文件（`.go`/`.ts`/`.vue`）在 apps 节点声明 `skeleton: sha256:...`。摘要只覆盖契约固定的外壳：

- Go：package 名 + 导出 top-level type 的底层类型文本 + 导出 const/var 名 + 导出函数/方法的签名（不含函数体和 import）；
- TS：`export ` 开头的声明行；
- Vue：`contract-id="..."` 锚点值。

函数体、内部 helper、import 都由 AI 填充。`make contract-check` 的 `index-contract-skeleton` 规则重算摘要并对比；修改公开骨架必须显式 `make gen-skeleton` 并提交 index 的 skeleton 变化。这使“generated 完全由契约生成”和“contract 生成骨架、AI 填充、脚本锁骨架”有可执行的差别，而不是只改枚举名字。

### 3. 按契约域与入站类型重排 apps/api

- 删除 `identity`/`catalog` 聚合：`service/{account,auth,token,verification,dictionary,unit,attachment,audit}`，`data/{同 8 域}`；一个契约域一个 Go package。原来同包的 `Error` 类型提高到 `pkg/apperr`，供 account/verification 共用并允许外部调用方复用。
- 入站三种 trigger 同级：`internal/handler/http/<client>/`（HTTP）、`internal/queue/`（biz.queues consumers）、`internal/cron/`（biz.crons 任务）。queue 不再挂在 handler 下，cron 补齐 `cleanup_stale_uploads.go/expire_tokens.go/purge_expired.go/cleanup.go`。
- **保留两层 pkg（2026-12-25 复核后回退“platform/删 pkg”尝试）**：`internal/platform` 改回 `internal/pkg`，承担 config/httpserver/database/cache/queue/storage/scheduler/access/rbac/observability/i18n/idgen/validate/trace 等私有适配；恢复顶层 `pkg/`，放可被外部 Go 代码导入的契约公共类型：`pkg/model`（generated 读模型）、`pkg/errcode`（generated 错误码目录）、`pkg/apperr`（错误载体）。`pkg/*` 只能依赖标准库和契约生成物，不得 import `internal/*`；`internal/pkg` 不 import service/data。
- 删除 `data/attachment/storage.go` 重复落点：通用对象存储适配留在 `internal/pkg/storage`（`data.storage`），附件域只保留 `data/attachment/postgres.go`。
- 去掉 `internal/generated` 转储目录，生成物回到消费它的包：`pkg/model/model_gen.go`、`internal/pkg/config/config_gen.go`、`pkg/errcode/errors_gen.go`、`internal/data/sqlc/doc.go`；`sqlc.yaml` 的 `out` 改为 `internal/data/sqlc`，其 `queries` 指向 `scripts/tables`（原 `scripts/queries` 按复核要求改名）。
- `init/systemd/admin.service.example`、`init/README.md` 关联 `plug.inits`；所有契约叶必须被具体 apps 路径直接引用（`view.widgets` 由 `pages` 目录覆盖），不再有“只有模板引用”的假覆盖。

### 4. Web 保持一 client 一目录 + 共享包（不合并 client）

`apps/web/admin/` 是 admin client 的 FSD 应用目录，`apps/web/packages/{api-client,ui-kit,design-system,tsconfig,eslint-config}` 是共享包；**不把所有 client 揉进一个 `src/`**。客户端在 `plug.registry.clients` 中按名登记，每个 client 独立目录；后续新增 client 建 `apps/web/<client>/`，共享能力放 `apps/web/packages/`。本轮只调整索引/契约/骨架与目录说明，**不改 Web 目录结构、不合并包、不改 pnpm workspace**。

> 中途尝试过把 `admin` 与 5 个包合并为单 pnpm 包；讨论后回退并否决该方案（2026-12-25），原因是一个 client 一目录是多客户端的前提，共享包提供稳定的跨 client 边界。该尝试未保留代码，`contracts/index.yaml` 的 web 子树也已恢复为 `admin` + `packages` 结构。

### 5. 提交闸门不依赖 lefthook

删除 `lefthook.yml`；新增仓库跟踪的 `scripts/hooks/pre-commit`、`scripts/hooks/pre-push` 与 `scripts/install-hooks.sh`，设置 `git config core.hooksPath scripts/hooks`。`pre-commit` 直接执行 `./scripts/pre-commit.sh`（不依赖 lefthook/npx，不会因找不到二进制而静默成功），按暂存路径触发 `contract-check`（含 dir/contract 对账与 skeleton）、`contract-compat-staged`、`quality-check`、`lint-api`、`lint-web-styles`、`lint-tools`、docs 检查——覆盖旧 lefthook 的全部 pre-commit 命令；`pre-push` 运行 `make build` 与 `make gen-check`（覆盖旧 lefthook 的 build + generated）。删除 `lefthook.yml` 时曾漏迁这 4 项，现已补入脚本并补测试。`scripts/check-docs.sh` 的必需路径同步检查 hooks 与 install 脚本。

## 否决方案

- **保留 `extension`**：它只是自报维度，不能证明扩展点真的存在；kind + contracts 的全量覆盖更可执行。若需要新增扩展点，新增目录/文件必然出现在 index，漏登记即失败。
- **把 generated 继续叫 contract**：无法区分“全生成不可改”与“骨架可填”；生成物应走 `gen-check`，骨架应走 skeleton digest。
- **保留 identity/catalog**：它们是自造聚合，与契约文件无法一一对应；按契约域名拆包后，跨域依赖必须显式，便于发现错误边界。
- **删除顶层 pkg / 把 internal/pkg 改名 platform**：曾实施，复核认为两目录都必须保留；撤回为 `internal/pkg` 私有设施 + `pkg/{model,errcode,apperr}` 公共契约类型的双层边界。
- **把 queue 作为 handler 子目录**：队列消费者不是 HTTP handler；与 handler/cron 同级后入站 trigger 类型完整且可扩展。
- **把全部 client 合到单包**：曾尝试后回退；`apps/web/admin` 与 `apps/web/packages/*` 保留，新增 client 需要独立目录，不能共用 admin 的 `src`。
- **继续用 lefthook .git/hooks**：本机无 lefthook 时 hook 静默成功是真实事故；仓库跟踪 scripts/hooks 并显式安装更可靠。
- **给 go.mod/锁文件也套 skeleton**：它们不是代码骨架，随版本契约由 `versions-library` 与 `versions-report` 校验；只对 .go/.ts/.vue 声明 skeleton，避免制造假摘要。

## 后果与边界

- 新增/改名/删除 apps 路径必须同步 `contracts/index.yaml`；漏登记/悬空路径/kind 不符/模板 apps 不等/contracts 无落点/骨架被改都会让 `make contract-check` 失败。
- 修改 kind=contract 的公开骨架（导出签名、contract-id、package）必须运行 `make gen-skeleton` 并提交 index；函数体与内部实现改动不受骨架锁限制（仍有测试/生成物校验）。
- `kind=generated` 目录/文件的任意手改都会被 `make gen-check` 或 `make gen-*-check` 拒绝；`make gen` 后仍需 `make contract-check`。
- `apps/web/admin` 与共享包内的组件/文档细节（例如 `apps/web/packages/ui-kit/README.md` 的 shadcn 命令）仍属于实现文档，不承载契约事实；web 的 `apps` 索引仍按一 client 一目录与共享包路径登记（kind/contracts/skeleton 规则不变）。
- 本轮没有把占位实现变成真实业务；account 最小纵切仍保持原有行为，其他域仍是明确标注的落点占位。
