# 契约字段规范（_meta）

> **字段命名铁律**：`type` 只承载数据类型（`_types.basics.*` / `_types.structures.*` / `data.*` / `context.Context` / `error` / `time.*`）；schema 结构节点用 `kind: _types.schemas.object|array|map` 判别，引用节点用 `type` 指向 entity/enum/本地 schema；`_meta/<type>.yaml` 的契约类型由 `id: meta.<type>` 派生，不再写 `contract`；`_widgets.yaml` / `_styles.yaml` 是元层词汇表，不写 `schema_version`。任何非数据类型的值都不得占用 `type`。
> 本目录是**契约的单一源**：字段树、值域、类型级规则与校验入口。
> 不是业务契约：不登记 `contracts/index.yaml`，不产生投影物。
> 机器投影物写入 `apps/build/contracts/`（gitignored）；人读生成视图在 `docs/contracts/generated/`。`contracts/` 只保留源。

---

## 1. 目录

| 文件 | 职责 |
|---|---|
| `_types.yaml` | 统一类型注册表：`basics`（标量族 + 参数；`any` 是无落型的自由值，只有 description）、`structures`（list/set/array/map/object）、`schemas`（object/array/map/scalar/ref 节点）；项目级自定义类型在 `contracts/data/types.yaml`，`_types.yaml` 的 `targets.id` 固定为 `_types`、`targets.dir` 固定为 `data`，`targets.glob` 固定为 `types.yaml`，自定义类型命名空间为 `_types.customs.*` |
| `data.tables.yaml` | 表、列、约束、索引；每个 constraint 必须用 columns 声明关联列 |
| `data.storage.yaml` | 存储拓扑单例：权威引擎、缓存引擎、对象存储引擎、表级保留、缓存、对象存储、归档；缓存表所在 query 必须引用全部 cache，归档源表 read query 必须引用全部 archive |
| `data.enums.yaml` | 跨前后端枚举集合；`enums[].lifecycles` 只汇总以该枚举为 `enum` 的生命周期；类型枚举可以为空，状态枚举才由生命周期引用 |
| `data.entities.yaml` | 读模型字段树与关系；状态枚举字段的 type 指向对应枚举，生命周期 subjects 由 type 等于该枚举的实体字段生成 |
| `data.queries.yaml` | 查询接口（入参/结果/表/索引/缓存/归档/列级 CRUD），不写 SQL；非 read 列命中约束关联列时必须引入约束 |
| `biz.services.yaml` | 服务与 steps（数据流、分支、异步、事务）；`service.kind` 为作用域 `protocol|public|internal`（internal service id 首字母必须小写，protocol/public service id 首字母必须大写）；`params` 每项必填 `description` 与 `validation`（校验逻辑自然语言描述，非表达式/伪代码；protocol service 的 validation 不得为空或占位）；顶部 `mount.name` 是手写业务命名，`handlers`(`{service,protocol}` 与 HTTP operation 双向对账)/publics/internals/transactions/crons/queues 由 gen-graph 写回；`returns` 每项必填 `description`；`rules`、`validations`、`lifecycles`、`permissions` 定义排在 `query` 之前，均可出现在任意步骤 kind；`rules` 必填且非空（min_items=1），其余可选；step.rules 是 `list<string>`，只引用顶层 `rules` 中当前 step 自身的 `biz.services.<file>.rules.<id>`，不再带入 lifecycle/子 service 规则闭包，rules[].used_by 由 gen-graph 与 step.rules 双向对账；`schemas` 不承载 validation，所有校验在 services 步骤/实体 validation 中声明；`steps.when` 使用 `inputs/description/goto`，`inputs` 是输入名列表（可同时判断多个输入值），description 是软约束描述而非可执行表达式；step.errors 由 gen-graph 自动并入 query/service/lifecycle/validation、queue 全体消费者错误闭包、cron handler 错误闭包及 external protocol 的 plug_error；非 read 查询写入生命周期列时 step.lifecycles 必须含该列所属生命周期的合法动作或门禁 |
| `biz.queues.yaml` | 消息队列：event 广播 / command 点对点，含 payload、发布者、消费者、可选容量与满时等待/丢弃策略；payload 首项必须是必填 id，ordering 缺省无排序、声明时必须是 payload 的必填字段；消费者必填 max_concurrency（全实例在途上限）与 execution_timeout，可选 lease_ttl（单消息执行租约，必须大于执行超时） |
| `biz.crons.yaml` | 周期任务；系统自启动由 plug.inits 的 backend 方法启动；声明 overlap、max_concurrency、execution_timeout 与可选 lease_ttl（同一计划实例的重复执行租约） |
| `biz.lifecycles.yaml` | 实体状态机；只有 `enum` 一个枚举字段；`states.values` 与 `subjects` 由 gen-graph 分别从 `data.enums` 与 `data.entities` 中 type 等于生命周期 enum 的字段生成并双向对账；`subjects[]` 以 `{id, entity, field}` 声明，`field` 是实体字段 id（不是 json_name）；`requires[]` 为 `{lifecycle, description, subject: [subjects[].id], states, on_violation}`，不含 `rules` |
| `biz.protocols.http.yaml` | OpenAPI 3.1 HTTP 绑定；只写协议形状，版本/认证/鉴权/弃用状态在 `biz.routes.http`；`mount.name` 是手写业务命名，`mount` 另含 `services` 与生成的 `flows`（全部 operation.used_by 并集，不设 min_items），`paths.*.*.*.used_by` 与 `mount.flows` 均由 gen-graph 依据 flow step.protocol 生成并双向对账；HTTP `to` 使用完整 service 参数 ID `biz.services.<file>.services.<service>.params.<path...>` |
| `biz.protocols.external.yaml` | 出站外部协议（外部微服务 RPC / 三方云服务 API）：transport.protocol 是 `http/https/grpc/jsonrpc/tcp` 枚举；auth 使用 `id/description/headers/credentials/rules`（rules 是鉴权步骤字符串列表，排在 credentials 之后）；operation.request 参考 HTTP 模板（headers/path/query/body，body.kind+fields），response 是状态码→变体列表（headers/code/msg/data）；errors 声明 plug_error 映射，service step 自动继承；checker 校验凭据 env/endpoint 占位、request.body.fields 与 2xx response.*[].data.fields 的 wire name 归一为 lowerCamelCase 后不得冲突、service step 输入覆盖 required 字段及输出类型匹配；协议 request 不声明到调用方 service params 的 `to` 映射，各调用方按自己的 step input 绑定；request.body.fields 按 lowerCamelCase 归一映射 step input |
| `biz.routes.yaml` | 协议路由注册表：顶层按协议键汇聚（当前仅 `http`）；`http.<client>.<version>.<业务路径>.<method>` 声明 `deprecated`（可选、默认 false）、`auth` 与 `route_policy.permissions`，与 `biz.protocols.http`、`plug.rbac.requirements.protocols` 双向对账 |
| `_widgets.yaml` | 前端 widget 与字段配方契约：一级分组 `page`/`layout`/`navigation`/`input`/`display`/`feedback`/`action`；每个条目必须声明 `renders`：`component`（Vue 组件名）、`props`（组件接口属性 → 组件 prop/slot 映射）、`slots`、结构性 `variants`；`GenericWidget` 用 `tag` + `attrs: true`，`gen_widgets` 据此生成 `widgetRenderers`/`widgetTags` 与结构组件；`renders.component`/`renders.variants` 引用的组件从 `apps/web/packages/ui-kit/src/index.ts` 的公开导出自动推导校验，不维护独立组件清单；条目同时承载结构（`props` 的 name/kind/required、`triggers` 的触发通道、`variants` 的 name/effect/axis/description）与视觉配方（`base`/`focus`/`disabled`/`loading`/`sizes`/`responsive`/`parts`），只引用 `_styles.yaml` 的 primitives/semantics/brands。每个条目用 `placements` 声明使用面（`page`/`field_control`/`field_render`）；`page` 分组提供页面外壳（`view.pages.ui.page` 引用），`layout` 分组只能通过 `page_widget.kind=layout` 的 `widget` 引用，其余五个分组才可作为 `page_widget.kind` 的内容；`_widgets` 条目声明 `props`/`triggers`，供组件实现消费；页面只选择 widget/variant 并 bind 来源；字段控件/展示条目的 `used_by` 被 `gen_styles` 消费；嵌套使用 `page_widget.kind=layout` + `container { scroll, overflow, stretch }` + `children`；slot composition 不进入 widget 词汇。view 契约只记录 trigger 的物理事件与 variant 引用，不承载组件 props 或 widget 内部子部件与数据的映射；引用必须写成 `_widgets.<group>.<widget>.variants.<variant>...`；越界直接报错。`renders` 由 `gen_widgets` 生成 `widgetRenderers`/`widgetTags` 注册表。 |
| `_styles.yaml` | 前端全局样式契约：内部原始值（`primitives`）、语义角色（`semantics`）、品牌配色（`brands`）、主题（`themes`）、配方属性词汇（`vocabularies`）；`primitives`/`semantics` 可被 `_widgets` 的组件/字段配方引用；`themes` 只做解析上下文；外部实现只能引用 `semantics` 与 `ui-*`。组件与字段配方全部在 `_widgets.yaml` |
| `view.topics.yaml` | 按 `client_<name>` 分组的 topic 注册：payload；publishers / subscribers 由 gen-graph 写回；topic 全限定 ID 为 `view.topics.<clientKey>.<id>`，只允许同 client 容器发布/订阅；容器 `info.topics` 的手写 `list<{topic,consumer}>` 是订阅事实第一真相源 |
| `view.widgets.yaml` | 页面 widget 使用注册：由 `make gen-widget-usage` 从页面 `ui` 生成；按 `_widgets` 全量列出 `group.widget → 完整 widget 路径 list`，未使用为空列表；widget 定义、renders、placements 与 variants 在 `_meta/_widgets.yaml`，不重复 |
| `view.pages.yaml` | 页面契约：info（名称、按签名分组的 params/returns——无内容时整个字段省略、routes、flows、topics、exports、inits；client 归属在文件头 owner_client；flows 是引用到的 flow step 完整 ID 集合并与 flows.info.exports 对账）、sources（每个具名来源含 `schemas[] {id, type, fields[]}`，schema id 是 lowerCamelCase 代码变量名且来源内唯一；fields 递归 `nodes.source_field` 展示列表/数组/映射元素字段；actions 为 `{kind, action, values}`，values 必填且是 `sources.<key>.schemas.<id>` 完整路径列表，显式绑定本来源 schema 与 action.params/returns，每个 schema 至少被一个 values 引用，每个绑定与动作签名双向对账；widgets 与 widget.bind 双向一致）、页面外壳 `ui.page` + 五槽位、page_widget 的 `kind`（`layout` 在 navigation 前）+ `widget` + `bind` + `disabled`/`visible` + lifecycle `on_showed`/`on_hided`/`on_refreshed`/`on_focused` + triggers + `container`/`children`、actions.params/returns/steps（views.kind 含 page_in/page_out/iframe_in/iframe_out/popup_in/popup_out/disable/visible/refresh/focus/animation；disable/visible/refresh/focus 与 page_widget 的 disabled/visible/on_refreshed/on_focused 双向对账；errors.show 为 `{kind,target}`）；`kind=display` 必须有非空 bind 且每项只引用 `sources.<key>`，其他 kind 按需绑定；`kind=layout` 的 widget 只能引用 `_widgets.layout` 并必须声明 container 与至少一个 children，非 layout 不得声明 container/children；widget 既可是 `_widgets.<kind>...` 变体，也可是 `view.iframes.<id>` 可复用内联页面引用；三类容器的 info.routes 均为 entry/exit/pages/iframes/popups（entry 分别为 action+value、view+value、view+action+value，exit 为 action+value）；trigger 为 `{event, summary, action, params}`，params 是当前 widget.bind 所绑定 sources 的 schema 全路径列表并与该 action 的 `to_params` 双向对账；iframe 的 entry.view 是实际嵌入或 iframe_in 打开它的 page/iframe/popup 完整宿主 ID，entry.value 是宿主 widget.bind 的变量 id 与数据类型唯一命中的 params 签名 key（schema.id 与 params.id 同名且类型一致；无 params 省略）或 iframe_in step.input 命中的 key，弹框 entry.value 指向 popup_in 命中的 params 签名；pages/iframes/popups 均可声明 info.returns；iframe 之间禁止嵌入环；iframe 仍归属 client，可独立注册路由与出现在 plug.registry；跨容器引用必须同 client |
| `view.routes.yaml` | 路由；顶层按 `client_<name>` 分组的 index/pages/iframes/popups 静态路由，page/iframe/popup 引用；顶层 `client_<name>.iframes`（字段 `iframe`）是 URL 挂载，与容器 `info.routes.iframes`（iframe_in 出边 `{target,action}`）是两层独立语义，互不生成；iframe 既可由 page_widget 嵌入，也可拥有独立路由；redirects 后的 `codes` 为公共业务码 → `{kind,target}` 统一视图处理映射（page/iframes/alert/toast），命中的业务码在容器 actions.steps.errors 中对账时被过滤 |
| `view.flows.yaml` | 用户功能流程：operation 的 params/returns/steps（params[].validation 为自然语言业务校验描述；每步 rules 为 `list<string>`、when/goto，when 分支为 `{inputs: list<string>, description, goto}` 软约束）、分层规则；页面通过 actions.steps[kind=operations] 反向认领 operation；规则命名空间为 view.flows.<flow>.rules.<id>，只承载前端流程规则、只被 operation step 引用，step.rules 不再含 implemented_by 或底层规则闭包；rules[].used_by 由 gen-graph 与 flow step.rules 双向对账；页面 when 与 flow/biz.services 同样使用 `inputs: list<string>` |
| `plug.configs.yaml` | 平台配置参数注册表：`backend` / `frontend` / `remote` → 功能分组 → 参数（id/description/env/kind/default/values/min/max/pattern/persist/applies_to；`remote` 另加 provider/key/format/reload/poll_interval/required）；`persist: public\|sensitive\|encrypted` 标注敏感与存储等级；`applies_to` 指向参数将要应用到的契约或位置（至少一项；目标无需已登记或已实现，不做存在性校验）；`config-cross` 校验 `access_ttl < refresh_ttl`、`idle_timeout < absolute_timeout` 与 `database_max_idle_conns <= database_max_conns`；`config-single-source` 校验同域环境切换配置未在 `plug.configs` 重复登记；`config-remote` 校验 provider+key 全局唯一、`reload=poll` ↔ `poll_interval`、`required=true` 禁止 `default`，以及 `remote` 参数 provider 与每个环境 `plug.env.backend[].remote` 的 provider 集合一致 |
| `plug.registry.yaml` | 终端与模块注册表：clients（name/summary/modules）+ modules（name/summary/clients）；owner_module 唯一来源；clients 登记 pages/iframes/popups/flows/protocols（含 iframe 归属）；`clients.<client>.protocols.http` 是 HTTP 契约归属的唯一清单（client-inventory 双向对账）；不记录 status 生命周期 |
| `plug.inits.yaml` | 系统启动编排：backend service/cron/rule 方法列表、frontend client→flow/rule 方法 map；rule 为自由文本 |
| `plug.architecture.yaml` | 架构约束（单例 `plug.architecture`）：tree 与 dependencies 只约束 `apps/` 源码，tree 唯一根为 `apps`、只显式定义地基性特殊节点，范式化文件/子目录由 `can_create_files`/`file_naming`/`file_formats` 与 `can_create_dirs`/`dir_naming`/`dir_file_formats` 规则隐式覆盖；`.gitkeep` 不进入 tree 也不参与校验；目录 props 的 `derived`（紧邻 kind 后）声明该目录直属真实条目与契约集合双向一一对应，显式 children 为例外；relations 为 `apps/` 内文件映射（只允许 apps 路径，支持字面文件对与 `{name}` 通配文件路径模板，目录不是端点，mapped 单行）；dependencies 为 `apps/` 内目录级单向依赖树 |
| `plug.versions.yaml` | 全仓外部版本矩阵：`toolchains`（语言工具链，`id` 自由命名不枚举；go/node/pnpm 保留内置对账）、`tools`（宿主/容器化工具最低版本，`id` 自由命名不枚举；docker/docker_compose/nginx 保留内置校验）、`services`（自建/可部署外部引擎语义版本，`version`/`manifests` 与 data.storage 引擎集合及服务镜像 tag 对账，无 `kind` 字段）、`third_parties`（托管第三方服务集成，`provider`/`version`/`manifests`；不要求容器镜像，`supported_objects` 必须在此有同 id 条目；不设 `category`）、`specs`（openapi 3.1.0，契约声明规范版本；当前投影实现暂缓）与按 manifest 目录分组的 `libraries`（`source`/`version`/`manifests`/`forbidden`）；`images` 顶层字段已移除，镜像改为 `toolchains`/`tools`/`services`/`third_parties` 条目内可选的 `dockers` 映射（镜像标识 → tag，可多个，required=false、省略表示不需要）；条目标识为 `id`、用途为不超过 20 字的 `description`，与清单/部署/工作流/存储契约双向覆盖对账 |
| `plug.protocol.http.request.yaml` | HTTP 请求头与传输层/运行时头：`headers[]` 的 `Content-Type`/`Accept` 必须有 `enum`，与 `header_values.content-types`/`accepts` 的 value 集合双向对账；biz 请求头只能取对应 enum；`Host`、`User-Agent` 作为运行时头归 `transport`（禁止出现在 operation 与 headers），`forbidden` 只放 Cookie/X-Forwarded-* 等安全策略禁止头 |
| `plug.protocol.http.response.yaml` | HTTP 状态映射、错误码、响应头与码表：响应 `headers[Content-Type]` 必须有 `enum`，等于 `plug.protocol.http.request.header_values.content-types` 中排除 `kind: form/multipart` 后的 value 集合（双向对账）；biz 响应 Content-Type 只能取该 enum |
| `plug.protocol.http.middleware.yaml` | 中间件链：`chain[].id` 唯一且为 lowerCamelCase，`description` 为职责摘要，`rules` 按执行步骤声明每个中间件的规则（认证、限流、预算、HTTPS/CORS/安全头/CSRF/XSS） |
| `plug.errors.yaml` | 错误码文件（单 `errors` 列表 + `kind: frontend\|wire\|backend`；全局约定 + 分域错误；code 映射在 `plug.protocol.http.response`） |
| `plug.rbac.yaml` | RBAC：权限点目录（create/read/update/delete；`used_count` 引用次数由 gen-graph 写入）与 requirements 三组（actions/protocols/services）权限要求索引 |
| `plug.access.yaml` | 入口访问策略：`audits.backend` 绑定 protocol（非 GET HTTP operation）+ 审计 sink 事件 + `data.storage.tables.postgres.webseed.audit_backend_log` 全路径引用，`audits.frontend` 通过 topic 与具体到 step 的单值 `action` 绑定 + `data.storage.tables.postgres.webseed.audit_frontend_log`；每条审计按 `id`/`table`/`record`/`event` 顺序声明，`record` 必须引用 `records.fields` 的同端字段规则项；`limits` 用 `id`/`kind`/`count`/`window_seconds`/`protocols` 声明入口限流（`count`/`window_seconds` 只要求整数、不设 min）；`auths` 显式声明 `http` 字段（不能省略或用任意协议 key），`auths.http` items 必须匹配 `biz.protocols.http.` 前缀的具体 operation pattern，且与 `biz.routes.http` 中 `auth=Bearer` 的操作集合双向精确一致；`records.fields.backend` / `records.fields.frontend` 按端定制 `required` / `optional` / `forbidden` 并各自与审计表列精确对账；`records.tables` 与 `audits.id` 双向引用；`access-coverage` 覆盖除 audit report service 的 POST operation 外的全部非 GET HTTP operation；`access-audit-policy` 要求 audits 中间件与质量登记；保留天数在 `plug.configs` |
| `plug.env.yaml` | 环境清单与部署配置：顶层 `backend[]` 与 `frontend[]` 两端按环境列出配置，条目标识为 `id` 且两端 id 集合一致；`backend` 按环境声明域名、连接串、密钥占位、日志与安全开关以及 `remote`（远程配置中心接入：provider/endpoints/namespace/username/password/token/ca_cert/client_cert/client_key），`frontend` 按环境声明 `api_base_url`/`web_base_url`/`debug`；随部署环境切换的配置只在此声明 |
| `plug.quality.yaml` | 测试门槛、必测项、CI jobs 与 gates |
| `plug.logs.yaml` | 实现层日志字段切面：`fields` 固定 `queries` / `services` / `protocols` / `flows` / `actions` 五组；`required` 为全层公共信封字段；`required[]` 与 `fields.*[]` 的字段标识均为 `id`（不再是 `name`，lowerCamelCase 参数名）；`log-field-groups` 校验分组非空、组内唯一、跨组同名定义一致与每组定制化 |
| `plug.i18n.yaml` | 错误文案：`_base.yaml` 放 locale 策略、展示格式与跨模块 `strings`，业务域文件各自声明 `strings`；`formats[]` 的标识是 `id`，`strings.params[].format` 必须写 `formats.<id>` 引用同 kind 格式；`formats[].used_by`（required，min_items=1）是引用该格式的 strings 全路径 ID 列表，与 `strings.params.format` 双向对账（悬空/遗漏/重复/未使用格式均报错）；每份 i18n 契约必须声明 `strings`，无文案时写空列表 |

