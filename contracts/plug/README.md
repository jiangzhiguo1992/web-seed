# 平台契约（plug）

> 平台层是工程约束：环境、日志、访问、权限、版本、错误、HTTP 约定、质量门槛、配置、项目注册表、架构约束。
> 这一层只被业务层引用，不反向引用 `data` / `biz` / `view`。例外：`plug.inits` 作为启动入口，允许引用 `biz.services`、`biz.crons` 与 `view.flows`。
>
> `plug.inits` 的 `backend` 直接列出初始化方法，每项调用 `service` / `cron`，或用 `rule` 描述要执行什么；`frontend` 是 `client 名 -> 方法列表` 的 map，每项调用 `flow` 或用 `rule` 描述要执行什么。方法对象只保留 `id` / `summary` 与目标字段；`service` 写完整 service 项 ID，`flow` 写 `view.flows.<name>.operations.<name>`，`rule` 是自由文本描述，不再引用规则表。调用链不传业务参数：backend service / cron handler 只允许 `ctx`，frontend flow operation 不得声明 `params`；token 等由前端步骤自行获取。

---

## 1. 目录

目录按**变更轴**组织：什么情况下会一起改，就放在一起。

```text
plug/
├── protocol/
│   └── http/                  # request / response / middleware
├── configs.yaml                # 平台配置参数注册表：backend / frontend / remote → 功能分组 → 参数
├── inits.yaml                  # 系统启动编排：后端初始化方法 + 前端 client 方法 map
├── registry.yaml               # 终端与模块注册表：clients + modules
├── env.yaml                    # 环境清单与部署配置（域名、连接串、密钥占位、安全开关、远程配置中心接入）
├── logs.yaml                   # 实现层日志字段切面（queries / services / protocols / flows / actions）
├── monitoring/                 # 占位（.gitkeep）：指标 / SLO / 告警待实现
├── access.yaml                 # 入口访问策略：协议入口限流与审计
├── rbac.yaml                   # RBAC：权限点目录与 requirements 三组权限要求索引
├── quality.yaml                # 覆盖率门槛、必测项、CI gates
├── versions.yaml               # 全仓外部版本矩阵（工具链 / 工具 / 镜像 / 服务引擎 / 第三方服务 / 规范 / 直接依赖）
├── errors/                     # `_base.yaml` 通用错误 + 按模块拆分；wire + backend + frontend 条目
├── i18n/
│   ├── _base.yaml              # locale、回退、展示格式与通用文案
│   └── <module>.yaml           # 按模块拆分的文案目录
├── architecture.yaml           # 架构约束：只负责 apps 目录（规则优先目录树 + apps 内文件映射 + 目录级单向依赖树）
└── README.md
```

