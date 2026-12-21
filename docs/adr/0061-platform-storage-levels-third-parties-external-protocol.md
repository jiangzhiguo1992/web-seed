# ADR 0061：对象存储契约复查、database/bucket 层级、三方服务调整与外部协议契约

> 2026-12-21 迁移说明（现行契约）：本文保留历史设计正文。`supported_object_engines` 已更名为 `supported_objects`（`supported_engines`/`supported_cache_engines` 分别更名为 `supported_tables`/`supported_caches`）；`presign`、`multipart`、`lifecycle` 已移除，改由可选 `url_ttl_min`（分钟）与 `obj_expire_days`（天）表达签名 URL 上限和对象过期，省略即不设限；`allowed_content_types` 更名为必填 `allowed_types`；`max_bytes` 为必填；逐桶 `key_column`/`filename_column`/`content_type_column`/`size_column`/`visibility_column`/`checksum_column`、`checksum_algorithm` 与 `min_bytes` 已移除，所有对象类别共用与 attachment 一致的固定元数据列映射（`object_key`/`original_name`/`content_type`/`size_bytes`/`sha256`/`visibility`）。现行字段以 [`contracts/_meta/data.storage.yaml`](../../contracts/_meta/data.storage.yaml) 为准。

- 状态：已采纳（2026-12-17 已实施）
- 日期：2026-12-17
- 关联：`contracts/_meta/data.storage.yaml`、`contracts/data/storage.yaml`、`contracts/_meta/platform.versions.yaml`、`contracts/platform/versions.yaml`、`contracts/_meta/cap.protocols.external.yaml`、`contracts/capabilities/protocols/external/huawei_sms.yaml`、`scripts/cmd/internal/check/{storage.go,platform_versions.go,services.go,external_protocol.go}`、`scripts/cmd/internal/contractid/contractid.go`、`scripts/cmd/{gen_db,gen_model,gen_graph}/main.go`、`scripts/cmd/internal/graph/storage.go`、`scripts/cmd/internal/acceptance/pg.go`、`apps/web/admin/e2e/db.ts`

## 背景与复查结论

ADR 0060 把对象存储契约放进了 `data.storage.objects`，但在复查中发现：

1. `key_prefix` 与对象契约 ID 语义重叠：对象契约 ID（如 `attachment`）本身就是对象类别与 key 前缀（`attachment/`），继续保留可独立配置的 `key_prefix` 会产生第二真相源与漂移。
2. 契约无法表达“对象属于哪个 bucket / 表属于哪个 database”：`tables.<engine>` 与 `objects.<engine>` 都只有一层，缺少 database 与 bucket 这两个真实寻址维度。
3. `presign` 只校验了 max_ttl 不大于已有 TTL，但没有要求声明任何 upload/download TTL 时必须声明 max_ttl_seconds；`multipart` 只校验了最大可覆盖字节数，没有约束 threshold 与 max_bytes / part_size 的关系；嵌套策略对象的未知字段只在 _meta 校验中拦截，直接调用 checker 单测时没有兜底。
4. `third_parties.category` 没有独立消费者：object engine 与 third party 通过同 id 对账即可，category 只是冗余标签；同时支付宝身份验证不是当前默认集成，华为云短信才是验证码业务需要的三方服务。
5. `contracts/capabilities/protocols/internal` 的“internal”语义不对：它实际表达的是**出站调用/引入**的外部协议（外部微服务 RPC、三方云 SMS API），而非本项目内部实现。目录与契约类型应改为 external，并把它做成可被 check 的完整契约类型。

## 决策

### 1. 对象存储契约复查（字段边界与校验覆盖）

