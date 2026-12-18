# 契约投影物不入库：contracts/ 只保留源

> **2026-12-18 后续变更**：scenario 契约、场景投影与验收执行链已整体移除；本文仅保留历史记录，现行约定见 [ADR 0063](0063-remove-scenario-contracts-and-move-build.md)。

- 状态：已接受
- 日期：2026-12-08
- 关联：`contracts/README.md` 4.7、`docs/playbooks/contract-change.md`、`Makefile` 的 `gen-openapi` / `gen-scenarios`

## 背景

`contracts/generated/` 曾入库 7 个文件、约 29,614 行：

- `openapi/admin.yaml`、`openapi/user.yaml`
- `scenarios/tables.yaml`、`scenarios/protocols/http/manifest.yaml`、`scenarios/pages.yaml`
- `async/manifest.yaml`
- `features/flow-closure.yaml`

它们都是 `f(源契约, 编码规则)`，没有新增业务事实。其中：

- `async/manifest.yaml` 只做 ID 全限定、name 前缀和排序，仓库里没有 worker 消费者；
- `features/flow-closure.yaml` 是 flows × pages × http × services × queries × tables 的 join，只有自检和「AI 查看」用途，没有代码消费者；
- `openapi/*` 和 `scenarios/*` 有真实消费者，但它们是目标格式的构建产物。

把投影物放在 `contracts/` 并入库，带来三个成本：仓库体积与 review 噪音、把产物误当契约的认知负担、以及在 `contracts/` 内形成「源 + 派生副本」的双份表示。

## 决策

1. `contracts/` 只保留源契约；删除 `contracts/generated/`。
2. 删除 `async/manifest.yaml` 与 `features/flow-closure.yaml` 及其生成器；它们没有消费者。worker 落地时需要异步清单，再从 `cap.queues` / `cap.crons` 重新生成。
3. `openapi` 与 `scenarios` 的投影器保留，且只有一份实现：`gen_openapi`、`gen_scenarios`。
4. 投影物是构建产物，写入 gitignored 的 `apps/build/contracts/`：
   - `apps/build/contracts/openapi/<app>.yaml`
   - `apps/build/contracts/scenarios/{tables.yaml,protocols/http/manifest.yaml,pages.yaml}`
5. 消费者通过构建前置读取投影物：
   - `gen_openapi_types` 先由 `gen-openapi` 生成 `apps/build/contracts/openapi/admin.yaml`，再读取它生成 TypeScript 类型；
   - `gen-openapi` 构建并校验 OpenAPI；`contract-check` 不再重复构建；
   - `acceptance_http`、seed 测试、Playwright 读取 `apps/build/contracts/scenarios/`；
   - `contract-compat` 在临时 worktree 中为基线版本重新生成 OpenAPI，再跑 oasdiff。
6. `contracts/index.yaml` 不再登记投影物；`project.yaml` 的 `generated.spec` 改为 `openapi/<app>.yaml`，相对 `apps/build/contracts/` 解释。

## 为什么不把消费者改成「直接读源契约」

OpenAPI 工具（oapi-codegen、oasdiff、Swagger UI/Scalar）只认 OpenAPI 文档；Playwright 是 TS，不能直接解析 Go 的契约模型。让每个消费者直接读源，意味着每个消费者各实现一遍合并、`$ref` 展开、envelope、错误注入——那是 N 份投影器，比一份投影器 + 临时产物更糟。

正确形态是：

```
消费者 → 投影器（唯一，读 contracts/）→ apps/build/ 临时产物
```

「免掉中间商」= 中间物不入库，不是没有投影器。

## 为什么不把 OpenAPI 内容搬到 platform/protocols

`contracts/platform/protocol/http/response.yaml`（`platform.protocol.http.response`）已经承载平台级 OpenAPI 规则，标准组件由它派生（envelope、pagination、headers、status codes、error_responses、ApiErrorResponse、RetryAfter；`Bearer` 为固定协议常量）。生成物里的其余 schema 全部来自 `cap.services.*.schemas`、`data.entities`、`data.enums`、`cap.queues` 的 event payload。没有「只存在于 generated 的有用内容」；把它们搬进 `contracts/platform` 会把同一事实抄第二遍，才是真正的双源。

## 后果

- `make gen` 仍生成投影物，但输出到 `apps/build/contracts/`；`gen-check-core` 通过重新生成来校验，而不是 git diff。
- `make test-tools`、`make test-acceptance*`、`make test-e2e` 依赖 `gen-scenarios`；`gen-openapi-types` 依赖 `gen-openapi` 先生成 `apps/build/contracts/openapi/admin.yaml`，再读取它生成类型。
- `contracts/README.md`、`_meta/README.md`、`docs/guides/architecture.md`、验收 playbook 的路径同步改为 `apps/build/contracts/`。
- 旧的 `contracts/generated/**` diff 闸门被移除；OpenAPI 的合法性由 `gen-openapi` 构建（`gen` / `gen-check` 覆盖）保证。
- `contract-check` 显式拒绝 `contracts/generated/` 目录存在，旧派生项目迁移时会直接失败并提示删除。
- 这是不兼容的目录约定变更：旧派生项目不能直接套用；需要重新跑 `make gen` 并删除 `contracts/generated/`。