| 关注点 | 内容 | enforcement |
|---|---|---|
| `protocol/http/request.yaml` | 请求头、传输层头与 header_values；biz 请求头必须在此注册；Accept 必须 `source: client`，`header_values.accepts[]` 声明 Accept 值与其允许的 `response_content_types`，`content-types[]` 同时声明 request.body 与 response.data 的 Content-Type 及各自 kind 映射；两端的 Content-Type 都必须取该表且与各自 kind 一致 | tested |
| `protocol/http/response.yaml` | 状态映射、错误码、响应头与码表；biz 响应头必须在此注册；201 必须声明 required=true 的 Location，423/429/503 平台组件注入 Retry-After，deprecated operation 2xx 必须声明 Deprecation/Sunset 且非 2xx 平台组件不携带；`headers[].cors` 是 CORS exposed_headers 唯一真相源（request 同理） | generated+tested |
| `protocol/http/middleware.yaml` | 中间件链：`id` 唯一且为 lowerCamelCase，`description` 为职责摘要，`rules` 按执行步骤声明每个中间件的规则（authentication=JWT 验签、authorization=用户认证与授权主体、permission=权限验证、限流、预算、HTTPS/CORS/安全头/CSRF/XSS） | tested |
| `inits.yaml` | 系统启动编排：backend 初始化方法、frontend client 方法 map | generated+tested（`inits-structure` / `inits-refs` / `inits-client`） |
| `registry.yaml` | 终端与模块注册表：clients + modules；`owner_module` / `owner_client` 唯一来源；只记录身份与归属，不记录生命周期进度 | tested（`client-module-binding` / `client-binding` / `client-inventory` / `module-inventory` / `owner-client` / `schema.ref`） |
| `configs.yaml` | 平台配置参数注册表：`backend` / `frontend` / `remote` → 功能分组 → 参数；`persist`（`public`/`sensitive`/`encrypted`）标注敏感与存储等级；`applies_to` 指向参数将要应用到的契约或位置（至少一项；目标无需已登记或已实现，不做存在性校验）；`remote` 参数额外声明 `provider`/`key`/`format`/`reload`/`poll_interval`/`required`；生成 Go 默认值投影、`apps/build/contracts/env.example` 与 `lineage.md` 应用关系 | generated+tested（`make gen-config` / `make gen-env` / `make gen-graph` + `config-unique` / `config-single-source` / `config-secret` / `config-value` / `config-cross` / `config-env-enums` / `config-remote` / `config-refs`） |
| `env.yaml` | 环境清单与部署配置：`backend[]` 按环境声明服务端域名、连接串、密钥占位、日志与安全开关，以及 `remote` 远程配置中心接入（`provider`/`endpoints`/`namespace`/`username`/`password`/`token`/`ca_cert`/`client_cert`/`client_key`）；`frontend[]` 以同 `id` 环境声明前端 `api_base_url`/`web_base_url`/`debug`；随部署环境切换的配置只在此声明 | tested（schema + environment-shape） |
| `errors/` | 错误码：`errors[].kind` 区分 wire / backend / frontend；wire 必须在 `protocol/http/response.yaml` 有 code；code 映射在 `protocol/http/response.yaml` | generated+tested |
| `rbac.yaml` | RBAC：`permissions` 权限点目录（权限类型 create/read/update/delete；`permissions[].used_count` 是按 requirements 引用统计并由 gen-graph 写回的次数）；`requirements.flows` / `requirements.protocols` / `requirements.services` 三组对权限载体做双向全量索引，分别对应 `view.flows` operations.steps 中声明 permissions 的 step、`biz.routes.http` 的 route_policy.permissions、`biz.services` 中声明 permissions 的任意 kind step | tested（`permission-code-shape` / `permission-catalog` / `permission-used-count` / `permission-requirement-sync`） |
| `access.yaml` | API 级审计：`audits.backend` 以 `protocol` 绑定具体非 GET HTTP operation、`event` 指向 `biz.queues.queues.AuditEvent` 审计 sink；`audits.frontend` 以 topic 与单值 `action`（具体到 step 的 `view.pages.<page>.actions.<action>.steps.<step>`，必须是广播该 topic 的 broadcasts step）绑定；每条审计项按 `id`/`table`/`record`/`event` 顺序声明，`table` 使用 `data.storage.tables.<engine>.<database>.<table>` 全路径引用（当前为 `data.storage.tables.postgres.webseed.audit_backend_log` 或 `data.storage.tables.postgres.webseed.audit_frontend_log`），`record` 必须引用 `records.fields` 的同端字段规则项；`audits` HTTP 中间件位于 `authentication` 之后、`permission` 之前，对 2xx 成功与非 2xx 失败统一构造 `AuditEvent` 并投递 `audit_event`；`limits` 以 `id`/`kind`/`count`/`window_seconds`/`protocols`（具体 HTTP operation ID 数组，kind 取 global/ip/account/device）声明入口限流；`auths` 显式声明 `http` 字段，`auths.http` 以具体 HTTP operation ID 列表声明需要用户认证的入口（items 必须匹配 `biz.protocols.http.` 前缀的具体 operation pattern），与 `biz.routes.http` 中 `auth=Bearer` 的操作集合双向精确一致；`records.fields.backend` / `records.fields.frontend` 分别按端定制 `required` / `optional` / `forbidden` 并与各自审计表列精确对账，`records.tables` ↔ `audits.id` 双向引用（`records.tables[].used_by` 由 gen-graph 按 audits 写回）；`limits[].count`/`window_seconds` 只要求整数、不设 min；`access-coverage` 要求除 audit report service 的 POST operation 外的所有非 GET 写 operation 被 backend protocol 覆盖，`access-audit-policy` 校验 audits 中间件与质量必测项；权限要求与 `plug.rbac.requirements.protocols` 双向对账；保留天数在 `plug.configs.backend.security.audit.retention_days` | tested（`access-audit` / `access-coverage` / `access-audit-policy` / `access-audit-storage` / `audit-policy` / `access-limit` / `access-auth` / `access-rate-limit-policy`） |
| `logs.yaml` | 实现层日志字段切面：`fields` 下固定 `queries` / `services` / `protocols` / `flows` / `actions` 五组，各自声明对应实现层日志输出的字段；`required` 为全层公共信封字段；所有 `required[].id` 与 `fields.<aspect>[].id` 都是 lowerCamelCase 参数名 | tested（`log-field-groups`） |
| `i18n/_base.yaml` + `i18n/<module>.yaml` | locale 策略、通用文案与按模块拆分的错误文案；引用同 owner_module 或 base/system | generated+tested（`i18n-file-placement` / `i18n-file-registry` / `i18n-owner-module` / `i18n-refs` / `i18n-catalog` / `i18n-used-by` / `i18n-formats` / `i18n-ref-owner`） |
| `architecture.yaml` | 架构约束：只负责 `apps/` 目录；规则优先文件/目录树（tree，隐式目录/文件 + 地基性特殊节点，`.gitkeep` 忽略）、目录 props 的 `derived`（直属真实条目与契约集合双向一一对应，显式 children 例外）、`apps/` 内文件映射（relations，字面文件/`{name}` 通配模板）与 `apps/` 内目录级单向依赖树（dependencies）；checker 校验真实目录/文件、派生目录一一对应、映射完整性、依赖方向与 public 访问 | tested（`architecture-tree` / `architecture-ignore` / `architecture-growth` / `architecture-derived` / `architecture-public` / `architecture-relation` / `architecture-dependency` / `architecture-boundary`） |
| `versions.yaml` | 全仓外部版本矩阵：`toolchains`（语言工具链，`id` 自由命名不枚举，go/node/pnpm 内置精确对账）、`tools`（宿主/容器化工具最低版本，`id` 自由命名不枚举，docker/docker_compose/nginx 内置校验；声明 `dockers` 的容器化工具不参与本机 CLI 检查）、各条目可选 `dockers`（镜像标识 → tag 的多镜像映射，不使用则省略；`go` 含 golang 与 distroless，`node` 含 node，`tools` 中 nginx 含 nginx，`services` 含 postgres/redis）、`services`（postgres/redis 等自建/可部署运行时引擎语义版本，无 `kind` 字段，与 data.storage 引擎集合及 dockers 镜像 tag 对账）、`third_parties`（托管第三方服务集成：huawei_sms、sentry、huawei_obs；不要求容器镜像，与 `supported_objects` 对账；无 category 字段）、`specs`（openapi 3.1.0，当前仅登记规范版本，投影实现暂缓）与按 manifest 目录分组的 `libraries`；逐项声明 `id`、≤20 字的 `description`，依赖含 `source`/`version`/`manifests`/`forbidden`，与 manifest/`.nvmrc`/Dockerfile/compose/工作流/存储契约双向覆盖对账 | tested（`versions-toolchain` / `versions-tool` / `versions-image` / `versions-service` / `versions-third-party` / `versions-spec` / `versions-library`） |
| `quality.yaml` | 必测路径、CI jobs 与 gates；覆盖率阈值在 `plug.configs.backend.operations.quality.*` | tested（`quality-refs` / `quality-ci`） |

