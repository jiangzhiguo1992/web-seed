---
name: acceptance-protocols
description: 用真实 PostgreSQL 与运行中的 API 执行 scenario.protocols.http，逐步断言响应与持久数据差异
targets: [opencode, claude, cursor]
---

# 协议验收执行

> 适用：`contracts/scenarios/protocols/http/*.yaml` 的落地验收。
> 上层：页面验收（见 `acceptance-pages.md`）；下层：数据层（见 `acceptance-tables.md`）。

## 0. 前置

1. 一个**一次性** PostgreSQL 库。库名必须包含 `acceptance` 或 `test`；否则 `acceptance_http` 拒绝执行 `DROP SCHEMA public`。紧急覆盖用 `ACCEPTANCE_ALLOW_DESTRUCTIVE=1`。
2. 一个运行中的 API，且实现识别以下注入头（仅 test 模式）：
   - `X-Acceptance-Clock`：RFC3339 UTC 时钟；实现必须用它替代 `time.Now()`。
   - `X-Acceptance-Id-Seq`：逗号分隔的 ID 序列；实现必须按序消费。
   - `X-Acceptance-Anonymous` / `X-Acceptance-Account-ID` / `X-Acceptance-Permissions`：注入 actor 与权限。
   - `X-Acceptance-Request-IP` / `X-Acceptance-Device-ID` / `X-Acceptance-Request-Location` / `X-Acceptance-Operator`：由 `given.request` 注入请求元数据。
3. `apps/api/schema.sql` 已由 `make gen-db` 生成。

## 1. 运行

```bash
ACCEPTANCE_BASE_URL=http://localhost:8080/v1 \
ACCEPTANCE_DATABASE_URL=postgres://webseed:webseed@localhost:5432/webseed_acceptance \
make test-acceptance
```

也可直接：

```bash
cd scripts/cmd
go run ./acceptance_http -root ../.. \
  -base-url http://localhost:8080/v1 \
  -database-url postgres://webseed:webseed@localhost:5432/webseed_acceptance
```

常用参数：

- `-dry-run`：只打印请求，不连 PG/API。
- `-scenario scenario.protocols.http.account.create_success`：只跑一个场景。
- `-manifest`：覆盖清单路径，默认 `build/contracts/scenarios/protocols/http/manifest.yaml`。
- `-include-pending`：强制运行标记 `pending: true` 的结构性场景；默认跳过，避免未实现的请求体/前置数据被当成真实回归。
- `-timeout`：整个验收运行超时，默认 `10m`。

PostgreSQL 会话设置 `statement_timeout=60s`，避免 DDL/查询挂死。

## 1.1 验证码成功场景的测试向量

`verify_code_success` 使用固定测试密钥与验证码，API 测试环境必须设置：

```bash
AUTH_VERIFICATION_SECRET=acceptance-secret
```

验证码 `123456` 的 HMAC-SHA256（hex）为：

```text
f8f0b6adf240a735f5713f10449d15652af387b9d197b47cdf64e17b5bb12935
```

场景的 `given.db.verification_body.code_hash` 就是该值。若实现使用不同的哈希输入/编码，该场景会失败——这是契约不一致的真实信号，不要改场景猜值。

## 2. 执行语义

每个场景：