> **view 契约的职责边界**：`view.pages` / `view.iframes` / `view.popups` 只约束 widget 身份、variant 选择与 `bind` 到 `sources`/`info` 的关系，**不在页面/iframe/popup 中声明 `_widgets` 的视觉属性、props、slots，也不规定 widget 内部子部件与数据的映射**。widget 展示哪些数据字段、如何组织内部部件以及视觉设计由实现层（AI）负责，契约只保证绑定关系、来源与类型；完整说明见 `contracts/view/README.md` 的 1.1。

**引用规则**：引用 = 文件头 ID + YAML 字段名序列 + 终点项 `id`；只有这一种规则，不得使用缩写、别名、大小写或 SnakeCase 派生，也不能缺少分组字段名（如 `biz.queues.queues.<id>`、`biz.crons.crons.<id>`、`plug.errors.<module>.errors.<CODE>`、`plug.i18n.<module>.strings.<id>`）。所有可被外部引用的项都写本地 `id`，全限定 ID 由文件 ID 派生：`_types.customs.<id>`、`_types.structures.<id>`、`_types.schemas.<id>`、`_types.basics.<name>`、`data.tables.<file>.columns.<id>`、`data.tables.<file>.constraints.<id>`、`data.tables.<file>.indexes.<id>`、`data.enums.<file>.enums.<id>`、`data.queries.<file>.queries.<id>`、`biz.services.<file>.services.<id>`、`biz.services.<file>.services.<id>.steps.<id>`、`biz.queues.queues.<queue>`、`biz.queues.queues.<queue>.consumers.<id>`、`biz.crons.crons.<id>`、`biz.lifecycles.<file>.transitions.<id>`、`biz.protocols.http.<file>.paths.<path>.<method>`、`view.flows.<file>.rules.<id>`、`view.flows.<file>.operations.<id>`、`view.routes.<clientKey>.<category>.<id>`、`view.topics.<clientKey>.<id>`、`plug.errors.<module>.errors.<CODE>`（文件 stem 即模块）、`plug.i18n.<module>.strings.<id>`、`plug.rbac.permissions.<id>`、`data.storage.tables.<engine>.<database>.<id>`、`data.storage.caches.<engine>.<id>`、`data.storage.objects.<engine>.<bucket>.<object>`、`biz.protocols.external.<file>.operations.<id>`。

