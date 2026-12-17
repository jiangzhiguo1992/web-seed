# ADR 0054：architecture 精简树、mapped 单行展示与目录级纯依赖树

- 状态：已采纳（取代 ADR 0053 中全量文件枚举、mapped 多行与 dependencies props/imports 的模型）
- 2026-12-17 后续变更：[ADR 0055](0055-platform-architecture-apps-only-explicit-specials.md) 将 platform.architecture 收敛为 apps-only 源码树，显式特殊文件不再受规则约束且 `.gitkeep` 不再自动豁免，relations 改为 apps 内同源生成物组；本文全仓 tree 与宽范围 relations 仅作历史记录
- 日期：2026-12-16
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/internal/check/architecture_dependencies.go`、`scripts/cmd/audit_architecture/main.go`

## 背景

ADR 0053 把节点收敛到 `id`/`props`/`children` 后，整棵 tree 仍逐一枚举每个文件，`apps/web/packages/ui-kit/src` 这类开放目录的几十个 Vue/TS 文件占用了大量篇幅，新增普通文件也必须同步 tree。`relations.mapped` 的块列表在展示上仍会撑高契约；dependencies 仍带 `props`、`imports`/`forbidden_imports` 并允许文件级节点，重复维护且与目录级作用域重复。

## 决策

1. **开放目录按增长规则隐式枚举文件**。`can_create_files=true` 的目录不再要求把每个普通文件写成 children 节点：checker 读取真实目录，把未显式声明且名称命中 `file_naming`/`file_formats` 的文件（含 `.gitkeep`）补成隐式文件节点，默认 `kind=file`、`fixed=false`、`ignore=none`、`public=true`，再参与 growth、relations、依赖覆盖与 import 扫描。子目录、`fixed=true`、`ignore!=none` 等特殊文件仍需显式声明；`can_create_files=false` 的封闭目录（生成物目录）仍必须完整枚举。tree 节点数从 868 降到 233（文件 707→72），新增普通文件只需满足父目录规则。
2. **`relations.mapped` 必须单行 flow 列表** `[ ... ]`；`checkArchNodeStyle` 用 `architecture-relation` 校验。保持 `id`/`description`/`primary`/`mapped` 四字段和双向完整性规则，同时加固：多占位符支持、逆推候选任一存在于 tree/磁盘即不判孤儿、同一 mapped 被多个 primary 或同一 primary 多次渲染均报冲突。
3. **dependencies 去掉 props 与全部 imports/forbidden_imports**，节点严格为 `id`/`description`/`children`；`id` 必须是 tree 中已声明的**目录** path ID，文件级节点报错。`description` 与 `id` 平级，children 仍表示“可依赖祖先目录链”，受管源码按最长匹配目录 id 覆盖。移除 `architecture-import` 与 `versions-coverage` 两条规则及版本校验中的 architecture imports 联动：内部 import 方向与 public 仍由 `architecture-boundary`/`architecture-public` 校验，外部库只由 Go/Web manifest 与 `platform.versions` 对账。
4. `audit_architecture` 支持隐式文件跳过，并调用 check 包的只读 relations 巡检输出 `relation-mapped-missing`（按 primary 重建）与 `relation-orphan-mapped`（跟随 primary 删除）修复提示；同时复核依赖树层级，将 account 放在 platform 下、modules 在其下，避免 account 文件意外获得 modules 祖先，仅保留树模型固有的上层命令对下层链的传递可见。
5. 所有契约的 `schema_version` 固定为 1，不在本次模型改造中变动版本号；不保留旧字段布局兼容分支，同步 checker、元规范、实例、测试、README、playbook 与规则映射文档。

## 后果

- tree 契约显著缩短，新增同格式普通文件无需逐条登记；但同一目录需要不同 public/fixed 语义的文件应显式写出节点或提升为独立子目录，隐式文件默认 public=true（目录本身 public=false 仍会阻止外部跨目录访问）。
- architecture 不再对外部库白名单负责；`platform.versions` 的 libraries 覆盖继续以 go.mod/package.json 为准。
- 依赖树只表达目录到目录的祖先链关系，文件级例外不再允许；错误信息与测试全部按新模型更新。