`plug/registry.yaml` 同时记录终端与模块；client 侧记录 `name`（展示名）、`summary`、`modules`，以及 `pages / flows / protocols` 的完整 ID 索引；`clients.<client>.protocols.http` 是 HTTP 契约归属的唯一清单（client-inventory 双向对账；当前契约设计阶段不构建 OpenAPI 投影）。module 侧记录 `name`（展示名）、`summary`、`clients`，以及 `protocols / services / lifecycles / queries / entities / tables / enums` 的完整 ID 索引。registry 内部的 `clients.*.modules` / `modules.*.clients` 使用短名，两侧均 `min_items: 1`；`protocols` 的值必须以 `biz.protocols.` 前缀并匹配 `biz.protocols.<proto>.<file>` pattern；不再记录 `status` 等生命周期进度（进度属于实施计划，不属于 registry 契约）；其他契约统一使用 `plug.registry.clients.<name>` / `plug.registry.modules.<name>` 全路径；`view.routes` / `view.topics` 顶层键统一写 `client_<name>`，与注册表短名一一对应，`pages` / `protocol` 等跨契约引用使用全路径。

`clients.<client>.modules` 与 `modules.<module>.clients` 是同一张 client↔module 矩阵的两侧，必须双向一致；任一侧新增/删除引用都要同步另一侧，`contract-check` 报 `client-module-binding`。

