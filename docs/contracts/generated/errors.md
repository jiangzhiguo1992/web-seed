# 错误码

> 本文件由 `contracts/platform/errors/*.yaml` + `platform/protocol/http/response.yaml` + `platform/i18n/*.yaml` 生成，禁止手改。生成命令：`make gen-errors`。

**ID**: `platform.errors`

## 协议可见错误（wire）

| code | biz_code | status | i18n | message |
|---|---|---|---|---|
| `platform.errors.base.errors.COMMON_BAD_REQUEST` | 10001 | 400 | `platform.i18n.base.strings.bad_request` | 请求参数不合法 |
| `platform.errors.base.errors.COMMON_UNAUTHORIZED` | 10002 | 401 | `platform.i18n.base.strings.unauthorized` | 未认证 |
| `platform.errors.base.errors.COMMON_FORBIDDEN` | 10003 | 403 | `platform.i18n.base.strings.forbidden` | 无权限 |
| `platform.errors.base.errors.COMMON_NOT_FOUND` | 10004 | 404 | `platform.i18n.base.strings.not_found` | 资源不存在 |
| `platform.errors.base.errors.COMMON_CONFLICT` | 10005 | 409 | `platform.i18n.base.strings.conflict` | 状态冲突 |
| `platform.errors.base.errors.COMMON_RATE_LIMITED` | 10006 | 429 | `platform.i18n.base.strings.rate_limited` | 请求过于频繁 |
| `platform.errors.base.errors.COMMON_INTERNAL` | 10007 | 500 | `platform.i18n.base.strings.internal` | 服务端错误 |
| `platform.errors.base.errors.COMMON_LOOP_EXHAUSTED` | 10009 | 503 | `platform.i18n.base.strings.loop_exhausted` | 循环次数超过上限，请稍后重试 |
| `platform.errors.base.errors.COMMON_UNAVAILABLE` | 10010 | 503 | `platform.i18n.base.strings.unavailable` | 服务暂不可用 |
| `platform.errors.base.errors.COMMON_PAYLOAD_TOO_LARGE` | 10011 | 413 | `platform.i18n.base.strings.payload_too_large` | 请求体超过 {max_kb} KB 上限 |
| `platform.errors.base.errors.COMMON_UNSUPPORTED_MEDIA_TYPE` | 10012 | 415 | `platform.i18n.base.strings.unsupported_media_type` | 不支持的 Content-Type |
| `platform.errors.base.errors.COMMON_GONE` | 10013 | 410 | `platform.i18n.base.strings.gone` | 端点已移除 |
| `platform.errors.base.errors.COMMON_METHOD_NOT_ALLOWED` | 10014 | 405 | `platform.i18n.base.strings.method_not_allowed` | 方法不允许 |
| `platform.errors.common.errors.DICTIONARY_NOT_FOUND` | 30001 | 404 | `platform.i18n.common.strings.dictionary.not_found` | 字典不存在 |
| `platform.errors.common.errors.DICTIONARY_CODE_TAKEN` | 30002 | 409 | `platform.i18n.common.strings.dictionary.code_taken` | 字典编码已被使用 |
| `platform.errors.common.errors.DICTIONARY_INVALID` | 30003 | 422 | `platform.i18n.common.strings.dictionary.invalid` | 字典字段不合法 |
| `platform.errors.common.errors.DICTIONARY_PARENT_INVALID` | 30004 | 422 | `platform.i18n.common.strings.dictionary.parent_invalid` | 父节点不存在或不可用 |
| `platform.errors.common.errors.DICTIONARY_ILLEGAL_TRANSITION` | 30005 | 409 | `platform.i18n.common.strings.dictionary.illegal_transition` | 当前状态不允许该操作 |
| `platform.errors.common.errors.DICTIONARY_HAS_CHILDREN` | 30006 | 409 | `platform.i18n.common.strings.dictionary.has_children` | 字典存在子节点，不能删除 |
| `platform.errors.common.errors.ATTACHMENT_NOT_FOUND` | 30007 | 404 | `platform.i18n.common.strings.attachment.not_found` | 附件不存在 |
| `platform.errors.common.errors.ATTACHMENT_OBJECT_KEY_TAKEN` | 30008 | 409 | `platform.i18n.common.strings.attachment.object_key_taken` | 对象 key 已被占用 |
| `platform.errors.common.errors.ATTACHMENT_OWNER_INVALID` | 30009 | 422 | `platform.i18n.common.strings.attachment.owner_invalid` | 附件所有者不存在或不可用 |
| `platform.errors.common.errors.ATTACHMENT_INVALID` | 30010 | 422 | `platform.i18n.common.strings.attachment.invalid` | 附件字段不合法 |
| `platform.errors.common.errors.ATTACHMENT_ILLEGAL_TRANSITION` | 30011 | 409 | `platform.i18n.common.strings.attachment.illegal_transition` | 当前状态不允许该操作 |
| `platform.errors.common.errors.UNIT_NOT_FOUND` | 30012 | 404 | `platform.i18n.common.strings.unit.not_found` | 计量单位不存在 |
| `platform.errors.account.errors.ACCOUNT_NOT_FOUND` | 60001 | 404 | `platform.i18n.account.strings.not_found` | 账号不存在 |
| `platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN` | 60002 | 409 | `platform.i18n.account.strings.number_taken` | 账号编号已被使用 |
| `platform.errors.account.errors.ACCOUNT_NUMBER_INVALID` | 60003 | 422 | `platform.i18n.account.strings.number_invalid` | 账号编号格式不合法 |
| `platform.errors.account.errors.ACCOUNT_NICKNAME_INVALID` | 60004 | 422 | `platform.i18n.account.strings.nickname_invalid` | 昵称长度不合法 |
| `platform.errors.account.errors.ACCOUNT_SUSPENDED` | 60005 | 403 | `platform.i18n.account.strings.suspended` | 账号已被封禁 |
| `platform.errors.account.errors.ACCOUNT_ILLEGAL_TRANSITION` | 60006 | 409 | `platform.i18n.account.strings.illegal_transition` | 当前状态不允许该操作 |
| `platform.errors.account.errors.ACCOUNT_ALREADY_DELETED` | 60007 | 409 | `platform.i18n.account.strings.already_deleted` | 账号已删除 |
| `platform.errors.account.errors.AUTH_INVALID_CREDENTIALS` | 60008 | 401 | `platform.i18n.account.strings.auth.invalid_credentials` | 账号标识或凭据不正确 |
| `platform.errors.account.errors.AUTH_LOCKED` | 60009 | 423 | `platform.i18n.account.strings.auth.locked` | 认证已锁定，请稍后再试 |
| `platform.errors.account.errors.AUTH_USERNAME_TAKEN` | 60010 | 409 | `platform.i18n.account.strings.auth.username_taken` | 登录名已被使用 |
| `platform.errors.account.errors.AUTH_PHONE_TAKEN` | 60011 | 409 | `platform.i18n.account.strings.auth.phone_taken` | 手机号已被绑定 |
| `platform.errors.account.errors.AUTH_EMAIL_TAKEN` | 60012 | 409 | `platform.i18n.account.strings.auth.email_taken` | 邮箱已被绑定 |
| `platform.errors.account.errors.AUTH_PHONE_INVALID` | 60013 | 422 | `platform.i18n.account.strings.auth.phone_invalid` | 手机号格式不合法 |
| `platform.errors.account.errors.AUTH_EMAIL_INVALID` | 60014 | 422 | `platform.i18n.account.strings.auth.email_invalid` | 邮箱格式不合法 |
| `platform.errors.account.errors.AUTH_WEAK_PASSWORD` | 60015 | 422 | `platform.i18n.account.strings.auth.weak_password` | 密码强度不足 |
| `platform.errors.account.errors.AUTH_VERIFICATION_INVALID` | 60016 | 422 | `platform.i18n.account.strings.auth.verification_invalid` | 验证码不正确 |
| `platform.errors.account.errors.AUTH_VERIFICATION_EXPIRED` | 60017 | 422 | `platform.i18n.account.strings.auth.verification_expired` | 验证码已过期 |
| `platform.errors.account.errors.AUTH_VERIFICATION_ATTEMPTS_EXCEEDED` | 60018 | 423 | `platform.i18n.account.strings.auth.verification_attempts_exceeded` | 验证码尝试次数过多 |
| `platform.errors.account.errors.AUTH_VERIFICATION_TARGET_INVALID` | 60019 | 422 | `platform.i18n.account.strings.auth.verification_target_invalid` | 验证目标格式不合法 |
| `platform.errors.account.errors.AUTH_TOKEN_INVALID` | 60020 | 401 | `platform.i18n.account.strings.auth.token_invalid` | 令牌无效 |
| `platform.errors.account.errors.AUTH_TOKEN_EXPIRED` | 60021 | 401 | `platform.i18n.account.strings.auth.token_expired` | 令牌已过期 |

