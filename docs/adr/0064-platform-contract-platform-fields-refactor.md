# 0064 平台契约字段彻底改造：引用对账、头枚举、前后端环境与镜像归属

- 状态：Accepted（2026-12-21 已实施）
- 日期：2026-12-21
- 关联：`contracts/_meta/platform.{i18n,protocol.http.request,protocol.http.response,access,configs,env,logs,registry,versions}.yaml`、`contracts/platform/**`、`scripts/cmd/internal/check/**`、`scripts/cmd/internal/graph/**`、`scripts/cmd/internal/spec/policy.go`、`scripts/cmd/gen_{config,env}/**`
- 原则：不保留旧字段别名、兼容分支或双写；所有约束同时进入 `_meta` 与 checker/生成器测试。

## 决策

1. **i18n 格式引用可对账**：`formats[].name` 改为 `formats[].id`；`strings.params[].format` 只能写 `formats.<id>`（meta 用 pattern 约束，checker 解析时刻意保留前缀并拒绝悬空/错 kind）。`formats[].used_by` 必填、`min_items: 1`，值是 strings 全路径 ID 列表；`i18n-formats` 双向对账：`used_by` 不得引用不存在的 string 或未引用该格式的 string，实际引用必须全部出现在 `used_by`，没有任何 strings 引用的格式直接报错。按新约束删除未被引用的 12 个 format，当前只保留被 `payload_too_large.max_kb` 使用的 `formats.integer`（后续需要格式时须同时新增 strings 引用与 `used_by`）。
2. **HTTP 头位置分析**：
   - `Host` 是 HTTP/1.1 必填请求头、HTTP/2/3 由 `:authority` 表达，由 HTTP 客户端/传输层根据目标 URI 生成，浏览器 Fetch 禁止脚本改写；它不是安全策略禁用头，也不是 API operation 可声明的业务头。因此从 `forbidden` 移到 `transport`，语义为“传输层/运行时生成，禁止出现在 operation 与 headers”。
   - `User-Agent` 由浏览器/HTTP 运行时自动设置，通常不可由 Fetch 稳定声明；服务端可作为审计可选字段 `user_agent` 读取，但不应要求每个 HTTP operation 把它写成业务入参。因此也归入 `transport`，而不是作为 `source: client` 的 operation 头。`forbidden` 只保留 Cookie、Set-Cookie、X-Forwarded-* 等安全/策略禁止头。
   - checker 强校验 Host 与 User-Agent 必须在 `transport`、不得在 `forbidden`、不得在 `headers`，防止位置回退。
3. **HTTP 头 enum 与双向对账**：请求 `headers[Content-Type].enum` 必须等于 `header_values.content-types[].value` 集合；请求 `headers[Accept].enum` 必须等于 `header_values.accepts[].value` 集合；响应 `headers[Content-Type].enum` 必须等于 `header_values.content-types` 中 `kind` 非 `form`/`multipart` 的 value 集合（请求专属表单/多部分类型不能成为响应头枚举）。checker 对 enum 缺失、重复、悬空（enum 值不在 header_values）与遗漏（header_values 值不在 enum）双向报错。`cap.protocols.http` 的请求 Content-Type/Accept 与响应 Content-Type 的 `value` 只能取自平台对应 enum（不再直接查 header_values），同时保留与 body.kind 的 kind 一致性及 Accept → response_content_types 映射校验。
4. **access 结构**：`storage.records` 改为根字段 `records` 下的 `fields`：`records.fields.backend/frontend` 承载 required/optional/forbidden；`tables` 改挂 `records.tables`（生成字段 `used_by` 的写回位置同步移动）。checker 错误路径、gen-graph 写回逻辑与测试全部改用新路径。`limits[].count` 与 `window_seconds` 去掉 `min: 1`，checker 只要求整数、不拒绝 0 或负数。`auths` 由自由 map 改为显式 object 且必须有 `http` 字段（目前只实现 http）；`auths.http` 的 list 元素必须匹配 `^cap\.protocols\.http\..*\.paths\....$` 的具体 operation 模式，checker 继续与 `cap.routes.http` 的 `auth=Bearer` 集合双向精确对账。
5. **configs 与 env**：`platform.configs.backend/frontend` 每个参数项 `name` 改为 `id`，参数全路径变为 `platform.configs.<域>.<组>.<id>`，gen-config/gen-env/gen-graph 与 checker 同步读取 `id`。`platform.env` 删除 `configs`：原内容不改值改为 `backend[]`（每项 `name`→`id`）；新增 `frontend[]`，环境 `id` 与 backend 一一对应，字段按前端运行期实际需要收敛为 `id`、`description`、`api_base_url`（API 客户端基地址）、`web_base_url`（页面公开基地址/回跳外链）、`debug`（调试输出与开发工具开关）。`environment-shape` 校验两端 id 唯一且集合相等、backend 的 https 约束，以及 frontend 的 api/base URL 必须与同 id backend 一致（同一环境同地址，防止双写漂移）；`config-env-enums` 读取 `backend[].id`；`config-single-source` 按 backend/frontend 分域对账，避免跨域误判。
6. **logs**：`required[]` 与 `fields.*[]`（经 `node_ref: log_field`）的字段标识从 `name` 全部改为 `id`；meta 增加 `unique_key: id`，checker 与日志测试同步。
7. **registry**：`clients.*.protocols` 与 `modules.*.protocols` 的值列表增加 `pattern: ^cap\.protocols\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`（约束 value 而不只是 key_patterns），并在 inventory 规则中要求 key 与协议段一致；`clients.*.modules` 与 `modules.*.clients` 增加 `min_items: 1`。为保持 min_items=1 与双向绑定，mobile client 补齐共享模块、各模块 clients 加入 mobile。
8. **versions 镜像归位**：删除顶层 `images` 字段与数据类型；在 `toolchains`/`tools`/`services`/`third_parties` 条目的 item_fields 增加可选 `dockers`（位于 `version` 之后、`manifests` 之前；`map<imageId, imageTag>`，required=false、min_items=1、使用时才展示）：`go` 挂 `golang` 与 `gcr.io/distroless/static-debian12`，`node` 挂 `node`，新增 `tools.nginx` 挂 `nginx`，`services.postgres/redis` 各挂同名镜像。checker 汇总四个列表的 `dockers` 与 Dockerfile FROM、deploys/工作流 image: 双向对账（未登记、缺 tag、重复登记、声明但无引用均报错）；service 的 dockers 需含同 basename 镜像且 tag 落在服务版本线；`LoadVersionTools` 跳过声明 `dockers` 的容器化工具，因此 nginx 不要求本机 CLI，docker/docker_compose/nginx 必须存在于 tools。