1. `DROP SCHEMA public CASCADE; CREATE SCHEMA public;` 后应用 `apps/api/schema.sql`；应用前把 `DEFAULT (now())` 固定为 `given.clock`。
2. 写入 `given.db`（表 ID → 行）。
3. 快照**全部物理表**（整库 diff；`then.db` 只允许出现该步骤 service 的写表，其他表有任何写入都会失败）。
4. 逐步执行 HTTP 请求：
   - path 参数替换 `{name}`；query/header/body 按 manifest 构造；契约侧已校验 path/query 参数名与 operation 一致，必填 query 不得缺失。
   - `steps[].clock` 存在时覆盖 `given.clock` 作为本步骤 `X-Acceptance-Clock`。
   - 断言状态码与 `then.response.headers`；`then.response.body` 存在时做 JSON 等值比较。
   - `dimension=negative` 的步骤必须同时满足 `then.error` 与错误状态；runner 以状态码与响应体为准。
   - 再次快照，计算 added/changed/removed；与 `then.db` 比较。
   - `then.events` 当前标记为 **unverified warning**：runner 没有事件总线/outbox 可观察，不能假装通过。
   - 场景项声明 `concurrency` 时，列出的连续步骤在同一屏障后并发发起并分别断言响应；并发步骤不做逐步骤数据库 diff（`then.db` 只写空差异），组后快照作为下一个顺序步骤的基线。适合验证 `required_lock_r` / `required_lock_w` 的锁等待和串行化。
5. 任一步失败，进程以非零退出，并打印步骤、状态码、DB diff。

## 3. 与 tables 层的关系

`steps[].tables` 引用 `scenario.tables.*`：

- 引用的 table 场景必须存在；
- 其 `query` 必须在当前 operation 的服务查询闭包内；
- 当前步骤的每个写表必须至少被一个引用的 table 场景覆盖。

协议场景仍然保留自己的 `then.db`，作为 HTTP 层的可执行断言；tables 引用提供下层 query 级证据，不是重复数据。

## 4. 非确定列

认证类列（`password_hash`、`code_hash`、`content`、`access_token_hash` 等）无法精确等值。用 `then.db.ignore_columns` 声明本步骤要忽略的 secret 列：

```yaml
then:
  db:
    added: { ... 其余列必须写全 ... }
    ignore_columns:
      data.storage.tables.postgres.webseed.verification_body: [ code_hash, content ]
```

- 只允许本步骤写表上的 `sensitivity: secret` 列；expected 行不得再写它们。
- 过滤后若 only-ignored 的 changed 行消失，`unchanged: strict` 仍成立。
- 不要用正则代替：形状约束属于 table/entity 契约，哈希正确性属于 service 行为测试。详见 `docs/adr/0004-nondeterministic-column-assertions.md`。

## 5. 结构性场景

`scenario.protocols.http` 新增的 attachment/dictionary/unit 用例标记为 `pending: true`：它们固定了 operation、path/query、响应状态与错误信封，但没有真实 API 时只能验证请求形状。`make gen-scenarios-strict-protocols` 已覆盖全部 operation/状态/错误码；`make test-acceptance` 默认跳过 pending，真实行为仍以未标记场景为准。

步骤可声明 `faults: [ ... ]`，runner 会发送 `X-Acceptance-Faults`。API 仅在 `ACCEPTANCE_FAULTS=1` 时读取该头，业务模块用 `acceptancefaults.Enabled(ctx, name)` 判断。当前故障名：

- `token.issue_invalid`
- `attachment.object_key_collision`
- `attachment.object_metadata_mismatch`

未实现对应模块或未显式消费该故障时，场景仍应按真实行为失败，不得伪造通过。

## 6. 边界

- runner 不启动 API，也不管理数据库容器；它只执行契约清单。
- 时间/ID/actor 注入是 API 实现责任；runner 只发送头。未识别头的 API 会得到不确定时间/ID，DB 断言会失败，这是真实信号。
- 事件断言需要未来的 outbox/事件 sink；在接入前保持 warning，不伪造覆盖。
- `then.response.body` 是精确等值；如果实现返回额外字段，会失败。这是契约要求，不是 runner 过严。
- `TestGeneratedScenarioSeeds` 会把所有生成场景的 `given.db` 在真实 schema 上 seed 一遍；新增场景后先跑它，避免约束错误拖到 API 联调。
- 响应里的随机 token 用 `then.response.ignore_fields`（点路径，末端必须是响应 schema 的 `read_only` 字段）；runner 在比较前从 actual 与 expected 同时删除。业务字段不允许忽略；数组内部路径当前不支持，checker 会拒绝。
