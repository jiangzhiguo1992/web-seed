# 错误码

> 本文件由 `contracts/plug/errors/*.yaml` + `plug/protocol/http/response.yaml` + `plug/i18n/*.yaml` 生成，禁止手改。生成命令：`make gen-errors`。

**ID**: `plug.errors`

## 协议可见错误（wire）

| code | biz_code | status | i18n | message |
|---|---|---|---|---|
| `plug.errors.base.errors.CommonBadRequest` | 10001 | 400 | `plug.i18n.base.strings.BadRequest` | 请求参数不合法 |
| `plug.errors.base.errors.CommonUnauthorized` | 10002 | 401 | `plug.i18n.base.strings.Unauthorized` | 未认证 |
| `plug.errors.base.errors.CommonForbidden` | 10003 | 403 | `plug.i18n.base.strings.Forbidden` | 无权限 |
| `plug.errors.base.errors.CommonNotFound` | 10004 | 404 | `plug.i18n.base.strings.NotFound` | 资源不存在 |
| `plug.errors.base.errors.CommonConflict` | 10005 | 409 | `plug.i18n.base.strings.Conflict` | 状态冲突 |
| `plug.errors.base.errors.CommonRateLimited` | 10006 | 429 | `plug.i18n.base.strings.RateLimited` | 请求过于频繁 |
| `plug.errors.base.errors.CommonInternal` | 10007 | 500 | `plug.i18n.base.strings.Internal` | 服务端错误 |
| `plug.errors.base.errors.CommonLoopExhausted` | 10009 | 503 | `plug.i18n.base.strings.LoopExhausted` | 循环次数超过上限，请稍后重试 |
| `plug.errors.base.errors.CommonUnavailable` | 10010 | 503 | `plug.i18n.base.strings.Unavailable` | 服务暂不可用 |
| `plug.errors.base.errors.CommonPayloadTooLarge` | 10011 | 413 | `plug.i18n.base.strings.PayloadTooLarge` | 请求体超过 {max_kb} KB 上限 |
| `plug.errors.base.errors.CommonUnsupportedMediaType` | 10012 | 415 | `plug.i18n.base.strings.UnsupportedMediaType` | 不支持的 Content-Type |
| `plug.errors.base.errors.CommonGone` | 10013 | 410 | `plug.i18n.base.strings.Gone` | 端点已移除 |
| `plug.errors.base.errors.CommonMethodNotAllowed` | 10014 | 405 | `plug.i18n.base.strings.MethodNotAllowed` | 方法不允许 |
| `plug.errors.common.errors.DictionaryNotFound` | 30001 | 404 | `plug.i18n.common.strings.Dictionary.NotFound` | 字典不存在 |
| `plug.errors.common.errors.DictionaryCodeTaken` | 30002 | 409 | `plug.i18n.common.strings.Dictionary.CodeTaken` | 字典编码已被使用 |
| `plug.errors.common.errors.DictionaryInvalid` | 30003 | 422 | `plug.i18n.common.strings.Dictionary.Invalid` | 字典字段不合法 |
| `plug.errors.common.errors.DictionaryParentInvalid` | 30004 | 422 | `plug.i18n.common.strings.Dictionary.ParentInvalid` | 父节点不存在或不可用 |
| `plug.errors.common.errors.DictionaryIllegalTransition` | 30005 | 409 | `plug.i18n.common.strings.Dictionary.IllegalTransition` | 当前状态不允许该操作 |
| `plug.errors.common.errors.DictionaryHasChildren` | 30006 | 409 | `plug.i18n.common.strings.Dictionary.HasChildren` | 字典存在子节点，不能删除 |
| `plug.errors.common.errors.AttachmentNotFound` | 30007 | 404 | `plug.i18n.common.strings.Attachment.NotFound` | 附件不存在 |
| `plug.errors.common.errors.AttachmentObjectKeyTaken` | 30008 | 409 | `plug.i18n.common.strings.Attachment.ObjectKeyTaken` | 对象 key 已被占用 |
| `plug.errors.common.errors.AttachmentOwnerInvalid` | 30009 | 422 | `plug.i18n.common.strings.Attachment.OwnerInvalid` | 附件所有者不存在或不可用 |
| `plug.errors.common.errors.AttachmentInvalid` | 30010 | 422 | `plug.i18n.common.strings.Attachment.Invalid` | 附件字段不合法 |
| `plug.errors.common.errors.AttachmentIllegalTransition` | 30011 | 409 | `plug.i18n.common.strings.Attachment.IllegalTransition` | 当前状态不允许该操作 |
| `plug.errors.common.errors.UnitNotFound` | 30012 | 404 | `plug.i18n.common.strings.Unit.NotFound` | 计量单位不存在 |
| `plug.errors.account.errors.AccountNotFound` | 60001 | 404 | `plug.i18n.account.strings.NotFound` | 账号不存在 |
| `plug.errors.account.errors.AccountNumberTaken` | 60002 | 409 | `plug.i18n.account.strings.NumberTaken` | 账号编号已被使用 |
| `plug.errors.account.errors.AccountNumberInvalid` | 60003 | 422 | `plug.i18n.account.strings.NumberInvalid` | 账号编号格式不合法 |
| `plug.errors.account.errors.AccountNicknameInvalid` | 60004 | 422 | `plug.i18n.account.strings.NicknameInvalid` | 昵称长度不合法 |
| `plug.errors.account.errors.AccountSuspended` | 60005 | 403 | `plug.i18n.account.strings.Suspended` | 账号已被封禁 |
| `plug.errors.account.errors.AccountIllegalTransition` | 60006 | 409 | `plug.i18n.account.strings.IllegalTransition` | 当前状态不允许该操作 |
| `plug.errors.account.errors.AccountAlreadyDeleted` | 60007 | 409 | `plug.i18n.account.strings.AlreadyDeleted` | 账号已删除 |
| `plug.errors.account.errors.AuthInvalidCredentials` | 60008 | 401 | `plug.i18n.account.strings.Auth.InvalidCredentials` | 账号标识或凭据不正确 |
| `plug.errors.account.errors.AuthLocked` | 60009 | 423 | `plug.i18n.account.strings.Auth.Locked` | 认证已锁定，请稍后再试 |
| `plug.errors.account.errors.AuthUsernameTaken` | 60010 | 409 | `plug.i18n.account.strings.Auth.UsernameTaken` | 登录名已被使用 |
| `plug.errors.account.errors.AuthPhoneTaken` | 60011 | 409 | `plug.i18n.account.strings.Auth.PhoneTaken` | 手机号已被绑定 |
| `plug.errors.account.errors.AuthEmailTaken` | 60012 | 409 | `plug.i18n.account.strings.Auth.EmailTaken` | 邮箱已被绑定 |
| `plug.errors.account.errors.AuthPhoneInvalid` | 60013 | 422 | `plug.i18n.account.strings.Auth.PhoneInvalid` | 手机号格式不合法 |
| `plug.errors.account.errors.AuthEmailInvalid` | 60014 | 422 | `plug.i18n.account.strings.Auth.EmailInvalid` | 邮箱格式不合法 |
| `plug.errors.account.errors.AuthWeakPassword` | 60015 | 422 | `plug.i18n.account.strings.Auth.WeakPassword` | 密码强度不足 |
| `plug.errors.account.errors.AuthVerificationInvalid` | 60016 | 422 | `plug.i18n.account.strings.Auth.VerificationInvalid` | 验证码不正确 |
| `plug.errors.account.errors.AuthVerificationExpired` | 60017 | 422 | `plug.i18n.account.strings.Auth.VerificationExpired` | 验证码已过期 |
| `plug.errors.account.errors.AuthVerificationAttemptsExceeded` | 60018 | 423 | `plug.i18n.account.strings.Auth.VerificationAttemptsExceeded` | 验证码尝试次数过多 |
| `plug.errors.account.errors.AuthVerificationTargetInvalid` | 60019 | 422 | `plug.i18n.account.strings.Auth.VerificationTargetInvalid` | 验证目标格式不合法 |
| `plug.errors.account.errors.AuthTokenInvalid` | 60020 | 401 | `plug.i18n.account.strings.Auth.TokenInvalid` | 令牌无效 |
| `plug.errors.account.errors.AuthTokenExpired` | 60021 | 401 | `plug.i18n.account.strings.Auth.TokenExpired` | 令牌已过期 |

## 前端错误（frontend）

以下错误由前端自产生并展示给用户，不进入 HTTP 协议，因此没有 biz_code/status。

| code | i18n | message |
|---|---|---|
| `plug.errors.account.errors.AccountUserIdInvalid` | `plug.i18n.account.strings.UserIdInvalid` | 关联用户 ID 格式不合法 |

## 仅后端错误（backend）

以下错误不会直接进入协议响应；边界在 `biz.protocols.http` 的 `maps_from` 或 `plug.protocol.http.response.wire_mappings` 中映射为 wire 错误，并记录内部 code 与 cause。

| code | log_level | wire | message |
|---|---|---|---|
| `plug.errors.account.errors.AccountNotifierUnavailable` | error | `plug.errors.base.errors.CommonInternal` | Account deletion notifier unavailable |
| `plug.errors.system.errors.InfraDbConstraintViolated` | error | `plug.errors.base.errors.CommonInternal` | Database constraint violated |
| `plug.errors.system.errors.InfraDbNotConfigured` | error | `plug.errors.base.errors.CommonUnavailable` | Database is not configured |
| `plug.errors.system.errors.InfraDbUnavailable` | error | `plug.errors.base.errors.CommonUnavailable` | Database is unavailable |