`clients.<client>.pages/flows/protocols` 与 `modules.<module>.protocols/services/lifecycles/queries/entities/tables/enums` 是契约归属索引：每个 ID 必须存在、owner 与归属一致、全仓恰好出现一次；反向也要求每个对应文件被登记。`clients` 索引按 `owner_client`，`modules` 索引按 `owner_module`；入站 `biz.protocols.http.*` 协议同时出现在两侧。出站外部协议 `biz.protocols.external.*` 不属于 registry 清单（目录 `contracts/biz/protocols/external/` 被扫描跳过），只由 `biz.protocols.external` 校验与 service step 引用。`contract-check` 分别报 `client-inventory` / `module-inventory`。

`view.pages` / `view.flows` / `biz.protocols.http.*` 的文件头必须写 `owner_client`，它是文件唯一的 client 归属；页面必须与其路由组一致，flow 必须与其全部 protocol 一致，HTTP 文件必须登记在其 `owner_client` 的 `protocols.http` 中；`contract-check` 报 `owner-client` / `client-binding` / `client-inventory`。出站 `biz.protocols.external.*` 只写 `owner_module`，不写 `owner_client`。

### 架构契约模型

架构约束收敛为单例 `plug.architecture`（`contracts/plug/architecture.yaml` + `_meta/plug.architecture.yaml`）：**只负责 `apps/` 目录下的约束，tree、dependencies、relations 都只允许 `apps/` 内路径；`apps/` 之外（contracts、docs、scripts、deploys 等）一律不管，写入即报错**。

- `tree`：`apps/` 源码目录树，唯一根节点必须是 `id: apps` 的目录。tree 只显式定义**地基性特殊节点**（配置、入口、生成物固定文件、固定名称聚合文件、单测辅助、特殊目录等）并写清 description；规则内的常规文件与子目录不逐个列举，而由所在目录的规则隐式覆盖：`can_create_files=true` + `file_naming`/`file_formats` 覆盖未显式声明文件；`can_create_dirs=true` + `dir_naming` 覆盖未显式声明子目录，并递归形成规则域，规则域内隐式文件必须命中 `dir_file_formats`。目录节点可在 `kind` 后声明 `derived: storage|table|enum|entity|query|lifecycle|http|grpc|graphql|websocket|socket|external|flow|page|widget|module|client`：该目录直属真实条目（显式 children 为例外，`.gitkeep` 不参与，ignore 子树跳过）必须与对应契约集合一一对应，缺失、多余、悬空或归一后重复均由 `architecture-derived` 报错；当前 `apps/api/internal/modules` 用 `derived: module` 约束 registry 全部模块目录，`apps/web/admin/src/generated` 用 `derived: page` 约束全部页面 renderer（固定聚合文件显式列出为例外）。**`.gitkeep` 不进入 tree，也不参与任何 tree/audit/growth/relations 校验**。显式声明的文件/目录是特殊节点，允许位于规则之外；禁止为个别特殊文件放宽规则。节点只写 `id`/`props`/`children`，`props` 为单行 flow mapping，`id`/`kind`/`ignore`/`derived` 不加引号，`description` 等文案双引号。未命中规则的未声明条目由 `architecture-tree` 报错；`fixed` 路径必须存在且 ignore=none；`ignore=git/all` 子树可为不存在并跳过扫描。
- `relations`：只声明 `apps/` 内级联映射；`primary`/`mapped` 只允许 `apps/` 内文件路径或含 `{name}` 通配占位符的文件路径模板（模板骨架与渲染结果必须位于 `apps/` 内，`apps/` 外路径直接报错），不处理 contracts 之间或 contracts↔apps 的映射。每项是 `id`/`description`/`primary`/`mapped`（id 不加引号，mapped 为非空去重单行 flow 列表）。目录本身不是合法端点，目录下批量文件映射写 `apps/.../dir/{name}` 模板（`{name}` 捕获单个路径段，可捕获完整文件名含扩展名，也可后接固定扩展名/后缀；支持 `{name:pascal|camel|snake|kebab}` 可逆大小写变换）。checker 双向校验：primary 存在而 mapped 缺失时报错并按 primary 重建；primary 缺失而 mapped 仍存在时报错并跟随 primary 删除或重新生成；模板冲突、重复渲染、孤儿 mapped 均报错。当前 relations 仅包含 6 组 apps 内同一生成器的同源产物映射：model-outputs、db-outputs、error-outputs、style-outputs、page-aggregate-outputs、widget-outputs；不同生成器或不同来源的产物（如 api-client 的 operation 清单等）不强行声明为 primary↔mapped。
- `dependencies`：`apps/` 源码目录级单向依赖树（森林）；节点只有 `id`/`description`/`children`，`id` 必须是 `apps/` 内目录 path ID，可由 tree 显式声明或由 `dir_naming` 规则隐式覆盖；不得指向文件或 `apps/` 外。`children` 表示依赖方向：子节点只能依赖自身与祖先链上的父目录节点，父节点不得反向依赖子节点、兄弟/后代/其它树根互不可依赖，未声明的边一律禁止；受管 Go/Web 源文件（含规则隐式文件）按最长匹配 `id` 唯一归属一个依赖目录并必须被覆盖。checker 解析真实 Go AST 与 TS/JS/Vue SFC import，校验内部包的祖先链依赖边界与跨目录 `public` 访问链；外部库只由 `plug.versions` 做 manifest 版本对账。

