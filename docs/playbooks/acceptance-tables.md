---
name: acceptance-tables
description: 设计并校验 scenario.tables：从 data.queries 出发固定入参、返回与表数据变化
targets: [opencode, claude, cursor]
---

# 数据层验收

> 适用：`contracts/scenarios/tables/*.yaml`。
> 上层：协议验收（见 `acceptance-protocols.md`）；页面验收（见 `acceptance-pages.md`）。

## 0. 定位

数据层是三层验收的最下层：

```
pages -> protocols/http -> tables -> data.queries -> data.tables
```

它不经过页面、HTTP 或 flow，只验证 query 的确定性行为：

- 固定 `given.db` 初始行；
- 固定 `input` 入参；
- 断言 `expect.returns` 返回；
- 断言 `expect.db` 数据变化（added/changed/removed/unchanged: strict）；
- 反向用例用 `dimension: negative` + `expect.error`。

## 1. 形状

```yaml
id: scenario.tables.account
summary: "数据层验收场景"
schema_version: 1
stability: draft
do_not:
  - "数据层场景只引用 data.queries 与 data.tables，不引用页面或协议"

scenarios:
  - name: create_account
    summary: "CreateAccount 数据层验收"
    dimension: positive
    query: data.queries.account.queries.create_account
    given:
      clock: "2026-01-01T00:00:00Z"
      id_seq: [ 1001 ]
      db:
        data.storage.tables.postgres.webseed.account: [ ]
    input:
      id: 1001
      status: 0
      number: "A-001"
      nickname: "Alice"
      user_id: null
    expect:
      db:
        added:
          data.storage.tables.postgres.webseed.account:
            - { id: 1001, status: 0, number: "A-001", nickname: "Alice", user_id: null }
        changed: { }
        removed: { }
        unchanged: strict
```

## 2. 硬约束

- `query` 必须存在；`input` 的 key 必须是 query 参数（`ctx` 除外），必填参数不得缺失。
- `expect.returns` 的 key 必须是 query 返回名；positive 必须断言全部非 err 返回，entity 返回值按实体字段校验；negative 不得声明 returns。
- `given.db` 与 `expect.db` 的表必须属于 query 读取/写入的表；必须覆盖 query 的全部读表。
- `added/changed/removed` 只能出现在 query 的写表；读 query 不得声明任何变化。
- `ignore_columns` 只允许本场景写表上的 `sensitivity: secret` 列；expected 行不得包含被忽略列。
- `dimension=positive` 不得有 `expect.error`；`dimension=negative` 必须有 `expect.error`，且不得有数据变化。
- `expect.error` 必须属于 `query.errors`；反向用例用于覆盖错误码。

## 3. 覆盖矩阵

`make gen-scenarios` 生成 `build/contracts/scenarios/tables.yaml`，其中 `coverage` 列出每个 query：

- `cases` / `positive` / `negative`；
- query 声明的错误码、已覆盖错误码、缺失错误码。

`make gen-scenarios-strict-tables` 把以下缺口视为失败：

- 某个 query 没有任何 table 场景；
- 某个 query 没有 positive 场景；
- query 声明的错误码没有被任何 negative 场景覆盖。

> 当前仓库已覆盖全部 66 个 query 的 positive 场景与全部 query 错误的 negative 场景；新增的读/附件/字典/单位用例是结构性用例，table runner 尚未实现，不能声称“已执行通过”。

## 4. 执行状态

- `contract-check` 已校验全部 table 场景的结构、引用、行列与维度。
- `acceptance_http` 目前只执行 `scenario.protocols.http`；它通过 `steps[].tables` 引用本层场景作为下层证据。
- 独立的 table runner（直接调用 query 实现 + 真实 PG）尚未实现；在此之前，不要声称 table 场景已经“执行通过”。

## 5. 编写顺序

1. 先写 `given.db`，覆盖 query 读取的所有表；
2. 写 `input`，只写 query 参数；
3. positive：写 `expect.db` 的真实变化；读 query 用 `unchanged: strict`；
4. negative：从 `query.errors` 选一个错误码写 `expect.error`，数据变化留空；
5. 运行 `make contract-check`，再运行 `make gen-scenarios` 更新覆盖矩阵；
6. 协议场景用 `steps[].tables` 引用本场景；引用必须命中 operation 服务查询闭包。