所有 ID 的构造与拆解只在 `scripts/cmd/internal/contractid` 维护一份；字段能放哪些 ID、允许哪些格式，优先由 `_meta/<type>.yaml` 的 `pattern` / `enum` / `item_fields` 声明；checker 只保留 pattern 无法表达的存在性、跨契约语义与有限枚举白名单，新增白名单必须同时有代码↔模板对账测试。

`scripts/contract/scaffold.sh`（`make contract-new`）与 `scripts/contract/validate.sh`
（`make contract-check`）是薄适配器；`scripts/cmd/` 是独立 Go module，schema 解析与校验都在那里。

**没有 `schema/`、没有 `templates/`。** 字段规范只在 `_meta/<type>.yaml`；`contract-new` 从字段树渲染最小骨架，不维护第二份模板。

### 1.1 `_types.yaml` 与 `data/types.yaml`

值类型与结构是 tables / entities / queries / services / queues / crons 共用的词汇，分两类注册：

- `_meta/_types.yaml` 的 `basics` 定义标量族、参数与具体落型（`types.<variant>.{go,pg,ts}`）：位宽和时区形态只由 variant 表达（`integer.8/16/32/64`、`float.32/64`、`timestamp.time/long`、`datetime.timezone/time`），单变体族的 key 是族名本身（`string`/`boolean`/`decimal`/`json`/`bytes`/`any`/`bit`/`xml`），`geometry` 暂不实现；`pg` 是兼容集合（含 `json`/`jsonb`、`numeric`、`text`/`char`/`tsvector`/`tsquery`、`date`/`time`/`timetz`、`bit`/`varbit`、`xml`）；integer 的 `pg` 同时列基础类型与 `smallserial`/`serial`/`bigserial`，自增由 `auto_increment` 参数选择（仅表列），参数化由生成器追加（`min_len`/`max_len`/`pattern`/`precision`/...），`default` 是所有类型族（含自定义类型）共享的字面缺省值，不单独登记为类型族参数；`structures` 定义 `list`/`set`/`array`/`map`/`object` 五种容器（list/set/map 的集合大小参数是 `min_items`/`max_items`，array 用 `len`，map 另有 `key_patterns`；元素、map value 或 object field 的 `type` 可以是 `_types.basics.*` 或 `_types.structures.*`，递归包含类型族、自定义类型与容器），`schemas` 定义 `object`/`array`/`map`/`scalar`/`ref` 五种值域节点；这是元层，不随业务增长；
- `any` 没有 `types`：具体 apps 实现时再决定落型，契约不约束；实例仍写 `_types.basics.any`。
- `contracts/data/types.yaml` 的文件 ID 是 `_types`，`customs` 的 key 是终点 ID；外部只写 `_types.customs.<id>`，不写文件路径。`customs` 的 `type` 固定一个具体 basics 类型（如 `_types.basics.integer.64` / `_types.basics.string`）并附加固定参数，供表列与 schema 标量复用；这是 data 层词汇，随项目开发增长；
- `root_map: true` 让字段规范描述“键直接展开在实例顶层”的 map：字段名只用于规范自身，实例里不出现该键；顶层未声明的键按该字段的 `key_patterns` 校验，值按该字段的 `type` / `item_fields` 校验，顺序位置按该字段在 `fields` 中的位置。当前用于 `view.routes` 的 `client_<name>` → route 列表与 `view.topics` 的 `client_<name>` → topic 列表。
- **所有契约**（含 `_meta` 字段规范）的 `type` 必须写具体类型：多变体族写 `_types.basics.integer.32` / `_types.basics.float.64`，单变体族写 `_types.basics.string`，自定义类型写 `_types.customs.Id`；裸写多变体族（`_types.basics.integer`）和给单变体族加冗余 variant（`_types.basics.string.string`）都报 `schema.type-concrete`。`Field.type` 统一写 `_types.basics.*` 或 `_types.structures.*`，泛型写 `_types.structures.list<_types.structures.object>` / `_types.structures.map<_types.basics.string>`，可嵌套到 `_types.structures.list<_types.structures.map<_types.structures.object>>`；`data.queries.params` 不在查询内联 `fields`，复杂结构在外部 schema 或自定义类型定义；`list<map<object>>` 的 `item_fields` 描述 map value 的字段；`list<map>` 不合法，`map` 必须显式给出 value 类型；`map` 的 key 默认 `string`，可写 `_types.structures.map<_types.basics.integer.32, _types.structures.object>` 指定 `integer` key；`key_patterns` 是 string key 的正则列表，全部匹配；`_types.yaml` 自身也必须使用全限定名；
- `structures.list` / `set` / `array` 声明 `fields.item`，`map` 声明 `fields.key` / `value`（均为 `type: "*"`、`required: true`），生成器与实现层统一使用这些名字；checker 按 `Field.type` 递归校验，不再为每个容器组合维护独立分支；`key_patterns` 是 AND 语义，多个正则必须同时匹配，且只允许 string key；
- `list<object>` / `set<object>` / `array<object>` 必须声明 `item_fields` 或 `node_ref`；空对象列表用 `list<any>`，不要用无字段的 `list<object>`；`limits.max_widget_depth` 是页面 widget 树深度上限，checker 使用；`nodes.<name>` 定义可被 `node_ref` 引用的命名字段树，节点可自引用；经过列表/可空字段的递归合法，纯必填 object 或必填且最少元素数大于 0 的 list/set/array/map 引用成环会被拒绝；
- `columns[].type` 必须是 `_types.basics.<name>`、`_types.customs.<name>` 或 `data.tables.<t>.columns.<id>`；表列不引用 `data.enums.*`；
- schema 的 `scalar.type` 必须是 `_types.basics.<name>` 或 `_types.customs.<name>`；entity 字段的 `type` 与表列共用 `_types.basics.*` / `_types.customs.*` 值类型，可带一层 `*` 表示指针（等价 `nullable`），不写 Go 类型名；Go/TS 具体类型由类型族的 lowering 规则决定；
- `normalize` 声明写入前执行 lower/upper 的归一化规则；`min_len`/`max_len`/`pattern`/`min`/`max`/`default` 是值域约束。当前不构建 OpenAPI 投影。
- 新增族参数必须由生成器或检查器实际消费；消费点由 `TestTypeTableMatchesColumnType` / `TestTypeTableMatchesScalarMapping` 和生成器单测锁定，不再维护单独的消费方登记表。

