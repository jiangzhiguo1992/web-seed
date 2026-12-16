# RBAC 总览

> 本文件由 `make gen-rbac` 生成，禁止手改。来源：`contracts/platform/rbac.yaml`。
> 权限点目录是唯一授权词表；权限由三类载体声明，并以 `requirements.actions` / `requirements.protocols` / `requirements.services` 三组做双向索引。
> `permissions[].used_by` 是引用该权限的 requirements 条目全限定 ID 集合，由 `gen-graph` 写入，禁止手改。

## 统计

| 维度 | 数量 |
|---|---:|
| permissions | 14 |
| requirements.actions | 1 |
| requirements.protocols | 31 |
| requirements.services | 1 |

| 权限类型 | permissions |
|---|---:|
| create | 4 |
| delete | 3 |
| read | 4 |
| update | 3 |

## 权限点

| id | resource | action | description | used_by |
|---|---|---|---|---|
| dictionary_create | dictionary | create | 创建字典 | platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary.post |
| dictionary_read | dictionary | read | 查看字典 | platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary.get<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/code/{code}.get<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.get<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/children.get |
| dictionary_update | dictionary | update | 修改字典（含导入、移动、启停） | platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/import.post<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.patch<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/move.post<br>platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/status.post |
| dictionary_delete | dictionary | delete | 删除字典 | platform.rbac.requirements.protocols.cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.delete |
| attachment_create | attachment | create | 上传附件（创建） | platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment.post |
| attachment_read | attachment | read | 查看与下载附件 | platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment.get<br>platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.get<br>platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/download.get |
| attachment_update | attachment | update | 完成或标记附件上传 | platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/complete.post<br>platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/fail.post |
| attachment_delete | attachment | delete | 删除附件 | platform.rbac.requirements.protocols.cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.delete |
| unit_read | unit | read | 查看计量单位 | platform.rbac.requirements.protocols.cap.protocols.http.unit.paths.admin.v1.unit.get<br>platform.rbac.requirements.protocols.cap.protocols.http.unit.paths.admin.v1.unit/{code}.get<br>platform.rbac.requirements.protocols.cap.protocols.http.unit.paths.admin.v1.unit/{id}/children.get |
| audit_create | audit | create | 上报审计事件 | platform.rbac.requirements.protocols.cap.protocols.http.audit.paths.admin.v1.audit/report.post |
| account_create | account | create | 创建账号 | platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account.post |
| account_read | account | read | 查看账号 | platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account.get<br>platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account/{id}.get |
| account_update | account | update | 修改账号（含激活、封禁、绑定认证） | platform.rbac.requirements.actions.feature.pages.account_list.actions.activate.steps.require_permission<br>platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account/{id}.patch<br>platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account/{id}/activate.post<br>platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account/{id}/suspend.post<br>platform.rbac.requirements.protocols.cap.protocols.http.auth.paths.admin.v1.auth/bind/email.post<br>platform.rbac.requirements.protocols.cap.protocols.http.auth.paths.admin.v1.auth/bind/password.post<br>platform.rbac.requirements.protocols.cap.protocols.http.auth.paths.admin.v1.auth/bind/phone.post<br>platform.rbac.requirements.services.cap.services.account.services.update.steps.require_permission |
| account_delete | account | delete | 删除账号 | platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account/{id}.delete |

## requirements.actions

| action | permissions |
|---|---|
| `feature.pages.account_list.actions.activate.steps.require_permission` | platform.rbac.permissions.account_update |

## requirements.protocols

| protocol | permissions |
|---|---|
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary.get` | platform.rbac.permissions.dictionary_read |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary.post` | platform.rbac.permissions.dictionary_create |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/code/{code}.get` | platform.rbac.permissions.dictionary_read |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/import.post` | platform.rbac.permissions.dictionary_update |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.get` | platform.rbac.permissions.dictionary_read |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.patch` | platform.rbac.permissions.dictionary_update |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}.delete` | platform.rbac.permissions.dictionary_delete |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/children.get` | platform.rbac.permissions.dictionary_read |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/move.post` | platform.rbac.permissions.dictionary_update |
| `cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/status.post` | platform.rbac.permissions.dictionary_update |
| `cap.protocols.http.attachment.paths.admin.v1.attachment.get` | platform.rbac.permissions.attachment_read |
| `cap.protocols.http.attachment.paths.admin.v1.attachment.post` | platform.rbac.permissions.attachment_create |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.get` | platform.rbac.permissions.attachment_read |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.delete` | platform.rbac.permissions.attachment_delete |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/complete.post` | platform.rbac.permissions.attachment_update |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/download.get` | platform.rbac.permissions.attachment_read |
| `cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/fail.post` | platform.rbac.permissions.attachment_update |
| `cap.protocols.http.unit.paths.admin.v1.unit.get` | platform.rbac.permissions.unit_read |
| `cap.protocols.http.unit.paths.admin.v1.unit/{code}.get` | platform.rbac.permissions.unit_read |
| `cap.protocols.http.unit.paths.admin.v1.unit/{id}/children.get` | platform.rbac.permissions.unit_read |
| `cap.protocols.http.audit.paths.admin.v1.audit/report.post` | platform.rbac.permissions.audit_create |
| `cap.protocols.http.account.paths.admin.v1.account.get` | platform.rbac.permissions.account_read |
| `cap.protocols.http.account.paths.admin.v1.account.post` | platform.rbac.permissions.account_create |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.get` | platform.rbac.permissions.account_read |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.patch` | platform.rbac.permissions.account_update |
| `cap.protocols.http.account.paths.admin.v1.account/{id}.delete` | platform.rbac.permissions.account_delete |
| `cap.protocols.http.account.paths.admin.v1.account/{id}/activate.post` | platform.rbac.permissions.account_update |
| `cap.protocols.http.account.paths.admin.v1.account/{id}/suspend.post` | platform.rbac.permissions.account_update |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/email.post` | platform.rbac.permissions.account_update |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/password.post` | platform.rbac.permissions.account_update |
| `cap.protocols.http.auth.paths.admin.v1.auth/bind/phone.post` | platform.rbac.permissions.account_update |

## requirements.services

| service | permissions |
|---|---|
| `cap.services.account.services.update.steps.require_permission` | platform.rbac.permissions.account_update |
