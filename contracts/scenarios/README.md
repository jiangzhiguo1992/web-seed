# 验收场景契约（scenarios）

> 验收场景 = 从 query / HTTP operation / 页面动作出发，用确定性的输入与期望把实现钉在契约上。
> 三层场景只引用结构化 ID；持久化断言只允许出现在这里，页面与流程契约不得引用 `data.*`。

---

## 1. 文件职责

| 文件 | 内容 | 产物 |
|---|---|---|
| `tables/<file>.yaml` | 从 `data.queries.*` 出发：入参 → 返回 → 表数据变化 | `build/contracts/scenarios/tables.yaml` |
| `protocols/http/<file>.yaml` | 从 `cap.protocols.http.*` 出发：请求 → 响应 → 表数据变化，并引用 tables 场景 | `build/contracts/scenarios/protocols/http/manifest.yaml` |
| `pages/<file>.yaml` | 页面动作 → 页面元素/数据变化 → 持久数据，并引用 protocols 场景 | `build/contracts/scenarios/pages.yaml` |

## 2. 唯一权威关系

```
scenario.tables[].query ───────────> data.queries
scenario.protocols.http[].steps[].operation ─> cap.protocols.http
scenario.protocols.http[].steps[].tables ────> scenario.tables
scenario.pages[].steps[].page/action ────────> feature.pages
scenario.pages[].steps[].protocols ──────────> scenario.protocols.http
```

- 只有 `scenarios/**` 允许引用 `data.*`；`features/pages/**` 与 `features/flows/**` 不得引用表、查询或存储。
- 场景是验收证据，不是业务定义；业务规则仍归 `feature.flows`，接口语义仍归 `cap.protocols.http`。

---

## 3. 三层验收，正向 + 反向

### 3.1 tables（query 层）

```yaml
scenarios:
  - name: create_account
    summary: "CreateAccount 数据层验收"
    dimension: positive
    query: data.queries.account.create_account
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    input: { id: 1001, status: 0, number: "A-001", nickname: "Alice", user_id: null }
    expect:
      db:
        added: { data.tables.account: [ { id: 1001, status: 0, number: "A-001", nickname: "Alice" } ] }
        changed: { }
        removed: { }
        unchanged: strict
```

- `query` 必须存在；`input` 的 key 必须是 query 参数（`ctx` 除外），必填参数不得缺失。
- `expect.returns` 的 key 必须是 query 返回名；positive 必须断言全部非 err 返回，entity 返回值按实体字段校验；negative 不得声明 returns。
- `expect.db` 只能写 query 的写表；读 query 不得有 `added/changed/removed`；`unchanged: strict` 必填。
- `dimension=positive` 不得有 `expect.error`；`dimension=negative` 必须有 `expect.error`，且不得有数据变化。
- 反向用例覆盖 query 声明的业务错误；错误码必须属于 `query.errors`。

### 3.2 protocols/http（协议层）

```yaml
scenarios:
  - name: create_success
    summary: "创建账号成功"
    actor: { anonymous: false, permissions: [ platform.rbac.permissions.account_update ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        dimension: positive
        operation: cap.protocols.http.account.create
        rules: [ feature.flows.account.rules.number_format ]
        tables: [ scenario.tables.account.create_account ]
        when: { body: { number: "A-001", nickname: "Alice", user_id: null } }
        then:
          response: { status: 201 }
          db:
            added: { data.tables.account: [ { id: 1001, ... } ] }
            changed: { }
            removed: { }
            unchanged: strict
```

- 从 `operation` 出发，不引用页面或 flow operation；`when.path/query` 必须与 operation 参数一致，必填 query 不得缺失。
- `steps[].tables` 引用 tables 场景；其 query 必须在 operation 服务查询闭包内，且每个写表至少被一个引用场景覆盖。
- 页面动作没有 `kind=operations` 步骤时，页面场景可以省略 `protocols`；有 operations 步骤时必须覆盖全部引用的 flow operation 对应的 HTTP operation。
- `rules` 必须是存在的规则，且出现在该 operation 的 backend step；该规则必须由 operation 服务闭包内至少一个 service 声明。
- `dimension=positive` 必须无 `then.error` 且 status < 400；`dimension=negative` 必须有 `then.error` 且 status >= 400，错误码必须是 operation 业务错误。
- 只为覆盖矩阵而写、尚未具备真实请求体的场景标 `pending: true`；`acceptance_http` 默认跳过，`-include-pending` 才执行。
- 事件、响应头、响应体、`ignore_fields`、`ignore_columns` 规则与旧 HTTP 场景一致。
- 需要验证事务锁的场景可在场景项声明 `concurrency: [ step_id, ... ]`：列出的步骤必须连续、至少两个且是场景内的 step；runner 在同一屏障后并发发起这些请求并分别断言响应，并发步骤的 `then.db` 只能写空差异，组后的顺序步骤断言最终状态。

### 3.3 pages（页面层）

```yaml
scenarios:
  - name: create_success
    flow: feature.flows.account
    actor: { anonymous: false, permissions: [ platform.rbac.permissions.account_update ] }
    given: { clock: "...", id_seq: [ 1001 ], db: { data.tables.account: [ ] } }
    steps:
      - id: create
        dimension: positive
        operation: create
        page: feature.pages.account_create
        action: submit
        rules: [ feature.flows.account.rules.number_format ]
        protocols: [ scenario.protocols.http.account.create_success ]
        input: { number: "A-101", nickname: "Carol", user_id: null }
        then:
          route: feature.routes.admin.account_detail
          db:
            added: { data.tables.account: [ { id: 1001, ... } ] }
            changed: { }
            removed: { }
            unchanged: strict
```

- `flow` 必须存在；步骤 `operation` 必须属于该 flow；`page.action` 必须存在，且该动作的 `operation` 必须等于步骤的 `operation`。
- `protocols` 引用的协议场景必须覆盖该动作全部 flow operation；每个引用场景至少要命中一个 operation；动作没有 `kind=operations` 步骤时可省略 `protocols`。
- `input` 的 key 必须是本页字段；`path_params` 必须与路由参数一致；`row.table` 必须是 table widget，`row.key` 必须是该数据源返回列。
- `then.visible/hidden` 引用 widget ID；`then.sources` 的 key 必须是本页 source key；`then.error` 必须是该动作的 operations 步骤错误或 flow operation 业务错误。
- `dimension=positive` 不得有 `then.error`；`dimension=negative` 必须有 `then.error`，且必须是动作 `step.errors` 或某个 operation 的业务错误。
- 页面尚未实现、仅用于固定动作/协议链路的场景标 `pending: true`；Playwright 默认跳过，`E2E_INCLUDE_PENDING=1` 才执行。
- `given.db` + 全部步骤必须覆盖动作 service 链上的表；每步 `then.db` 只允许该步动作的写表；`unchanged: strict` 必填。
- 数据层 `make gen-scenarios-strict-tables` 要求每个 query 有正向、每个非 err 返回被断言、每个错误有反向；协议/页面层分别用 `-strict-protocols` / `-strict-pages`。

## 4. 不做的事

- 不复制 service 内部 query/table 链；场景只从 query / operation / 页面动作的公开边界出发。
- 不写不可执行的散文断言；期望必须是结构化的 returns / db / status / error。
- 不为覆盖率伪造请求体；尚未具备真实输入的场景标 `pending: true`。