## 影响

- `_meta`、实现契约、checker、gen-graph、gen-config/gen-env、spec/policy、测试与当前文档同步修改；历史 ADR 仅作为当时记录保留，不再作为现状依据。
- 所有新增/修改约束均补单测（i18n used_by 双向/悬空/未使用格式、HTTP enum 双向与 cap 取值、Host/User-Agent 位置、env 两端 id 与地址对账、registry pattern/min_items、versions dockers 是否使用/元字段位置、access auths 显式与 limits 不限下界等）。
- 校验命令：`make contract-check`、`make gen-check`、`cd scripts/cmd && go test ./...`。

## 2026-12-21 边界复核补强

- 修复 `platform.versions` 元契约 `dockers` 的完整类型 `map<string, string>`：保持单行 flow 展示，并用单引号包裹包含逗号的 `type`，避免此前未加引号时被逗号截断；字段顺序固定为 `version, dockers, manifests`；`dockers` 镜像标识允许带端口的 registry 前缀，空 tag/空标识直接报错。
- cap 请求头 `Content-Type`/`Accept` 必须声明固定 `value`（不能用 `type` 绕过枚举），且 `value` 逐字（忽略大小写与首尾空白，不剥离参数）取自平台 enum；响应 `Content-Type` 同样不允许通过 `; charset=` 等参数绕过枚举。
- 修复响应 Content-Type "不被 Accept 接受" 重复报错；补充 registry pattern/min_items 的实际 schema 拒绝测试、access auths 非法前缀测试、HTTP 固定值/参数绕过测试、versions dockers 空 tag/端口键/空映射测试，并同步规则测试映射。

## 2026-12-21 错误归属与单行元规范审计

- 全量扫描 `contracts/_meta/*.yaml`：新增测试用 YAML 节点检查可疑拆键/不平衡泛型并让所有正式 meta 走严格 schema 加载，确认不存在第二个被逗号截断的单行 `type`（`_types.yaml` / `_styles.yaml` / `_widgets.yaml` 为特殊词汇表，同样通过节点扫描）。
- 区分 schema 约束与 checker 归属：HTTP 请求/响应头 enum 的完全重复与显式空列表只由 meta 报 `schema.unique` / `schema.range`，checker 仅补报归一后（大小写/空白）重复和缺失 enum；`auths.http` 的重复只由 `access-auth` 报（取消与其重叠的 meta `unique`）；versions `dockers` 的空 key / 非字符串 tag 只报 `schema.*`，空字符串 tag 才报 `versions-image`。
- 消除同缺陷重复/级联：Accept 仅声明 `type` 只报一条 `http-headers` 固定 value 错误；响应 Content-Type 非法 enum 不再级联 body.kind/不被 Accept 接受等重复消息；已由 `http-headers` 覆盖的 Content-Type normalizer 错误不再重复报 `http-shape`；归一化失败时登记原始 response code 的已用集合，避免把 op 中实际声明的错误码误报为未使用；Host/User-Agent 位置错误合并为单条。
- 回归测试：`TestMetaContractsRejectTruncatedFlowTypes`、`TestHTTPHeaderEnumDiagnosticsSplitBetweenSchemaAndChecker`、`TestHTTPHeaderNormalizeCascadeClassification`、`TestHTTPHeaderRegistryEnumErrorsAreNotDuplicated`、`TestHTTPHeaderEnumMutationReportsSingleHTTPHeadersError`、`TestVersionsDockersSchemaOwnedErrorsNotDuplicated`。

## 2026-12-21 历史 schema/checker 双重校验去重

- `platform.env` 的 backend/frontend `id` 重复：由 `unique_key: id` 报 `schema.unique`，`environment-shape` 只保留两端 id 集合与 URL 对账。
- `platform.logs` 的重复字段、缺失/空/未知切面分组：由 `schema.unique` / `schema.range` / `schema.required` / `schema.unknown-field` 报告；`log-field-groups` 只保留分组定制化、与 required 重叠和跨组 shape 一致性等语义约束。
- `platform.i18n`：重复 format/string id 与重复 `used_by` 归 schema；`formats.used_by` 缺失/空列表归 schema；`strings.used_by` 的完全重复项在 `i18nusage.sameRefs` 中去重，只由 `schema.unique_key` 报错，语义漂移仍由 `i18n-used-by` 报。
- `platform.configs` 每组重复参数 id 归 `schema.unique_key`（`config-unique` 只保留跨参数 env 名唯一）；`platform.versions` 各类列表重复 id 归 `schema.unique_key`；HTTP headers 完全重复归 `schema.unique_key`，仅大小写不同的重名仍由 `http-headers` 报。
