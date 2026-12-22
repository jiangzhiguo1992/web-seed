# RBAC 总览

> 本文件由 `make gen-rbac` 生成，禁止手改。来源：`contracts/platform/rbac.yaml`。
> 权限点目录是唯一授权词表；权限由三类载体声明，并以 `requirements.actions` / `requirements.protocols` / `requirements.services` 三组做双向索引。
> `permissions[].used_count` 是引用该权限的 requirements 条目引用次数，由 `gen-graph` 统计写回，禁止手改。

## 统计

| 维度 | 数量 |
|---|---:|
| permissions | 14 |
| requirements.actions | 0 |
| requirements.protocols | 31 |
| requirements.services | 1 |

| 权限类型 | permissions |
|---|---:|
| create | 4 |
| delete | 3 |
| read | 4 |
| update | 3 |

## 权限点

| id | resource | action | description | used_count |
|---|---|---|---|---:|
| dictionaryCreate | dictionary | create | 创建字典 | 1 |
| dictionaryRead | dictionary | read | 查看字典 | 4 |
| dictionaryUpdate | dictionary | update | 修改字典（含导入、移动、启停） | 4 |
| dictionaryDelete | dictionary | delete | 删除字典 | 1 |
| attachmentCreate | attachment | create | 上传附件（创建） | 1 |
| attachmentRead | attachment | read | 查看与下载附件 | 3 |
| attachmentUpdate | attachment | update | 完成或标记附件上传 | 2 |
| attachmentDelete | attachment | delete | 删除附件 | 1 |
| unitRead | unit | read | 查看计量单位 | 3 |
| auditCreate | audit | create | 上报审计事件 | 1 |
| accountCreate | account | create | 创建账号 | 1 |
| accountRead | account | read | 查看账号 | 2 |
| accountUpdate | account | update | 修改账号（含激活、封禁、绑定认证） | 8 |
| accountDelete | account | delete | 删除账号 | 1 |

## requirements.actions

| action | permissions |
|---|---|

## requirements.protocols

| protocol | permissions |
|---|---|
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary.get` | platform.rbac.permissions.dictionaryRead |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary.post` | platform.rbac.permissions.dictionaryCreate |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/code/{code}.get` | platform.rbac.permissions.dictionaryRead |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/import.post` | platform.rbac.permissions.dictionaryUpdate |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.get` | platform.rbac.permissions.dictionaryRead |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.put` | platform.rbac.permissions.dictionaryUpdate |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.delete` | platform.rbac.permissions.dictionaryDelete |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/children.get` | platform.rbac.permissions.dictionaryRead |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/move.post` | platform.rbac.permissions.dictionaryUpdate |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/status.post` | platform.rbac.permissions.dictionaryUpdate |
| `cap.protocols.http.attachment.paths.admin.v1.attachment.get` | platform.rbac.permissions.attachmentRead |
| `cap.protocols.http.attachment.paths.admin.v1.attachment.post` | platform.rbac.permissions.attachmentCreate |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.get` | platform.rbac.permissions.attachmentRead |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.delete` | platform.rbac.permissions.attachmentDelete |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/complete.post` | platform.rbac.permissions.attachmentUpdate |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/download.get` | platform.rbac.permissions.attachmentRead |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/fail.post` | platform.rbac.permissions.attachmentUpdate |
| `cap.protocols.http.unit.paths.admin.v1.unit.get` | platform.rbac.permissions.unitRead |
| `cap.protocols.http.unit.paths.admin.v1.unit/{code}.get` | platform.rbac.permissions.unitRead |
| `cap.protocols.http.unit.paths.admin.v1.unit/{id}/children.get` | platform.rbac.permissions.unitRead |
| `cap.protocols.http.audit.paths.admin.v1.audit/report.post` | platform.rbac.permissions.auditCreate |
| `cap.protocols.http.account.paths.admin.v1.account.get` | platform.rbac.permissions.accountRead |
| `cap.protocols.http.account.paths.admin.v1.account.post` | platform.rbac.permissions.accountCreate |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.get` | platform.rbac.permissions.accountRead |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.put` | platform.rbac.permissions.accountUpdate |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.delete` | platform.rbac.permissions.accountDelete |
| `cap.protocols.http.account.paths.admin.v1.account/{id}/activate.post` | platform.rbac.permissions.accountUpdate |
| `cap.protocols.http.account.paths.admin.v1.account/{id}/suspend.post` | platform.rbac.permissions.accountUpdate |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/email.post` | platform.rbac.permissions.accountUpdate |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/password.post` | platform.rbac.permissions.accountUpdate |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/phone.post` | platform.rbac.permissions.accountUpdate |

## requirements.services

| service | permissions |
|---|---|
| `cap.services.account.services.Update.steps.getAccount` | platform.rbac.permissions.accountUpdate |
