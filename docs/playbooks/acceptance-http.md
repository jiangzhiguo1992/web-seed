---
name: acceptance-http
description: 用真实 PostgreSQL 与运行中的 API 执行 scenario.http，逐步断言响应与持久数据差异
targets: [opencode, claude, cursor]
---

# HTTP 验收执行

> 适用：`contracts/features/scenarios/http/*.yaml` 的落地验收。
> 不适用：页面级验收（见 `acceptance-pages.md`）。

## 0. 前置

1. 一个**一次性** PostgreSQL 库。库名必须包含 `acceptance` 或 `test`；否则 `acceptance_http` 拒绝执行 `DROP SCHEMA public`。紧急覆盖用 `ACCEPTANCE_ALLOW_DESTRUCTIVE=1`。
2. 一个运行中的 API，且实现识别以下注入头（仅 test 模式）：
   - `X-Acceptance-Clock`：RFC3339 UTC 时钟；实现必须用它替代 `time.Now()`。
   - `X-Acceptance-Id-Seq`：逗号分隔的 ID 序列；实现必须按序消费。
   - `X-Acceptance-Anonymous` / `X-Acceptance-Role` / `X-Acceptance-Permissions`：注入 actor 与权限。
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
- `-scenario scenario.http.account.create_success`：只跑一个场景。
- `-manifest`：覆盖清单路径。
- `-timeout`：整个验收运行超时，默认 `10m`。

PostgreSQL 会话设置 `statement_timeout=60s`，避免 DDL/查询挂死。

## 2. 执行语义

每个场景：

1. `DROP SCHEMA public CASCADE; CREATE SCHEMA public;` 后应用 `apps/api/schema.sql`。
2. 写入 `given.db`（表 ID → 行）。
3. 快照**全部物理表**（整库 diff；`then.db` 只允许出现该步骤 service 的写表，其他表有任何写入都会失败）。
4. 逐步执行 HTTP 请求：
   - path 参数替换 `{name}`；query/header/body 按 manifest 构造；契约侧已校验 path/query 参数名与 operation 一致，必填 query 不得缺失。
   - 断言状态码与 `then.response.headers`；`then.response.body` 存在时做 JSON 等值比较。
   - 再次快照，计算 added/changed/removed；与 `then.db` 比较。
   - `then.events` 当前标记为 **unverified warning**：runner 没有事件总线/outbox 可观察，不能假装通过。
5. 任一步失败，进程以非零退出，并打印步骤、状态码、DB diff。

## 3. 非确定列

认证类列（`password_hash`、`code_hash`、`content`、`access_token_hash` 等）无法精确等值。用 `then.db.ignore_columns` 声明本步骤要忽略的 secret 列：

```yaml
then:
  db:
    added: { ... 其余列必须写全 ... }
    ignore_columns:
      data.tables.verification_body: [ code_hash, content ]
```

- 只允许本步骤写表上的 `sensitivity: secret` 列；expected 行不得再写这些列。
- 过滤后若 only-ignored 的 changed 行消失，`unchanged: strict` 仍成立。
- 不要用正则代替：形状约束属于 table/entity 契约，哈希正确性属于 service 行为测试。详见 `docs/adr/0004-nondeterministic-column-assertions.md`。

## 4. 边界

- runner 不启动 API，也不管理数据库容器；它只执行契约清单。
- 时间/ID/actor 注入是 API 实现责任；runner 只发送头。未识别头的 API 会得到不确定时间/ID，DB 断言会失败，这是真实信号。
- 事件断言需要未来的 outbox/事件 sink；在接入前保持 warning，不伪造覆盖。
- `then.response.body` 是精确等值；如果实现返回额外字段，会失败。这是契约要求，不是 runner 过严。