`_types`（`contracts/data/types.yaml`）是类型词汇单例，不登记 `contracts/index.yaml`；index 只登记可被业务消费的契约实例，`_types` 由 `LoadSharedTypes`/`LoadCustomTypes` 直接读取。

### 1.2 `data.storage`

`data.storage` 是物理事实单例，不是表契约：

- `supported_tables`、`supported_caches`、`supported_objects` 分别是权威表、缓存、对象存储引擎集合；`supported_objects` 不得与 `supported_tables`/`supported_caches` 相交，每个对象存储引擎必须在 `plug.versions.third_parties` 中有同 id 条目。不再保留已废弃的拓扑排除列表。
- `id_generations` 是 ID 生成方式枚举，声明在 `tables` 之前；只定义枚举，不定义生成器实现契约。当前包含 `auto_increment`、`database_sequence`、`snowflake`、`sonyflake`、`segment`、`redis_increment`、`uuid_v4`、`uuid_v7`、`ulid`、`ksuid`、`xid`、`nanoid`、`objectid`、`cuid2`。
- `tables.<engine>.<database>` 是 `表 ID -> 条目` 的 map（引擎 → 物理数据库 → 表 ID，当前 `postgres.webseed`）；表 ID 是库内寻址键，条目内的 `table` 指向 `data.tables.<table>`，同一逻辑表在全部引擎/数据库内只能登记一次。普通条目写 `table` / `id_generation` / `description` / `retention_age_by` / 可选 `retention`；`retention_age_by` 必填、默认 `created_at`，取值是当前表列 id，保留时长使用 `retention_unit` / `retention_ttl`。归档条目在 `archive_of` 存在时必须写 `promotable`、`retention_age_by`（源表列 id），`age_by` 默认 `created_at`、取值是源表列 id 而非固定枚举；普通条目的 `id_generation` 由 `required_when: { field: table }` 条件必填、默认 `auto_increment`，且必须取自 `id_generations`；归档条目的 key 是归档表名（如 `token_archive`），只写 `archive_of` 指向源表，不写 `table` 与 `id_generation`（`table` 与 `archive_of` 二选一）。
- `caches.<engine>` 是 `缓存 key -> 条目` 的 map；key 同时是 Redis 前缀（如 `web-seed-token`），条目内不再写 `id` / `prefix`，只写 `cache_of` / `key` / `retention` / `unit` / `ttl`。
- `supported_objects` 是对象存储引擎集合，默认集成华为云 OBS（`huawei_obs`）；每个引擎必须在 `plug.versions.third_parties` 中有同 id 条目，且与 `supported_tables`/`supported_caches` 不相交。
- `objects.<engine>.<bucket>.<object>` 是对象存储契约条目（引擎 → bucket → 对象契约 ID，当前 `huawei_obs.webseed.attachment` 与 `huawei_obs.webseed-staging.attachment`）：bucket 名必须 3-63 位小写字母/数字/./-；对象契约 ID 是桶内寻址键并同时是对象 key 前缀（不再单独写 `key_prefix`）。`table` 绑定权威元数据表（当前 `data.tables.attachment`），所有对象类别共用与 attachment 一致的固定元数据列映射：`object_key`（key，string）、`original_name`（文件名，string）、`content_type`（MIME，string）、`size_bytes`（字节数，integer）、`sha256`（摘要，string）、`visibility`（访问级别，integer）；这些列必须属于该表，不在 bucket 条目重复声明。通用对象存储策略字段包括必填 `max_bytes`（>=1）与 `allowed_types`（非空、去重、小写 MIME type/subtype 或通配），以及 `storage_class`、`encryption`、可选 `url_ttl_min`（预签名 URL 有效期上限，分钟；省略表示不设上限）与 `obj_expire_days`（对象过期天数；省略表示不设过期限制）。SHA-256 摘要算法与分片上传策略由实现统一固定，不按 bucket 声明；对象条目只定义契约，不存字节、URL、桶凭据或真实 ACL；端点/凭据仍由 `plug.env.backend[].object_storage_*` 按环境注入。`make gen-db` 不生成对象存储 DDL 或配置。
- 外部引用表时一律写 `data.storage.tables.<engine>.<database>.<id>`（缓存写 `data.storage.caches.<engine>.<key>`，对象类别写 `data.storage.objects.<engine>.<bucket>.<object>`）；只有引用列、约束、索引时才写 `data.tables.<table>.columns|constraints|indexes.<id>`。
- `data.tables.<table>` 本身只作为 storage 条目里的 `table` 值或表内部引用使用，不作为业务契约的外部表引用。
- `make gen-graph` 只写回普通条目的 `description`，不写归档条目，也不生成归档表的 DDL。