只读巡检可用 `cd scripts/cmd && go run ./audit_architecture -root ../..`（或 `make audit-architecture`）：它只扫描 `apps/` tree，不改文件，输出缺失/未声明/kind 不符与 apps 内 relations 双向缺失/孤儿 mapped 文件的修复提示，并按父目录 `file_naming`/`file_formats`、`dir_naming`/`dir_file_formats` 识别规则内隐式文件/目录；对规则外特殊节点建议显式声明而不是放宽规则；`.gitkeep` 始终忽略。

ui-kit 组件清单不是契约：`name → kind/path` 由脚本从 `apps/web/packages/ui-kit/src/index.ts` 的公开导出自动推导，供 `page-widget-renderer` 校验 `_widgets.renders.component` / `renders.variants` 与 `gen_widgets` 生成导入；不维护手抄组件清单。版本矩阵不是架构约束，归 `plug.versions`（`plug/versions.yaml`）。目录级规则不按应用重复声明；registry 只保留身份与模块归属。

版本升级后运行 `make versions-report`：打印矩阵摘要（工具链 / 工具 / 镜像 / 服务引擎 / 契约规范 / 各分组依赖数），并给出漂移行需要补写/同步的分组、`source`/`version`/manifest 与必填字段提示。部署资产用 `make deploy-check` 做 Dockerfile 构建上下文、Docker/Compose 最低版本与 compose 配置校验；`make deploy-build` 执行实际镜像构建（需要 Docker daemon 与镜像仓库网络）。

字段规范在 `contracts/_meta/plug.*.yaml`：`targets` 与契约 ID 在 `_meta` 中声明。
设计样式不在 `plug/` 下：源在 `contracts/_meta/_styles.yaml`，生成物在 `apps/web/packages/design-system/` 与 `docs/contracts/generated/`。

### 配置参数模型

`plug/configs.yaml` 是平台配置参数的唯一注册表：顶层固定 `backend` / `frontend` / `remote` 三个域，其下按功能分组（如 `protocols.http.server`、`security.audit`）→ 参数列表。参数全路径 = `plug.configs.<域>.<组名>.<id>`，其他契约只引用该路径，不重复写值。 HTTP 中间件的超时、体积上限、CORS 数值/TLS/HSTS/弃用窗口等数值参数统一归 `plug.configs`；协议入口限流的 `id`、`kind`、`count`、`window_seconds`、`protocols`（具体 operation ID 数组）归 `plug.access.limits`；HTTP 状态码、错误码及 `Retry-After` 等协议状态语义归 `plug.protocol.http.response`；`plug.protocol.http.middleware` 只描述执行语义并引用两者，不重复写数值。审计表结构、插入查询、审计中间件与 writer/上报服务由 `data.tables.audit_backend_log`、`data.tables.audit_frontend_log`、`data.queries.audit`、`plug.access.audits`、`plug.protocol.http.middleware`、`biz.services.audit`、`biz.protocols.http.audit` 承载。

