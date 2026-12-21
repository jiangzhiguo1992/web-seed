# ADR 0060：HTTP 输入验证、第三方服务登记、registry 去 status 与对象存储契约

> 2026-12-21 迁移说明（现行契约）：本文保留历史设计正文。现行 `data.storage` 字段为 `supported_tables`、`supported_caches`、`supported_objects`、`id_generations`；`not_supported_topologies` 已删除。对象条目不再声明 `key_prefix`、`key_column`、`filename_column`、`content_type_column`、`size_column`、`visibility_column`、`checksum_column`、`checksum_algorithm`、`min_bytes`、`allowed_content_types`、`presign`、`multipart`、`lifecycle`：所有对象类别与 attachment 共用固定元数据列映射（`object_key`/`original_name`/`content_type`/`size_bytes`/`sha256`/`visibility`，由 rules 与 checker 校验），必填 `max_bytes` 与 `allowed_types`（替代 `allowed_content_types`），可选 `url_ttl_min`（分钟，替代 `presign.max_ttl_seconds`，省略不设上限）与 `obj_expire_days`（天，替代 `lifecycle.expire_after_days`，省略不设过期限制）；SHA-256 摘要与分片上传策略由实现固定。现行字段以 [`contracts/_meta/data.storage.yaml`](../../contracts/_meta/data.storage.yaml) 为准。

> 2026-12-17 后续修订：第三方服务的 `category` 与 `alipay_verify` 已删除并改登记 `huawei_sms`；对象存储去 `key_prefix` 并增加 database/bucket 层级；`protocols/internal` 已改名并实现为 `cap.protocols.external`；本文中旧字段/旧目录描述由 [ADR 0061](0061-platform-storage-levels-third-parties-external-protocol.md) 取代。

- 状态：已采纳（2026-12-17 已实施）
- 日期：2026-12-17
- 关联：`contracts/platform/protocol/http/middleware.yaml`、`contracts/platform/versions.yaml`、`contracts/platform/registry.yaml`、`contracts/data/storage.yaml`、对应 `contracts/_meta/*.yaml`、`scripts/cmd/internal/check/{http_platform_test.go,platform_versions.go,versions_test.go,storage.go,storage_objects_test.go,clients.go}`、`scripts/cmd/versions_report/main.go`

## 背景

`platform.protocol.http.middleware` 已有 `request_validation` 描述 OpenAPI strict-server 解码与 schema 校验，但缺少“全量输入验证”的安全语义，且命名没有体现它对恶意内容的拒绝职责。`platform.versions.services` 只覆盖可部署的外部运行时引擎（PostgreSQL、Redis），支付宝身份验证与 Sentry 这类托管第三方服务无法合理归类；强行放进 `services` 会被数字引擎版本、`manifests` 与容器镜像规则扭曲。`platform.registry` 的 `clients[].status` / `modules[].status` 是实施进度，不是稳定契约，已被证明会造成无意义的同步负担。`data.storage` 只有 `tables` / `caches`，没有对象存储契约，附件的 `object_key`、`content_type`、`size_bytes`、`sha256`、`visibility`、`original_name` 等对象元数据没有存储侧的策略归属。

## 决策

### 1. 用 `validate` 替代 `request_validation`

- 中间件链中只保留一个输入验证中间件，名为 `validate`，放在进入 handler 前的最后一步（位于限流之后、任何 service / 查询 / 对象存储 I/O 之前）。不保留 `request_validation` 别名。
- 语义覆盖 path/query/header/body/form/file：按 OpenAPI strict-server 生成的 schema 校验必填、类型、长度、数值范围、枚举、pattern、数组大小与嵌套深度；拒绝未知字段、未声明 Content-Type、空字节、控制字符、CRLF 注入、路径穿越、原型污染键、伪装 MIME 与超限文件；上传文件校验大小上限与 magic bytes；失败返回 400/422（`COMMON_BAD_REQUEST` 或对应 wire 错误）。
- 在 `do_not` 中明确：输入验证不是注入防御的全部，SQL 必须参数化、输出必须按响应上下文编码，防止把 `validate` 当成 XSS/SQL 注入的唯一防线。

### 2. `platform.versions.third_parties` 与 `services` 分离

- `services` 继续只登记自建或可独立部署的外部运行时引擎（当前 `postgres`、`redis`），参与 `data.storage.supported_engines` / `supported_cache_engines` 与容器镜像 tag 对账。
- 新增顶层 `third_parties`：`{ id, description, provider, category, version, manifests }`，不要求容器镜像，避免给 SaaS 虚构容器版本。`version` 是外部 API/协议/SDK 的版本基线（数字点分版本）。
- 当前登记：`alipay_verify`（支付宝身份验证，provider `alipay`、category `identity_verification`、API 版本 `1.0`）、`sentry`（错误与性能监控，provider `sentry`、category `observability`、事件协议版本 `7`）、`huawei_obs`（华为云 OBS，provider `huawei_cloud`、category `object_storage`、OBS 3.0）。
- 新增规则 `versions-third-party`：id 唯一、version 格式、manifest 存在且提到集成 id；`data.storage.supported_object_engines` 的每个引擎必须在 `third_parties` 有同 id 且 `category: object_storage` 的条目；同一个 id 不得同时登记在 `services` 与 `third_parties`。
- `versions-report` 输出新增“第三方服务”摘要行。