### 1.3 `_types.yaml` 的 `schemas`

schema 节点只描述值域：`object`（`kind: _types.schemas.object` + `properties`）、`array`（`kind: _types.schemas.array` + `items`）、
`map`（`kind: _types.schemas.map` + `values`，键固定 string，另有 `min_items`/`max_items`/`key_patterns`/`validation`）、
`scalar`（`type` 指向 `_types.basics.*` 或 `_types.customs.*`）、
`ref`（`type` 指向 entity / enum / 全限定本地 schema）。

- `object.properties[]` 是槽位条目：`id` + `schema` + `required`/`nullable`/`read_only`/`write_only`/`default`/`description`；
- 三个正交轴：`required` 管键是否存在，`nullable` 管值是否可为 null，`read_only`/`write_only` 管方向；
- 槽位键出现在节点位置报 `schema.slot-position`；
- `_types.yaml` 用 `schemas.<kind>.keys` 描述自身；判别键与结构键必须 `required: true`；
- `biz.queues` 中 `kind: event` 队列的 `queues[].payload` 投影为 `Event<Queue>` component；生成物只保留标准 schema，不携带消息扩展键。
- `biz.protocols.http` 使用完整 OpenAPI 3.1，但源契约的 operation 直接写类型 ID；平台级错误组件由 `plug.protocol.http.response` 的 `status` 与码表区间生成，HTTP 文件不再声明私有组件。`request` 写 headers/path/query/body，headers 独立于 body；`response` 的响应体写 `data`。biz 的请求头/响应头只能引用 `plug.protocol.http.request.headers` / `plug.protocol.http.response.headers`，source=client 的请求头必须至少被一个 operation 使用（Authorization 除外），source=client 的响应头由平台原样回显、源契约不得声明，proxy/server 请求头由平台注入、源契约不得声明；Authorization 以 source=client 注册，auth=Bearer 的 operation 必须声明、auth=None 的 operation 不得声明，由 `routes-auth-header` 双向对账；request Content-Type 以 source=client、response Content-Type 以 source=server 注册；`header_values.accepts[]` 每项声明 `value` 与 `response_content_types`，biz `Accept.value` 必须取自 accepts，且响应声明的 `Content-Type` 必须命中已声明 Accept 对应的 `response_content_types`；Accept 必须 `source: client`；`header_values.content-types[]` 每项声明媒体类型 `value` 与 `kind`，request.body / response.data 的 Content-Type 与各自 kind 必须按该映射一致；`headers[].cors` 是 CORS 唯一真相源；path/query/body 用 `to` 指向 service 参数，值域字段统一叫 `type`；响应头和响应体动态来源统一叫 `from`，值必须是 operation 绑定 service 的 returns 完整引用，响应头 `value` 仍是与 `type` 二选一的固定值；`response` 是以三位状态码为键的 map，值为响应变体列表；每个变体写 code/msg 与可选 headers/data；2xx 只能有一个 `code=0` 变体，非 2xx 每个业务错误一个变体，`code` 必须来自 `plug.protocol.http.response.codes.<owner_module>.codes`，非 2xx 的 `msg` 必须等于 status+code 对应 wire 错误的 `i18n` 引用（2xx 必须是存在的 `plug.i18n` 引用），status 必须来自 `status`；operation 字段顺序固定为 summary/service/request/response/used_by；operation ID 由文件 ID + client + version + 业务路径 + method 派生，不写 id；header/query/body 的 `required` 省略为 true，可选项写 false；认证方式、弃用状态与权限要求不在 HTTP 文件声明：`biz.routes.http` 对应路由的 `auth`（Bearer/None）派生 Bearer security，并要求 auth=Bearer 的 operation 在 request.headers 声明 Authorization；`deprecated`（省略默认 false）与 operation 的有效弃用状态（文件 `stability: deprecated` 或 `operation.deprecated=true`）双向精确对账；`route_policy.permissions` 由 `plug.rbac.requirements.protocols` 双向对账。
- `mount` 只声明 `services` / `flows`：两者都由 `gen-graph` 写回；`services` 精确等于 paths 中全部 service（且每个都必须是 kind=protocol、同 `owner_module`、未被异步任务引用的同模块同步 service），`flows` 精确等于全部 operation.used_by 的并集（不设 min_items）并与 flow step.protocol 双向对账；`paths` 是 `client → version → 业务路径 → method`，client/version/业务路径必须与 `biz.routes.http` 一一对应；版本由 `biz.routes.http` 全部 client 共享的最高 vN（current）派生 `servers: /<version>`。biz.services 文件顶部的 `mount` 同样由 gen-graph 写回并按 kind 分类、捕获事务链与步骤直接引用的 crons/queues，checker 精确对账。
- `biz.protocols.http` 的 `paths` 是 `client → version → 业务路径 → method`：client 是终端短名且必须等于文件头 `owner_client`，业务路径不带前导 `/`；文件归属由 `owner_client` 唯一声明并登记在该 client 的 `protocols.http` 中；paths 中的 service 必须与文件同 `owner_module`；operation 的 `used_by` 必须精确等于调用该 protocol 的 flow step 集合，响应 `code` 与 status 必须与 `plug.protocol.http.response` 的码表和状态映射一致；平台基线状态不再注入，operation 只声明实际返回的 status；backend → wire 映射写在 `plug.protocol.http.response.wire_mappings`（wire 错误 → backend 错误列表；每个已声明的映射列表必须非空）。
- 槽位字段的值域可整体写 `types: [ _types.schemas.* ]`，即允许 `schemas` 下声明的全部节点种类；不要重复枚举节点种类。
- `map` 节点的键固定为 string（JSON/OpenAPI 对象键没有其他类型），因此没有 `key` 字段；需要 integer key 的 Go/SQL 容器用 `_types.structures.map<_types.basics.integer.32, T>`（`structures.map`），不要写进 schema 节点。
- `map` 与 `array` 对齐：`values` 是值域，`min_items` / `max_items` 约束键数，`key_patterns` 约束键名（全部匹配），`validation` 校验映射级规则且只能引用 `value`；生成到 OpenAPI 为 `additionalProperties` / `minProperties` / `maxProperties` / `propertyNames`。

---

### 1.4 命名映射铁律

契约字段本身就是目标代码标识符，生成器不再先把 snake_case 转成代码名。设计契约时按落点直接写：