- `applies_to` 是参数将要应用到的契约或位置的索引，至少一项；只要求非空字符串，不做存在性校验，目标可以是尚未登记/尚未实现的契约或位置，也不要求目标反向声明。
- 代码侧运行时配置（含认证/会话/追踪/备份/前端 token 存储等无契约直接引用的参数）统一在此登记；后续实现不得另起配置名或硬编码默认值。
- `env` 非空表示该参数可由环境变量覆盖。
- `persist` 是唯一敏感等级：`public`=明文入库；`sensitive`=敏感且被 gitignore；`encrypted`=敏感且加密后上传。`sensitive`/`encrypted` 必须声明 `env`、禁止 `default`。
- `remote` 是服务端远程配置中心参数域：每个参数在公共字段外必须声明 `provider`（`etcd`/`consul`/`nacos`/`apollo`）、`key`（相对当前环境该 provider 连接 `namespace` 的远端 key/路径）、`format`（`string`/`json`/`yaml`/`toml`）、`reload`（`watch`/`poll`/`none`）与 `required`（远端缺失是否阻断启动）；`kind=list` 时 `format` 不得为 `string`；`reload=poll` 时必填正时长 `poll_interval`，其他模式不得声明；`required=true` 时不得声明 `default`；同一 `provider` 下 `key` 全局唯一。以上由 `config-remote` 校验。
- 远程配置中心的环境接入信息（`provider`/`endpoints`/`namespace`/`username`/`password`/`token`/`ca_cert`/`client_cert`/`client_key`）只写 `plug.env.backend[].remote`；每个环境的 provider 不得重复，必须与 `plug.configs.remote` 使用的 provider 集合一致，由 `config-remote` 双向对账。`endpoints`、凭据与证书不得写进 `plug.configs.remote`。
- 契约文本中引用 `plug.configs.<backend|frontend|remote>.*` 的路径必须命中参数全路径或分组前缀，由 `config-refs` 校验；`make gen-graph` 把三个域的参数与 `applies_to` 应用位置写入 `docs/contracts/generated/lineage.md`。
- 跨参数关系（`access_ttl < refresh_ttl`、`idle_timeout < absolute_timeout`、`database_max_idle_conns <= database_max_conns`）由 `config-cross` 校验。
- 随部署环境切换的配置（`postgres_url`、`redis_url`、密钥、对象存储端点、外部通知/追踪端点、CORS 来源等）只在 `plug.env.backend[]` 中按环境声明；前端环境差异只在 `plug.env.frontend[]` 声明。`plug.configs` 只保留环境无关的参数默认值与边界，不得重复登记同域环境配置，重名由 `config-single-source` 拒绝。参数全路径中的最后一段使用参数 `id`。
- `make gen-config` 把 backend 与 remote 的默认值与边界投影为 `apps/api/internal/generated/config_gen.go`，由 `config.Load()` 使用（remote 参数的默认值只用于远端缺失时 `required=false` 的兜底）；`make gen-env` 把带 `env` 的后端与远程参数投影为 `apps/build/contracts/env.example`（gitignored，`sensitive`/`encrypted` 只输出空值）。两个生成物都由 `make gen-check` 校验是否最新。

## 2. 错误码模型

错误是五维正交事实，不能揉进文件路径：

| 维度 | 载体 |
|---|---|
| 身份 | `plug.errors.<module>.errors.<CODE>` |
| 归属 | 一个模块一个文件；文件 stem = 模块 = code 归属；`_base.yaml` 承载跨模块通用错误且不写 `owner_module` |
| 类型 | `errors[].kind: frontend \| wire \| backend`：wire=后端产生且随协议返回前端；backend=后端产生且不随协议返回；frontend=前端自产生、展示给用户 |
| 传输映射 | `plug.protocol.http.response`：`codes.<module>.codes` 分配业务码；`errors.<error>` 的 `code / status`；`status`；`wire_mapping_fallback`；`wire_mappings` |
| 呈现 | `view.pages` 的 action step（`show / sources`） |

