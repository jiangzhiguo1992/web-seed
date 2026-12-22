# 术语表

> enforcement: review-only
> 唯一命名来源。代码、契约、UI 文案、日志字段必须使用本表术语。
> 禁止同义词漂移（例如同时出现 `account` / `user` / `member`）。

| 术语 | 英文 / 标识符 | 定义 | 禁止使用 |
|---|---|---|---|
| 账号 | account | 业务主体，只含编号、昵称、用户关联、状态；不含认证信息 | user、member（`user` 仅保留给未来 C 端） |
| 认证状态 | auth_status | 未认证 / 已认证 / 已停用；只有已认证且未停用可用于登录 | active、inactive（易与账号状态混淆） |
| 关联用户 | user_id | 账号关联的用户 ID；不做数据库外键 | owner_id、uid |
| 账号编号 | number | 账号的业务唯一编号 | code、sn（易与区号/序列号混淆） |
| 密码认证 | auth_pwd | 账号的密码登录记录 | password、pwd（作为实体名） |
| 手机认证 | auth_phone | 账号绑定的手机号记录 | mobile、phone（作为实体名） |
| 邮箱认证 | auth_email | 账号绑定的邮箱记录，拆分为 username/domain/entity/tld | mail |
| 认证令牌 | token | JWT：access/refresh 都是 JWT；token 表只存哈希用于吊销/轮换/审计，不存原文 | 旧的登录态方案（当前不保存服务端认证状态） |
| 内部原始值 | primitives | 唯一允许字面量色值与尺度的层；`semantics` 与契约内部配方（`_widgets` 的组件/字段配方、`a11y`）可以引用，外部实现不得直接引用 | 在 `_styles.yaml` 之外重复定义原始值；外部代码引用 `--primitive-*` |
| 语义值 | semantics | 唯一公共值与角色层：`color` 颜色角色、`typography` 复合排版角色、`text`/`space`/`radius`/`control`/`layer` 等组件角色；固定色引用 `primitives.color.*`，品牌角色引用 `brand.*`，其余角色引用 `primitives.*` | 外部实现绕过 semantics 直接引用 `primitives.*`/brands；在 semantics 里复制数值尺度 |
| 品牌配色 | brand | 每个品牌提供 primary/secondary/accent 三组 50-950 档位与 `on` / `on-hover` / `on-active` 策略；颜色角色用 `{brand.*}` 引用，运行时设置 `data-brand` | 把品牌色写死为单一色板 |
| 颜色角色 | color role | 配方可消费的颜色层：`semantics.color.*`，含固定角色与 `brand.*` 派生的品牌角色 | recipe 直接引用 `primitives.color.*` 或 `brand.*` |
| 字段配方 | field | 字段控件/展示是 `_widgets` 的普通条目，用 `placements: [field_control]` / `[field_render]` 声明；`applies_to` 只用于控件映射 | 恢复独立 `commons` 命名空间；让字段条目参与页面放置 |
| 配方属性词汇 | vocabularies | 配方允许的属性、CSS 落点、封闭取值与状态选择器；checker 与生成器只接受这里声明的键 | 在 checker/生成器里维护第二份属性白名单 |
| 验证体 | verification body | 一次性验证凭证与短信/邮件消息快照，含验证码哈希、认证绑定 ID、状态与尝试次数 | verify、verifyBody、code（作为实体名） |
| 验证动作 | verification action | 校验请求的追加日志，含结果、IP、设备、地点与提交内容哈希 | attempt（仅表示校验） |
| 待激活 | pending | 账号初始状态，不能登录 | inactive、new |
| 正常 | active | 可登录的状态 | enabled、live |
| 已封禁 | suspended | 违规被封禁，可解封 | banned、disabled |
| 锁定 | locked | 连续登录失败的临时状态，到期自动解除 | suspended |
| 软删 | soft delete | 标记 `deleted_at`，数据保留 | 硬删、物理删 |
| 密码哈希 | password_hash | argon2id 结果；禁止新用 MD5 | password、pwd、secret |
| 权限点 | permission | 形如 `account_read` 的最小授权单元 | scope、role（role 是权限集合） |
| 角色 | role | 权限点的集合 | group、team |
| 能力 | capability | 可调用单元（HTTP / 异步 / service） | API、endpoint（仅指 HTTP 时可用） |
| 功能 | feature | 用户可见的功能单元 | module、function |
| 业务规格 | rules / lifecycles / queues / crons | 规则、生命周期、消息队列与周期任务；rules 在 features，其余在 capabilities | business、logic、core |
| 血缘 | lineage | 契约之间的引用链路 | dependency graph |

## 命名约定

- 代码标识符：`snake_case`（YAML 字段、DB 列） / `PascalCase`（Go 类型） / `camelCase`（TS 变量）
- 契约 ID：`<group>.<type>.<scope>.<name>[.<item>]`
- 契约中直接映射为代码标识符的字段必须使用目标语言命名：Go 类型/公开方法用 PascalCase、Go 局部标识符与 TS 局部标识符用 lowerCamelCase；数据库/JSON/wire 字段用 snake_case（详见 `contracts/_meta/README.md` §1.4）
- 事件名：`<scope>.<past_tense>`（`account.activated`）
- 错误码：PascalCase 的 Go 常量名（如 `AccountNotFound`；base 通用错误以 `Common` 开头，如 `CommonInternal`）
- 权限点：`<resource>_<action>`（`account_read`）