## 前端错误（frontend）

以下错误由前端自产生并展示给用户，不进入 HTTP 协议，因此没有 biz_code/status。

| code | i18n | message |
|---|---|---|
| `platform.errors.account.errors.ACCOUNT_USER_ID_INVALID` | `platform.i18n.account.strings.user_id_invalid` | 关联用户 ID 格式不合法 |

## 仅后端错误（backend）

以下错误不会直接进入协议响应；边界在 `cap.protocols.http` 的 `maps_from` 或 `platform.protocol.http.response.wire_mappings` 中映射为 wire 错误，并记录内部 code 与 cause。

| code | log_level | wire | message |
|---|---|---|---|
| `platform.errors.account.errors.ACCOUNT_NOTIFIER_UNAVAILABLE` | error | `platform.errors.base.errors.COMMON_INTERNAL` | Account deletion notifier unavailable |
| `platform.errors.system.errors.INFRA_DB_CONSTRAINT_VIOLATED` | error | `platform.errors.base.errors.COMMON_INTERNAL` | Database constraint violated |
| `platform.errors.system.errors.INFRA_DB_NOT_CONFIGURED` | error | `platform.errors.base.errors.COMMON_UNAVAILABLE` | Database is not configured |
| `platform.errors.system.errors.INFRA_DB_UNAVAILABLE` | error | `platform.errors.base.errors.COMMON_UNAVAILABLE` | Database is unavailable |