| 契约字段 | 目标 | 规则 |
|---|---|---|
| `biz.services.services[].id` | Go interface 方法名 | `protocol` / `public` 用 PascalCase；`internal` 用 lowerCamelCase；禁止下划线 |
| `biz.services.schemas` 键 | Go/TS 类型名 | PascalCase |
| `biz.services.params[].id`、`returns[].id` | Go 参数 / 返回局部名 | lowerCamelCase |
| `biz.services.steps[].id`、`steps[].input[].id`、`output[].id`、`when[].inputs[]` | Go 局部步骤 / 变量名 | lowerCamelCase |
| `biz.services.rules[].id`、`view.flows.rules[].id` | Go/TS 规则锚点 | snake_case |
| `biz.services.mount.name`、`biz.protocols.http.mount.name` | 业务名（不是文件命名） | PascalCase，只取业务名，不带统一 Service/Api 等后缀；gen-graph 写回 service mount 时保留 name |
| `view.routes` / `view.topics` 顶层 client 键 | `client_<registry 终端名>` | 必须是 `client_` 前缀加 `plug.registry.clients` 的 key；不可省略前缀 |
| `biz.protocols.http.paths` / `plug.inits.frontend` 顶层 client 键 | registry 终端名 | snake_case；必须与 `plug.registry.clients` 的 key 完全一致 |
| `data.queries.queries[].id` | Go repository 方法名 | PascalCase |
| `data.queries.queries[].params[].id`、`returns[].id` | Go 参数 / 返回局部名 | lowerCamelCase |
| `data.queries.crud.name` | 查询集业务名（不是文件命名） | PascalCase，只取业务名，不带统一 Queries 等后缀；排在 `tables` 前 |
| `data.enums.enums[].id` | Go/TS 枚举类型名 | PascalCase，gen_model 直接使用 |
| `data.enums.values[].value` | wire JSON 值 / Go 常量后缀 / TS 对象键 | PascalCase；同一个字面量三处同名，生成器直接使用 |
| `plug.errors.<module>.errors[].id` | Go 错误常量名 | PascalCase；base 通用错误以 `Common` 开头（如 `CommonInternal`） |
| `data.entities.model.name` | Go/TS 实体类型名、OpenAPI entity component 名 | 一律 PascalCase；禁止下划线；生成器直接使用 |
| `data.entities.fields[].id` | Go 结构体字段名 | 精确 Go 名称：`export:true` PascalCase、`export:false` lowerCamelCase |
| `data.entities.validation[].id` | 实体校验锚点 | snake_case |
| `biz.lifecycles` 的 `subjects[].id`、`transitions[].id`、`gates[].id` | 生命周期锚点 | snake_case；`requires[].subject` 引用同形值 |
| `biz.crons.crons[].id` | 调度任务锚点 | PascalCase |
| `plug.inits.backend[].id` | 初始化方法名 | lowerCamelCase |
| `plug.inits.frontend[].id` | 前端私有初始化方法名 | `_lowerCamelCase`（必须以下划线开头） |
| `plug.rbac.permissions[].id` | 权限码 | lowerCamelCase 的 `<resource><Action>`（如 `dictionaryCreate`） |
| `plug.protocol.http.middleware.chain[].id` | 中间件 ID | lowerCamelCase（如 `requestId`、`accessLog`、`rateLimit`） |
| `plug.logs.required[].id`、`plug.logs.fields.<aspect>[].id` | 日志字段 id（参数名） | lowerCamelCase（如 `requestId`、`traceId`、`durationMs`、`errorCode`） |
| `plug.access.limits[].id`、`audits.backend[].id`、`audits.frontend[].id` | 访问策略锚点 | lowerCamelCase |
| `plug.access.audits.*[].table`、`records.tables[].table` | 审计落表 ID | `data.storage.tables.<engine>.<database>.<table>` 全路径引用（如 `data.storage.tables.postgres.webseed.audit_backend_log`），不能只写表名 |
| `view.flows.operations[].id` | TS operation 锚点 | lowerCamelCase；export 只表达导出与否，不再用 `_` 前缀区分 |
| flow `params[].id` / `returns[].id` | TS operation / 参数名 | lowerCamelCase |
| view.pages / view.iframes / view.popups 的 action map key、info/action `params[].id` / `returns[].id`、`steps[].id`、`steps[].input[].id`、`steps[].output[].id` | TS 动作 / 参数 / 局部函数 / 变量名 | 一律 lowerCamelCase；export 只表达导出与否，不再用 `_` 前缀区分 |
| view.pages / view.iframes / view.popups 的 `sources.schemas[].id` | TS schema 变量名 | lowerCamelCase，在所属 source 内唯一；`sources.actions.values` 通过 `sources.<sourceKey>.schemas.<id>` 完整路径引用，不写缩写 |
| view.pages / view.iframes / view.popups 的 `info.name` | TS 页面组件名与生成文件名 | PascalCase 且以 `Page` 结尾（如 `AccountListPage`）；不再有 `info.component` |
| `view.flows.info.name` | 流程业务名（不是文件命名） | PascalCase，只取业务名，不带统一后缀（如 Flow）；跨全部 flow 唯一；位于 `info.pages` 之前；文件 stem 仍用 snake_case |
| view.pages / view.iframes / view.popups 的 widget 实例 `id` | TS 局部渲染函数 / DOM testid | lowerCamelCase |
| `view.topics.<clientKey>[].id` | TS topic 锚点 | lowerCamelCase、同 client 内唯一；容器 `info.topics[].topic` 引用 `view.topics.<clientKey>.<id>` |
| `biz.queues.queues[].id` | Go/OpenAPI 事件类型后缀 | PascalCase；OpenAPI 组件为 `Event<ID>` |
| `biz.queues.queues[].payload[].id`、`consumers[].id` | Go/TS payload 字段 / 本地消费者名 | lowerCamelCase |
| `biz.protocols.external.operations[].id` | 外部协议 operation | PascalCase |
| `biz.protocols.external.auth.id`、`auth.credentials[].name` | 鉴权 / 凭据逻辑名 | 不设限，跟随协议规范（如 `huawei_wsse`、`app_key`）；协议内不声明调用方参数 `to` |
| `plug.i18n.formats[].id`、`strings[].id` | 格式 ID / 文案 key | PascalCase；文案 key 点号后的每一段也是 PascalCase（如 `Dictionary.Invalid`） |
| `plug.registry.clients`、`plug.registry.modules` 的 key | 终端名 / 模块名 | snake_case（client 允许 hyphen，与既有终端短名一致）；文件 stem 仍用 snake_case；item 的 `name` 是展示名（自由文本），不参与标识计算 |
| `_types.customs` 的 key | 自定义标量类型名 | PascalCase（如 `Id`、`PageLimit`），引用写 `_types.customs.<Key>` |

以下属于数据库 / JSON / 协议 wire 名称、文件/配置平台锚点，**不按 Go/TS 驼峰规则改写**：
`data.tables.table.name`、`columns[].id`、`constraints[].id`（`ck_*`）、`indexes[].id`（`idx_*`/`uq_*`）、storage/cache 的寻址键保持 snake_case；实体 `json_name`、service schema 与 `_types.structures.<...>` property id、`_types.basics.<name>` 名、HTTP path/query/header 的 `name`、外部协议 wire `name`、环境变量名、`plug.configs` 键、`plug.quality.must_test` id、`plug.architecture` 节点 id、文件 stem/页面路由 ID、依赖库与模块 ID 保留各自平台/文件命名约定；页面 `sources.schemas[].id` 与 `sources.schemas[].fields[].id` 统一用 lowerCamelCase，真实来源字段路径写入同项的 `value`（照抄所属 `schemas.type` 加 `.` 加该类型的字段 id），表单字段 id 对齐 action 参数名。

## 2. AI 写契约的顺序

```text
1. 读 contracts/index.yaml（定位要改的契约）
2. 读 contracts/_meta/<type>.yaml（字段含义、值域、规则）
3. 新建：make contract-new type=<type> name=<name> ...
4. 改 YAML（只改契约，不写生成物）
5. make gen-graph（写回生成字段）
6. make contract-check
7. make gen
8. git diff --exit-code
```

`make gen` 是“契约 → 产物”的投影，不是“生成契约”。新建契约用 `make contract-new`。

---

## 3. 命令