- 删除 `objects` 条目的 `key_prefix`；对象契约 ID 同时是对象 key 前缀 `<object>/`。checker 的 `storageObjectFields`、_meta、实例、测试与文档同步清理，旧字段直接报 `storage-object-fields`。
- `presign`：声明 `upload_ttl_seconds` 或 `download_ttl_seconds` 时必须声明 `max_ttl_seconds`，且 max 不得小于 upload/download；新增嵌套未知字段校验 `storage-object-fields`。
- `multipart`：`threshold_bytes` 不得大于 `max_bytes`、不得小于 `part_size_bytes`；三值均声明时 `part_size_bytes * max_parts >= max_bytes`；新增嵌套未知字段校验。
- `lifecycle`：`expire_after_days` / `abort_incomplete_multipart_days` / `noncurrent_version_after_days` 均必须 >= 1，非当前版本只在 versioning=enabled/suspended 时允许；新增嵌套未知字段校验。
- `objects` bucket 名必须符合 `^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`（3-63 位），对象契约 ID 必须 snake_case；`storage-object-engine`、`storage-object-policy` 规则文本同步收紧。
- 保留 `storage_class`、`encryption`、`versioning`、`object_lock`、`min_bytes`/`max_bytes`、`allowed_content_types`、`checksum_algorithm` 与列映射的方向性约束（string/integer 类型、同一表、列不复用）。

### 2. `data.storage` 增加 database / bucket 层级

- `tables` 从 `engine -> table-id -> entry` 改为 `engine -> database -> table-id -> entry`：当前为 `tables.postgres.webseed.*`；表条目 ID 变为 `data.storage.tables.<engine>.<database>.<id>`。归档条目、`archive_of`、`id_generation`、`description` 规则不变，但归档源表与归档表必须属于同一 database（archive 表 key 在 database 层内唯一）。同一个逻辑表仍只能在全部 engine/database 中登记一次，不允许通过 database 分片复制。
- `objects` 从 `engine -> object-id -> entry` 改为 `engine -> bucket -> object-id -> entry`：当前为 `objects.huawei_obs.webseed.attachment` 与 `objects.huawei_obs.webseed-staging.attachment`；对象条目 ID 变为 `data.storage.objects.<engine>.<bucket>.<object>`。同一 `(engine,bucket)` 内一个表只允许一个对象类别；不同 bucket 可复用同一表与同一策略。
- `caches` 不在本次范围内，仍为 `engine -> key -> entry`。
- 同步改造：`contractid.StorageTableID(engine,database,id)` / `SplitStorageTable` 返回 engine/database/id；checker `loadStorageTableIndex`、`checkStorage`、`storageEntry`、归档解析、`storageDescriptionNodes`；`gen_db.loadEngineTables`、`gen_model.loadStorageRefs`、`graph.loadStorageRefs` / `loadStorageCRUDRefs` / `storageNormalEntries`；`acceptance.LoadTableNames` 的嵌套结构；`apps/web/admin/e2e/db.ts` 的 table names；全仓所有 `data.storage.tables.postgres.*` 引用统一改为 `.postgres.webseed.*`；`_meta/data.{tables,entities,queries}.yaml` 中引用正则同步为四段 storage 表 ID。
- 不保留旧的两段表 ID / 三段对象 ID 兼容（旧结构会被 schema/pattern/查找索引直接拒绝）。

### 3. `platform.versions.third_parties` 去 category、去支付宝验证、加华为云短信

- 删除 `category` 字段（_meta、checker、测试、文档），`supported_object_engines` 只要求同 id 在 `third_parties` 登记，不再要求 `category: object_storage`。
- 删除 `alipay_verify` 条目；新增 `huawei_sms`：`provider: huawei_cloud`、`version: "1"`（batchSendSms v1）、`manifests` 包含 `contracts/capabilities/protocols/external/huawei_sms.yaml`、本文件与架构文档。保留 `sentry`（version 7 事件协议）与 `huawei_obs`（OBS 3.0）。
- `versions-third-party` 校验仍保留：id 唯一、version 数字点分、manifest 存在且提到 id、object engine 必须在 third_parties、不得同时登记 services。

### 4. `protocols/internal` → `protocols/external`，新增外部协议契约类型