- `errors[]` 是单列表；`_base.yaml` 必须存在且承载跨模块通用错误（不写 `owner_module`）；其他文件 stem 必须与 `plug.registry.modules` 一一对应，不能多也不能少，且 `owner_module` 必须等于 `plug.registry.modules.<stem>`；`errors[]` 可为空，空模块文件必须保留。
- `kind: wire` 是后端产生且随协议返回前端的错误：必须写 `i18n` 与非空 `used_by`，禁止 `log_level/message`；每个 wire 错误都必须在 `plug.protocol.http.response.codes.<module>.codes` 分配模块区间内的 `code`，并在 `plug.protocol.http.response.errors` 登记 `code / status`；`codes` 与 `errors` 是手工维护的第一真相源，wire 集合必须与之一一对应。`i18n` 是 `plug.i18n.<module>.strings.<business>` 全路径引用，由 code 派生。`used_by` 由 `make gen-graph` 扫描 contracts 下引用该错误的契约字段（含 ID/KEY 等结构化引用；description/do_not/comment 等说明性文本、自身错误文件不计）写回。
- `kind: backend` 是后端产生且不随协议返回前端的错误：必须有 `log_level`、`message`（英文开发者文案，不进入 i18n）与 `used_by`；禁止 `i18n`。backend 可以出现在 data/biz 的错误来源中，但只能通过 `plug.protocol.http.response.wire_mappings` 转换为 wire 后才能返回给用户；禁止直接出现在 HTTP `response.<status>[].code`、flow/page 的 error 中。
- `kind: frontend` 是前端自产生错误：不返回后端、不进入 HTTP request/response 与 `plug.protocol.http.response.errors`，但会展示给用户；必须写 `i18n` 与非空 `used_by`，禁止 `log_level/message`；可由前端 flow/page 引用。
- backend → wire 的转换只在 HTTP 边界声明：`wire_mappings` 是手工维护的 wire 错误 → backend 错误列表第一真相源，每个已声明的映射列表必须非空，必须覆盖平台全部 `kind: backend` 错误，每个 backend 全局只能映射到一个 wire 错误。表约束 `constraints[].on_violation` 产生的 `InfraDbConstraintViolated` 属于平台级 backend，统一映射到 `CommonInternal`。`wire_mapping_fallback` 必须是 `base` 模块的 `Common*` 且已登记在 `errors`。
- 业务错误翻译（唯一约束冲突 → 域错误）必须发生在 service 层；tables/queries/lifecycles/entities 的 `on_violation` 可以是 wire 或 backend，backend 会在 HTTP 边界转换。
- 错误 code 全局唯一；`Common*` 是跨模块协议基线 code，归入 `_base.yaml`；业务码（`DICTIONARY_*` / `ATTACHMENT_*` / `UNIT_*` / `AUTH_*` 等）按所属模块归入 `common` / `account`，且必须落在该模块的 `codes.<module>.ranges` 内（每模块 10000 宽）并登记在该模块 `codes.<module>.codes` 中；`codes` 的 module key 与 ranges 由 `make gen-graph` 按 `base + plug.registry.modules` 补齐，各模块 `codes.<module>.codes` 手工维护；status 必须来自 `status`；`status + code` 全局唯一。
- `show` 是页面 step 的展示策略，不是错误属性；前端自产生的业务错误登记为 `kind: frontend`，网络/超时/取消等运行时失败仍由前端运行时处理。
- 所有契约中对 `plug.errors.<module>.errors.<CODE>` 与 `plug.i18n.<module>.strings.<id>` 的引用（含 description 等字段，YAML 注释不算）必须指向本契约所属模块或 `base`/`system`，由 `error-ref-owner` / `i18n-ref-owner` 校验；`plug.protocol.http.response` 的 errors/wire_mappings 是全局注册表例外。

详见 `docs/adr/0024-error-taxonomy.md`。

### 2.1 i18n 模型

- `plug/i18n/_base.yaml` 放 `default_locale / locales / fallback / formats` 与跨模块通用文案；`plug/errors/_base.yaml` 放跨模块通用错误，二者都不写 `owner_module`。其他 `errors/` 与 `i18n/` 文件的 stem 必须与 `plug.registry.modules` 一一对应，`owner_module` 必须登记且等于 `plug.registry.modules.<stem>`。`common` 只承载字典、附件、单位；`account` 承载账号、认证、令牌与验证码；`system` 只承载 `INFRA_*` 等系统级运行时错误。
- `strings[].id` 是文件内局部 key；代码只引用全路径 `plug.i18n.<module>.strings.<id>`。同一文件内的全路径 ID 必须唯一；契约对 i18n 的引用必须属于本模块或 `base`/`system`，base/system 文案可被任意模块引用；`error-ref-owner`/`i18n-ref-owner` 对 view、plug、data 与 plug.errors/i18n 全部执行校验。
- `texts[]` 按 locale 保存文案，`params[]` 声明 `{param}` 占位符、`kind` 与默认 `format`。
- `locales` 是完整集合：每个 locale 都必须有全部文案和格式；`default_locale` 与 `fallback` 必须在 `locales`，`fallback` 必须等于 `default_locale`。
- wire/frontend 文案全部进入 `strings`：`plug.errors` 的 wire/frontend 条目只保留 `i18n` 引用，不写 `message`；backend 条目只写 `message`（英文开发者文案），不进入 i18n。
- `strings[].used_by` 由 `make gen-i18n-usage` 扫描 `contracts/` 契约字段中的 `plug.i18n.*` 全路径引用写回，记录引用契约文件头 ID 与次数；description/do_not/comment 等说明性文本与 plug.i18n 自身文件不参与统计；`min_items=1`，禁止孤儿文案。`formats[].used_by` 不是生成字段，由手工维护但由 `i18n-formats` 与 `strings.params.format` 双向对账。
- `formats` 是命名注册表：每项 `id` + `kind` + `locales` + `used_by`；`used_by` 必填且 `min_items: 1`，存放实际通过 `strings.params.format` 引用该格式的 strings 全路径 ID 集合，并与引用双向精确对账（悬空、遗漏、重复或未引用格式都报错，不再允许未使用的格式）。`kind: date/time/datetime` 用 `pattern`（封闭 token）；`kind: integer/decimal/number/percent` 用 `style/min_fraction_digits/max_fraction_digits/rounding/use_grouping/sign`；`kind: string/boolean` 不写规则字段。`kind` 的允许值与 `params[].kind` 共用同一枚举。
- `params[].kind` 与 `formats[].kind` 使用同一枚举：`string/boolean` 不声明 format；其他 kind 必须写 `format: formats.<id>` 并引用同 kind 的格式。
- 调用约定：`t(id, params?, formats?)`，`formats` 只能选 `formats` 注册的格式 ID（`formats.<id>`）；代码不得写用户可见字面量，也不得按 locale 分支。`apps/web/admin/src/shared/locales/<locale>.json` 是投影，key 为全路径 `plug.i18n.<module>.strings.<id>`。