| 命令 | 作用 |
|---|---|
| `make contract-new type=<type> name=<name> [module=...] [table=...] [service=...]` | 按 `_meta/<type>.yaml` 渲染最小骨架；已覆盖全部 `targets.glob` 为 `*.yaml` 的文件型契约（含 `biz.protocols.external`、`plug.errors`、`plug.i18n`、`view.iframes`、`view.popups`）；固定文件型单例直接编辑 |
| `make gen-graph` | 写回 table/entity/query 反向索引、`service.used_by`、`constraints[].used_by`、`validation[].used_by`、`indexes[].used_by`、`enums[].used_by`（entity/query/service step/HTTP 与外部协议 operation/flow step/三类容器 action step/topic payload）、`view.flows.rules[].used_by`（仅 flow step 引用）与 `biz.services.rules[].used_by`（仅 service step 引用）、service step 的 `errors`（错误闭包及 sources）、`biz.protocols.http.paths.*.used_by` 与 `mount.flows`、biz.services.mount（handlers 为 `{service,protocol}` 配对）、生命周期 `states.values`/`subjects`/动作与 `gates[].implemented_by`、queues/crons 锚点、`errors[].used_by`、`permissions[].used_count`、access records.tables.used_by 等；具体清单以各 `_meta` 字段的 `generated: true` 描述为准 |
| `make gen-graph-check` | 只校验生成字段是否最新 |
| `make contract-check` | 结构 / ID / 约束 / 索引 / 引用 / owner / 数据流 / 类型级规则 / service.used_by 与 gates[].implemented_by 对账 / 样式（基础值 / 语义颜色 / 品牌配色 / 属性词汇 / 引用 / 主题 / 配方 / 覆盖率） |
| `make audit-types` | 审计全部契约 `type` 键：`_types.*` / 外部引用 / 显式例外，输出计数并以非零退出码报告裸类型 |
| `make audit-meta-text` | 审计 `_meta` 规则文本中的字段路径与已移除词汇；只做提示，不进入 CI 闸门 |
| `make gen-model` | 生成 Go 模型（`apps/api/internal/generated/model`）与 TS 模型（`apps/web/packages/api-client/src/generated/model.ts`） |
| `make gen` | 生成 DDL / Go/TS 模型 / 错误文档 / 样式 |
| `make gen-check` | 校验入库生成物最新 |
| `make gen-rule-ids` | 从 checker 的 `rulef("...")` 重新生成 `rule_ids_gen.go` |
| `make gen-contract-rules` | 从 `_meta` 模板提取跨领域命名正则 / 枚举词表，生成 `rule_consts_gen.go`；`contract-check` 会先校验是否过期 |
| `make gen-rule-tests` | 生成 `docs/contracts/generated/rule-tests.md`（规则 → `implemented_by` → 测试直接引用数） |
| `make gen-styles` | `contracts/_meta/_styles.yaml` + `_widgets.yaml` 的组件配方 → `theme.css` / `design-system.json` / 样式指南 / 单文件预览 |
| `make gen-styles-check` | 校验样式生成物是否最新（CI `gen-check` 的一环） |
| `make gen-widgets` / `make gen-widgets-check` | `_widgets` 结构性轴 → 固定组件（Flex/Button/Table/Drawer） |

`contract-check` 已接入 `lefthook` pre-commit（`contracts/**/*.yaml`）与 CI；CI 只运行 `make gen-check`（已含契约校验、规则映射和生成物检查），不再重复运行 `audit-types` / `versions-report` / `check-index`。

`contracts/` 下所有 YAML 一律按 `type` 只承载数据类型校验，没有可配置例外；投影物不进入 `contracts/`。

---

## 4. 校验机制

- `_meta/<type>.yaml` 由 `KnownFields` 严格解析：拼错字段（如 `requred`）直接失败。
- `_meta` 的 `pattern` / `key_patterns` 必须能编译且整体锚定（`^...$`），在加载期直接失败，避免退化为子串匹配；实例 schema 的 `key_patterns` 同样要求锚定。
- 字段规范里的 `enum` / `const` / `default` / `examples` 值必须与字段类型兼容，并满足该字段的 `pattern` / `min_len` / `max_len` / `min` / `max`；`unique_key` 必须指向 string 字段，适用于对象 list/set/array 以及值为此类集合的 map（如 `map<K,list<object>>`）；`unique` 只用于集合。**任何 `item_fields`（含 `node_ref` 解析后的字段）声明 `id` 的集合必须写 `unique_key: id`**，缺失会被元契约校验拒绝。
- 嵌套键与类型严格配套：`_types.structures.object` 用 `fields` 或 `node_ref`，不得用 `item_fields`；`item_fields` / `node_ref` 只用于元素或值为 object 的 list/set/array/map；标量字段声明 `item_fields` / `node_ref` 直接报错。
- `default` 对可选字段是语义默认值；对 `required: true` 字段是 `contract-new` 的骨架值（checker 仍要求实例显式声明，不会用 default 补值）。`required_when: { field: <同对象兄弟键> }` 表达互斥分支的条件必填，兄弟键值非 null 时触发 `schema.required`。
- 枚举兼容（仅 `contracts/data/enums/*.yaml`）：`value` 与 `code` 语义必须保留，不得删除或改 code；允许枚举/值的大小写与下划线/连字符归一命名迁移，以及旧枚举的 value+code 全部保留到新枚举中的拆分/改名。`make contract-compat` 默认对比 `HEAD^1`，pre-commit 用 `make contract-compat-staged` 对比 index，CI 在完整历史 checkout 上执行。
- 实例结构由 `fields` / `item_fields` 的 `required` / `required_when` / `type` / `enum` / `pattern` / `unique` /
  `unique_key` / `min` / `max` / `min_items` / `min_len` / `max_len` / `len` / `const` / `types` / `key_patterns` 校验；`data.enums` 的 `values` 至少一个枚举值；
  `_meta` 不再支持放宽字段值域的软标记。
- `data.entities.fields.export` 必须显式声明：`export: true` 要求字段 id 以大写字母开头并进入 JSON/API 投影；`export: false` 要求字段 id 以小写字母开头、禁止声明 `json_name` 且不进入对外 JSON 投影。`fields.source.description`、`validation.description`、`biz.services.steps.when[].description` 与 `view.flows.operations[].steps.when[].description` 均为软约束相关性描述，不是可执行表达式。状态枚举字段的 type 指向对应枚举，生命周期 `subjects` 由 type 等于该枚举的实体字段生成并双向对账。
- `data.tables.indexes[].on_violation` 是单个可选错误码字符串（非列表），无冲突语义时省略；`data.queries` 的 `params[].description` 与 `returns[].description` 必填；`queries[].archive` 是自动生成的归档 ID 字符串列表，`archive`/`caches` 仅在适用时展示，`index_ref[].columns` 与表索引 columns 精确对账；`queries[].tables` 条目与 `index_ref` 均可用块式或 flow 排版，生成字段漂移时由 `gen-graph` 规范化写回并保留手写字段；`crud.services` 与 `queries[].used_by` 聚合双向对账。
- 字段顺序以模板为准（`checkFieldOrder`）；新增字段只改 `_meta` 模板。
- 排版不是契约硬约束：已入库 YAML 不强制双引号或 flow/block；`contract-new` 骨架仍按现有风格输出双引号文案。同一对象不得重复键（`schema.duplicate-key`）。`contracts/**/*.yaml` 文件头注释必须恰好一行，并由工具测试守护。
- `contracts/` 下所有 YAML（含 `_meta` 字段规范）的 `type` 值必须是 `_types.basics.*` / `_types.structures.*` 或已声明外部引用（`data.enums.*` / `data.entities.*` / `biz.services.*.schemas.*` / `data.tables.*.columns.*` / `context.Context` / `error` / `time.*`，其中 `context.Context` 与 `error` 只能裸值、不得指针或列表包装）；`_types.schemas.*` 只允许出现在字段规范的 `types` 节点种类列表里，不得作为 `type` 值。多变体 basics 族必须带具体 variant（缺 variant 报 `schema.type-concrete`）；单变体族必须裸写（带冗余 variant 也报 `schema.type-concrete`）；裸类型名报 `schema.type-vocabulary`，由 checker 扫描 `contracts/` 下全部 YAML；同一文件/路径已有更精确的领域错误时不重复报。`_meta` 顶层用 `id: meta.<type>`。
- 类型级 `rules` 的每条必须有 `implemented_by`，包含自身 ID，且每个 ID 都是 checker 实际输出的
  `[rule-id]`；反向检查所有非 `schema.*` 输出都必须被某条规则声明。
- `rule_ids_gen.go` 由 `make gen-rule-ids` 从 `rulef("...")` 生成；独立二进制也带完整映射。
- 错误码 ID 正则、媒体类型正则、工具/服务版本正则、`_types.schemas.object.properties.item_fields.id` 的 snake_case 名称正则、RBAC action 词表、query CRUD kind 词表（`queries[].tables[].kind.enum`）、日志切面分组均由 `gen-contract-rules` 从 `_meta` 生成到 `rule_consts_gen.go`；修改对应模板后必须运行 `make gen-contract-rules`（`make gen` 已包含）。
- 错误码引用字段统一使用 `error` / `errors` / `on_violation` / `plug_error`（map key 用 `errors` / `wire_mappings`）；任何含 `plug.errors` 的 `pattern` / `key_patterns` 必须等于 canonical 错误码正则，仅有 `plug.errors.id` 与 `plug.protocol.http.response.wire_mapping_fallback` 两处合法例外。新增错误码语义字段若使用新名字，必须同步更新 `gen_contract_rules` 的守卫，否则生成器或 `contract-check` 会失败。
- 同一机制覆盖 permission、i18n（strings 引用）、query、entity、table、service、flow step、page/iframe/popup、protocol、storage、registry（module/client）引用族：任何模板字段的正则中出现对应引用前缀时，必须使用该类 canonical 正则之一；文件 ID、子类型引用、组合引用列表等合法变体按完整字段路径在 `gen_contract_rules` 中列为例外，带 `|` 的组合正则只对显式声明的族跳过单值一致性检查。`allowedPaths` 必须仍解析到且仍需要例外的字段，`additionalCanonicals` 必须在当前模板中仍被字段使用，否则生成器失败。
- `docs/contracts/generated/rule-tests.md` 由 `make gen-rule-tests` 生成，`refs` 为 0 表示该规则只有实现、没有测试直接断言；`make gen-check` 会阻止映射表过期，并按 `-max-zero` 阈值阻止新增未覆盖规则。
- `rules` 只允许出现在 `_meta`（`view/flows` 等领域规则集除外）；`do_not` 只允许出现在具体契约。规则 ID 全局唯一，跨类型重复声明直接报错。
- `do_not` 是显式 soft zone：数据类契约额外要求每条提到本契约标识（`do-not-specific` 等），biz/view 类只做跨文件去重，不强制 token；其标识常是嵌套的 service/topic/page/action，token 启发式会误伤，因此不升级为硬约束。
- `generated: true` 字段必须同时 `write: forbidden`；由 `make gen-graph` 写入，checker 对账。
  `generated` 字段的 `min_items` 与手写字段一样生效；只有 `contract-new` 的骨架在生成阶段放宽（`relaxGeneratedFields`），入库实例不再豁免。`stability` 只表示定型状态，不豁免任何校验。
  新增 `constraints[]` / `validation[]` / `indexes[]` 项时必须先写 `used_by: []`（`contract-new` 骨架已带）；`gen-graph` 只写值、不补字段，字段完全缺失会先报 `schema.required`。