- 目录重命名为 `contracts/capabilities/protocols/external/`；协议前缀、service step 的 `protocol` pattern、checker 的协议校验、registry 扫描跳过路径与测试全部同步为 `cap.protocols.external.*` / `/protocols/external/`。不再接受 `cap.protocols.internal.*`。
- 新增契约类型 `cap.protocols.external`（`_meta/cap.protocols.external.yaml`）：
  - 顶层：`id`、`summary`、`owner_module`、`schema_version`、`stability`、`do_not`、`transport`（protocol/method/endpoint/content_type/response_content_type/idempotent）、`auth`（scheme/description/signing/headers/credentials）、`operations`、`constraints`。
  - operation：`id`、`summary`、可选 `method`、`request.fields`、`response.fields`、`errors`（code/status/retryable/description）。wire name 保留原样（如 `templateId`），类型限定 `_types` 标量/自定义/`list<标量>`；`constraints` 声明编码、长度、号码上限、鉴权时效、回调与重试等不可机验的对接规则。
  - 不写 `owner_client`，不进入 `cap.http_route`、OpenAPI 或 `platform.registry` 的 protocol 清单（registry 扫描跳过 `/protocols/external/`）。
- checker 新增 `checkExternalProtocols`：validateDoc、字段顺序、target 文件名/id 派生、stability、operation id 唯一、注册 `externalProtocolOps`。service step `kind: protocol` 必须指向 `cap.protocols.external.<file>.operations.<id>` 且该 operation 已声明（存在性错误走 `service-ref`）。
- 在 `contracts/capabilities/protocols/external/huawei_sms.yaml` 定义华为云短信协议：`POST https://smsapi.{region}.myhuaweicloud.com:443/sms/batchSendSms/v1`、`application/x-www-form-urlencoded`、X-WSSE `Authorization`/`X-WSSE`、`PasswordDigest = Base64(SHA256(Nonce + Created + app_secret))`、`from/to/templateId/templateParas/statusCallback/extend/signature` 请求字段、`code/description/result` 响应字段、主要结果码与 9 条对接约束（URL 编码、500 号码上限、模板校验、24 小时/15 分钟时效差异说明、smsMsgId 对账、幂等性等）。凭据只登记 `HUAWEI_SMS_APP_KEY` / `HUAWEI_SMS_APP_SECRET` / `HUAWEI_SMS_REGION` 环境变量占位。
- 新增 `contracts/index.yaml` 登记 `cap.protocols.external.huawei_sms` 与 `cap.protocols.external` tested gate；`external_protocol_test.go` 提供契约存在与负例（id 错配、重复 operation）覆盖。

## 否决方案

- **保留 `key_prefix` 作为 bucket 内额外前缀**：对象契约 ID 已经是类别名，再加前缀形成双真相；若未来需要多级目录，应把契约 ID 设计成新的对象类别或通过 `purpose` 字段表达，而不是重新引入自由前缀。
- **在 table 条目内写 `database` 字段而非嵌套 key**：同一数据库下多表重复写 database，寻址 ID 无法稳定表达“引擎+库+表”；嵌套层与 `tables.<engine>.<database>.<id>` 全路径一致，方便所有引用方。
- **对象键只加 bucket 字段而非 bucket 层**：bucket 是对象存储的物理隔离与访问策略边界，作为 map 层可与引擎、对象类别组成稳定全路径，避免同表跨 bucket 时历史引用歧义。
- **保留 `third_parties.category` 或支付宝条目**：category 没有行为消费者；保留会迫使维护无用枚举值；支付宝验证当前无调用方，删除并等真正引入时用同样结构补回。
- **继续叫 `internal` 或只改目录不建契约类型**：名称误导且无法机器校验；新 external 类型 + operation 存在性校验能把“外部协议可被引用、可被审查、可被对接”落地。

## 影响

- 全仓 storage 引用、生成物与测试需使用新的表/对象 ID；`make gen` 会重新生成 scenarios/DB/model 等投影（生成结果不含对象存储 DDL）。
- 新增规则 id：`external-protocol`、`storage-object-*` 文本调整；需要 `make gen-rule-ids` / `make gen-rule-tests`。
- 旧 `cap.protocols.internal.*`、旧 two-level storage 表 ID、`key_prefix`、`category`、`alipay_verify` 均不再被契约/checker/schema 接受。
