# ADR 0004：认证场景的非确定列断言

- 状态：已采纳（契约字段与两个 runner 已落地；已补 23 条认证 HTTP 场景）
- 日期：2026-11-27
- 关联：`contracts/_meta/scenario.protocols.http.yaml`、`contracts/_meta/scenario.pages.yaml`、`scripts/cmd/internal/acceptance`、`apps/web/admin/e2e/db.ts`、`docs/adr/0003-acceptance-runners.md`

## 问题

认证流程会产生无法预先写死的值：

- `auth_pwd.password_hash`：argon2id 带随机盐。
- `verification_body.code_hash` / `content`：验证码/令牌哈希与发送正文。
- `token.access_token_hash` / `refresh_token_hash`：令牌哈希。

这些列在真实 PG 中每次执行都不同。如果 `then.db` 要求精确等值，认证场景只能靠猜哈希或把断言写成“行存在”，两者都会失去验收价值；如果直接放开整表 diff，又会漏掉 `account_id`、`status`、`expire_at` 等真正需要校验的列。

## 决策：按步骤声明 `ignore_columns`，只允许 secret 列

`then.db` 增加：

```yaml
then:
  db:
    added:
      data.tables.verification_body:
        - id: 2001
          account_id: 1001
          auth_type: 2
          auth_id: 3001
          purpose: 1
          sent_at: "2026-01-01T00:00:00Z"
          expire_at: "2026-01-01T00:05:00Z"
          consumed_at: null
          attempt_count: 0
          status: 0
          created_at: "2026-01-01T00:00:00Z"
          updated_at: "2026-01-01T00:00:00Z"
          deleted_at: null
    ignore_columns:
      data.tables.verification_body: [ code_hash, content ]
```

语义：

- `ignore_columns` 是 `表 ID → 列名列表`，只作用于当前 step 的 `then.db`。
- runner 在比较前从实际 diff 的 added 行和 changed.set 中删除这些列；expected 行不得再写它们。
- 如果某行只有被忽略列发生变化，该 changed 行在过滤后消失；`unchanged: strict` 仍然成立。
- expected added 行仍必须写全其余列；缺失的非忽略列会导致 diff 失败。

## 硬约束

checker 在 `scenario-db` / `page-scenario-db` 中校验：

1. 表必须是本步骤 service 链的写表，且出现在同一步的 `added` 或 `changed` 中；只在 `removed` 上声明没有意义。
2. 列必须存在，且 `sensitivity: secret`。`id`、`status`、`updated_at` 等非 secret 列不允许忽略；这些应通过注入 clock/ID 做精确断言。
3. expected `added` 行与 `changed.set` 不得包含被忽略列；避免“写了但被静默丢弃”。
4. 列表不能为空。

## 为什么不做正则/模糊断言

- 正则会对 secret 列制造“看起来验证了”的假象：`^[a-f0-9]{64}$` 只能证明形状，不能证明哈希对应正确输入。
- 哈希正确性应由 service 行为测试（验证/登录用同一验证体）覆盖；验收场景负责“行被写入、其他列正确、旧值被更新/删除”。
- 真正需要形状约束的列，应在 table/entity 契约里用 `min_len`/`max_len`/pattern 表达，而不是在场景里重复。

## 为什么不用整场景 ignore

按步骤声明可以保证：

- 创建验证体时忽略 `code_hash/content`；
- 消费验证体时只允许 `consumed_at` 变化，`code_hash` 不允许被改写；
- 吊销令牌时只允许 `revoked_at` 变化，令牌哈希不允许被改写。

整场景 ignore 会把这些边界抹平。

## 运行器行为

- Go：`DBExpect.IgnoreColumns`，`assertDB` 先 `filterDiff` 再 `filterExpected`。
- Playwright：`DBExpect.ignore_columns`，`PageDB.assertDB` 同样先过滤。
- 两个 runner 都保留 `unchanged: strict`：过滤后仍未声明的变化一律失败。

## 响应侧：`then.response.ignore_fields`

登录响应里的 `access_token` / `refresh_token` 是随机 JWT，不能写死。`then.response.ignore_fields` 用点路径声明：

```yaml
then:
  response:
    ignore_fields:
      - data.tokens.access_token
      - data.refresh.refresh_token
```

- 路径必须以 `data.` 开头，逐段指向响应 schema 的字段。
- checker 只允许末端字段是 `read_only: true`；`data.account.status` 这类业务字段不允许忽略。
- 可选 `read_only` 字段可以忽略：actual 缺失或存在都静默处理；数组内部字段（如 `data.items[].token`）当前不支持，checker 会明确拒绝，避免路径语义含糊。
- runner 在 JSON 等值比较前从 actual 与 expected 中同时删除这些路径；`then.response.body` 仍写占位空串，便于阅读。
- 这解决的是“响应里有不可预测的 secret 原文”，不解决业务断言；账号、状态、过期时间等仍精确比较。

## 边界

- `ignore_columns` 只解决非确定 secret 值；不解决时间/ID。时间与 ID 必须由 `given.clock` / `given.id_seq` 注入并精确断言。
- 不提供“忽略整张表”的开关；整表忽略等于放弃验收。
- 响应体里的 token 原文用 `then.response.ignore_fields` 按路径忽略；checker 要求路径指向响应 schema 的 `read_only` 字段（`access_token`/`refresh_token`），不是任意字段。认证 login 场景已使用该机制；`send_code` 只断言状态与 DB，避免猜测 `masked_target` 格式。
- 当前认证场景覆盖：`send_code_success`、`verify_code_unknown_target`、`verify_code_success`、`login_phone_success`、`bind_password_success`、`bind_phone_success`、`bind_email_success`、`bind_password_update`、`bind_password_enable`、`bind_password_disable`、`bind_phone_replace`、`bind_phone_enable`、`bind_phone_disable`、`bind_email_replace`、`bind_email_enable`、`bind_email_disable`、`bind_password_weak`、`bind_phone_taken`、`bind_email_taken`、`bind_phone_suspended_account`、`verify_code_mismatch`、`verify_code_expired`、`verify_code_attempts_exceeded`；`verify_code_success` 使用固定测试向量：`AUTH_VERIFICATION_SECRET=acceptance-secret`、code `123456`、HMAC-SHA256 hex `f8f0b6ad...12935`。`bind_*` 已覆盖 create/update/replace/enable/disable 成功路径、弱密码、重复手机/邮箱、封禁账号错误路径，以及 disable/replace/update 的 token 吊销；`verify_*` 已覆盖成功、未知目标、mismatch、过期、尝试次数超限。