### 3. 删除 `platform.registry` 的 `status`

- 从 `clients.*` 与 `modules.*` 的实例和 `_meta/platform.registry.yaml` 字段树中删除 `status`；schema 严格解析后旧字段会直接报 `schema.unknown-field`，不做兼容。
- `client-module-binding` 规则与 `clients.go` 注释同步删除 status 语义；registry 只负责身份、client↔module 绑定与契约归属索引，进度由独立的实施计划承载。

### 4. `data.storage.supported_object_engines` 与 `objects`

- 新增顶层 `supported_object_engines: [ huawei_obs ]`，默认集成华为云对象存储 OBS。它与 `supported_engines` / `supported_cache_engines` / `not_supported_topologies` 不相交；`objects` 的引擎键必须来自该集合，每个受支持对象引擎必须有 `objects.<engine>` 条目。
- 新增 `objects.<engine>.<object>` 对象契约条目，字段按通用对象存储规则扩展：
  - 权威绑定：`table`（必须是已登记权威元数据表）、`description`、`key_column`（必填，string 列）。
  - 元数据列映射：`filename_column`、`content_type_column`、`size_column`、`checksum_column`、`visibility_column`；全部必须属于 `table`，类型分别为 string/string/integer/string/integer，且不得与 `key_column` 重复列。
  - key 与内容约束：`key_prefix`（相对目录前缀、以 `/` 结尾、禁止空段/./..）、`checksum_algorithm`（必须与 `checksum_column` 同时声明）、`min_bytes`/`max_bytes`（`min <= max`）、`allowed_content_types`（MIME type/subtype 或通配白名单）。
  - 存储策略：`storage_class`（standard/infrequent_access/archive/deep_archive）、`encryption`（none/sse_obs/sse_kms/sse_c）、`versioning`（disabled/enabled/suspended）、`object_lock`（WORM）、`presign`（上传/下载/max TTL 秒）、`multipart`（threshold/part size/max parts，part_size × max_parts 必须覆盖 max_bytes）、`lifecycle`（expire/abort incomplete multipart/noncurrent version days；非当前版本字段仅 versioning enabled/suspended 时允许）。
- 当前实例：`objects.huawei_obs.attachment` 绑定 `data.tables.attachment`：
  - `object_key` → `key_column`，`original_name` → `filename_column`，`content_type` → `content_type_column`，`size_bytes` → `size_column`，`sha256` → `checksum_column`，`visibility` → `visibility_column`；
  - 策略取当前事实：`key_prefix: attachment/`、`max_bytes: 10485760`（与 `platform.configs.backend.protocols.http.limits.upload_bytes` 默认值一致）、`checksum_algorithm: sha256`、`storage_class: standard`、`encryption: sse_obs`、`versioning: disabled`、`object_lock: false`、`presign: 900/300/3600`、`multipart: 8MiB/8MiB/10000`、`lifecycle.abort_incomplete_multipart_days: 1`。
  - 对象字节由客户端预签名直传，数据库只保存 key 与元数据，不存 URL、桶凭据或真实 ACL；端点、bucket、AK/SK 仍由 `platform.env.configs[].object_storage_*` 按环境注入。
- 新增规则 `storage-object-engine`、`storage-object-fields`、`storage-object-registry`、`storage-object-policy`，覆盖引擎集合、字段白名单、列映射与策略一致性。

## 否决方案

- **把支付宝/Sentry 塞进 `services`**：会混淆“可部署运行时引擎”与“托管 SaaS 集成”，被迫维护不存在的镜像 tag，且让 `data.storage` 的引擎对账语义失真。
- **把对象存储字段平铺回 `tables` 或附件表**：对象存储的存储类别、加密、版本控制、前缀、预签名与分片策略不属于关系表物理结构，应集中在 `objects` 的对象类别契约里。
- **在 `objects` 中存真实 bucket/endpoint/凭据**：这些随环境变化，属于 `platform.env.configs[]`；`data.storage` 只保留引擎无关的对象契约与元数据表映射。
- **保留 `status` 或 `request_validation` 兼容别名**：本仓库契约要求单一真相源；保留旧字段/旧中间件名只会让消费者继续读到漂移语义。直接删除，旧结构被严格 schema 校验拒绝。

## 影响

- 新改动的契约与测试：`http_platform_test.go` 断言 `validate` 描述包含边界校验与恶意内容关键词；`versions_test.go` 覆盖 `third_parties` 字段顺序、`versions-third-party` 规则与报告摘要；新增 `storage_objects_test.go` 覆盖对象契约绑定、字段集合同步与对象规则负例；`registry` 相关测试夹具删除 status。
- `make contract-check` 会因新规则 id 未生成而失败，需运行 `make gen-rule-ids`；规则测试映射需 `make gen-rule-tests`。
- 未实现/派生项目若仍使用 `request_validation`、`status`、旧 `services` 第三方条目或旧 storage 结构，会被 schema/规则直接拒绝；不提供兼容路径。