## 3. 硬规则

1. **错误码只增不改**：改变含义必须新建 code；`plug.errors` 的条目 ID 是 code 本身，不编码文件位置。`Common*` 从 `common` 迁到 `base` 只改全路径 ID，`code / status / message` 不变，HTTP body 仍只携带数字 `code`，因此 wire 消费者不受影响；受影响契约均为 `stability: draft`。当前没有错误别名机制；若未来 stable ID 必须改名，应新增 `aliases` 并在生成层输出旧 ID → 新 ID 的兼容映射，禁止静默复用旧 ID。
2. **日志字段按实现层切面登记**：`fields` 固定 `queries` / `services` / `protocols` / `flows` / `actions` 五组，对应实现层日志只输出 `required` 与所属分组登记的字段；未登记字段由 `_meta` 校验报错；`pii: true` 字段必须按脱敏要求输出。
3. **权限点只增不改**；删除权限点必须走弃用流程。
4. **架构规则是契约**，`go-arch-lint` / `dependency-cruiser` 违反即 CI 失败。
5. **设计样式只来自 `_meta/_styles.yaml`**；页面契约不声明样式，recipe/control 禁止裸值（`contract-check`）。实现侧由 `make lint-web-styles` 禁止裸色值与任意 Tailwind 值。
6. **环境差异只在 `plug.env.backend` / `plug.env.frontend` 声明**，禁止代码里写 `if env == "prod"`。
7. **平台契约 ID 不随目录变化**；目录是物理存储，ID 是语义身份。

### 3.1 类型级负向约束

**plug.\***

- 不要绕过本契约直接写常量
- 新增字段必须登记，否则 `contract-check` 报错

## 4. 与 docs 的边界

| plug 契约 | docs |
|---|---|
| 机器可校验的配置与常量 | 解释、背景、决策 |
| 改了会影响构建或运行时 | 改了只影响阅读 |

例如：`quality.yaml` 是门槛（改了就影响 CI），`docs/guides/testing.md` 是解释怎么测。

## 5. enforcement 真相

`index.yaml` 的 `enforcement` 必须与实际校验一致。当前：

- `generated`：当前无纯生成契约。
- `generated+tested`：`plug.i18n`（`make gen-i18n-usage` + 契约测试）、`plug.protocol.http.response`（`make gen-graph` / `make gen-errors` + 契约测试）、`plug.errors`（`make gen-errors` + 契约测试）。
- `tested`：`plug.env`、`plug.quality`、`plug.logs`、`plug.architecture`、`plug.versions`、`plug.access`、`plug.rbac`、`plug.registry`、`plug.configs`、`plug.inits`、`plug.protocol.http.request`、`plug.protocol.http.response`、`plug.protocol.http.middleware`、`plug.errors`、`plug.i18n`、`view.routes`。
- `review-only`：当前无。`_meta/_styles.yaml` 是元层词汇，不登记 `index.yaml`；由 `contract-check` 与 `make gen-styles-check` 校验。