### 4.1 双向数据链的闭环校验

数据链分两个方向，逐段都必须有契约事实和 checker 对账，禁止只画血缘图或靠类型近似：

- **正向（页面输入 → 存储）**：容器 `sources.<key>.schemas[].fields[]`（`edit: true` 的字段，`value` 锁定 service schema 字段）→ `actions.<action>.params` → `actions.steps[].input.value`（`params.*`）→ `view.flows.operations[].params` → flow `steps[].input` → HTTP protocol request（`type` 与 `to`）→ `biz.services...params`（含对象字段）→ service `steps[].input` → `data.queries...params` → query `tables[].{kind,columns}`／`crud` → `data.tables.*.columns` 与 `data.entities.fields[].source.column`。
- **反向（存储 → 页面展示）**：`data.tables.*.columns` → `data.entities.fields[].source.column` → query `returns`（entity 或 columns）→ service step `output`／`returns[].value` → HTTP response `data.from` → flow step `output`／operation `returns[].value` → 容器 `actions.<action>.returns[].value` → `sources.<key>.schemas[].fields[]` → `widget.bind`。

各段的强制规则（均为 checker 实际发射的 rule ID，不只是文案）：`page-widget-binds`（来源 schema/字段路径/类型）、`page-field-binding`／`page-field-refs`（页面入参和可编辑字段被消费）、`page-action-steps`／`page-params`／`page-protocol`／`page-action-call`（页面步骤的 input.value 可解析、类型与必填对账）、`page-returns`（action returns.value 必须落到本动作前序 step 输出并类型兼容）、`flow-step-io`（flow 步骤 input/output/value 引用存在、类型兼容、所有 operation 入参和 step 输出被消费）、`flow-step-protocol`／`flow-operation-io`（flow 与 service／protocol 双向无漂移）、`http-service-params`／`http-service-type`／`http-service-return`（协议参数与服务的 `to`／`from` 类型与必填）、`service-input-name`／`service-input-required`／`service-input-type`／`service-input-nullable`、`service-output`／`service-output-type`／`service-output-nullable`、`query-params`／`query-returns`／`query-return-columns`、`entity-field-column`／`entity-field-type`、`query-table-kind`／`query-table-derived`。

数据链的边界：`data.queries` 不写 SQL，只声明 `params`、`returns`、`tables[].{kind,columns}`、`index_ref`、约束覆盖等可机验形状；SQL 中某个 `params` 实际过滤哪一列不在契约机器可判范围内，禁止为了“看起来闭环”在契约里再复制一份 SQL 或伪造列映射。`view` 层不得直接引用 `data.*`（`flow-data-boundary`），跨层只经 `biz.services.*.schemas.*`、`data.entities.*`、`data.enums.*` 传递类型。页面步骤 input 的嵌套路径支持列表投影写法（如 `page.items.id`）与下标写法（`items[0].id`），`sources` 字段路径仍使用 `items[].id` 写法；无论哪种写法，路径每一段必须真实存在且叶子类型与目标兼容。

---

## 5. 字段节点怎么读

| 键 | 用途 |
|---|---|
| `description` | 字段的准确含义；软区标记也写在这里 |
| `required` / `type` / `types` / `enum` / `pattern` / `key_patterns` / `root_map` / `const` / `unique` / `unique_key` / `min` / `max` / `min_items` / `max_items` / `min_len` / `max_len` / `len` | 结构约束；`types` 是 schema 节点种类白名单（可同时写 `type: _types.structures.map`；不能与其它 `type` 并用），可整体写 `[ "*" ]`；`key_patterns` 约束 string map 键；`min_items`/`max_items` 约束 list/set/map 的元素数；`min_len`/`max_len` 只约束 string 长度；`len` 只约束 array；`unique_key` 对 list/set/array<object> 的直属条目及值为此类集合的 map 各值内列表逐项判重，`id` 集合必须写 `unique_key: id` |
| `examples` | 骨架示例值；实体字段不支持；`types` 字段不得声明 `default`/`examples`/`fields`/`item_fields`/`node_ref`/`root_map` |
| `fields` / `item_fields` | `fields` 用于 object；`item_fields` 用于元素或叶子值为 object 的 list/set/array/map |
| `targets` | `dir`/`glob` 扫描路径；`id` 是 ID 模板（`<file>` → 文件 stem）；单文件契约用固定 ID；`naming` 是文件名规则；基类固定 `_base.yaml`，不在此声明 |
| `generated` / `write` | 生成物标记；`write: forbidden` 表示禁止手改 |
| `rules` | 本类型的专有规则；每条必须有 `implemented_by`（biz.services/view.flows 顶层 rules 是业务规则索引，不是这里） |

**先读 `description` 和 `rules`，不要只按字段名猜。**

`enforcement` / `consumers` 以 `contracts/index.yaml` 为准；类型级 `do_not` 放在组 README 或 `<type>/_base.yaml`。

### 5.1 `stability` 流转

| 状态 | 含义 | 进入条件 |
|---|---|---|
| `draft` | 正在编写 | 默认状态；**不豁免任何校验，TODO/FIXME 同样报错** |
| `stable` | 评审通过、无 TODO | 替换所有 TODO/FIXME，`make contract-check` 通过 |
| `deprecated` | 已废弃 | 停止新增引用，准备移除 |

`stable` 的进入与退出只能由**用户手动修改**（`contract-new` 只产出 `draft`）；`contract-check` 无法识别修改者。
`stability` 只表达成熟度，不改变任何校验的报错机制。

---

## 6. 不要做的事

- 不要重建 `contracts/_meta/schema/` 或 `templates/`；不要在 `_meta` 之外手写第二份字段模板。
- 不要手写生成字段（`table.entities` / `table.references` / `table.referenced_by` / `table.queries` / `model.includes` / `model.included_by` / `model.queries` /
  `query.used_by` / `services.used_by` / `queries[].archive` / `queries[].caches` / `queries[].index_ref[].columns` / `queries[].crud.tables[].archives/caches` / `queries[].crud.services` / `queries[].tables[].references` / `queries[].tables[].redundancy` / `constraints[].used_by` / `validation[].used_by` / `enums[].used_by` / `view.flows.<flow>.rules[].used_by` / `biz.services.rules[].used_by` / service step 的 `errors`（sources 列表） / 生命周期 `states.values`、`subjects` 与 `gates[].implemented_by` / `queues[].emitted_by` / `crons[].start_by` / `crons[].stop_by` / `biz.protocols.http.paths.*.used_by` / `biz.protocols.http.mount.services` 与 `mount.flows` / `biz.services.mount` / `errors[].used_by`）。
- 不要只跑 `make gen` 而跳过 `make contract-check`。
- 不要把硬约束只写进 `rules` 而不写 `implemented_by`。
- 不要在契约里承载 SQL 语义；`constraints[].description` 与 `indexes[].comment` 只做软约束描述，checker 不解析 SQL。
- 不要在 `_meta` 下写 `do_not`；不要在具体契约写顶层 `rules`。
- 不要在 `contracts/_meta/` 里写业务实例；按类型一份规范。
