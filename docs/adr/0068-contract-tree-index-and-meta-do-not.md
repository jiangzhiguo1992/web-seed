# 0068 契约索引按目录树组织，类型禁止项归 _meta

- 状态：Accepted（2026-12-25 已实施）
- 日期：2026-12-25
- 关联：`contracts/index.yaml`、`contracts/README.md`、`contracts/_meta/*.yaml`、`scripts/cmd/internal/check/index.go`、`scripts/cmd/internal/check/meta_do_not.go`

## 背景

第一版重构把 index 改成 `routes + contracts` 的平表。继续审查后确认了两个问题：

1. **流程控制不属于 index。** `routes` 的 when/read/run 是操作步骤，不是索引事实；它把流程说明和目录索引混在一起，也和 playbook/Makefile 重复。index 只应回答“在哪、是什么、关联谁”。
2. **平表破坏目录结构。** 目录与文件平级列成 items 后，`biz/services/account.yaml` 不能以 `contracts.biz.services.account` 的目录树形态直接定位；目录说明、ID、模板、生成与测试证据也没有稳定的组织方式。
3. 前一轮只给少数 `_meta` 加了 `do_not`。用户要求：**每个 `_meta/*.yaml` 都有 `do_not` 且有内容**；此前 README 中不能机检、但仍有价值的禁止项应在这里保存；但不得重复字段描述、`rules`、checker/测试或具体契约已有的硬约束。
4. 旧索引删除 `enforcement_gates` 后，生成/测试关系只留在 Makefile 与测试文件里，没有进入 index。该关系属于索引关联，应当迁移回来，而不是恢复自报 enforcement 档位。

## 决策

1. **index 顶层只保留 `contracts`，并按 contracts 目录树嵌套。** 目录 key 对应真实目录；文件 key 是对应文件名去掉 `.yaml`/`.md` 扩展名，例如 `contracts.biz.services.account` 对应 `contracts/biz/services/account.yaml`。所有目录都必须有非空 `$desc`；不保留 `routes`、`schema_version`、`read_order`、`groups`、`consumers`、`enforcement`、`stability`、`common_mistakes`、`global_notes`、`orphan_whitelist`、`enforcement_gates`。
2. **文件条目只保留关键关联。**
   - 契约文件：`id`、`desc`、`meta`，以及可选的 `gen` / `test`。`meta` 指向契约模板 ID（`meta.<type>`）；`gen` 记录生成它们的 make 命令，`test` 记录验证它们的 `_test.go` 文件，二者由旧 `enforcement_gates.generated/tested` 逐类型迁移到各类型契约条目。
   - `_meta` 模板文件：`id`、`desc`、`impl`（可选）。`impl` 用 contracts 点路径回指该模板对应的契约文件簇（目录或单文件）；与契约条目的 `meta` 构成双向关联。
   - 根级 README/index 只保留 `desc`。`id` 仍保存 contract ID → path 的路由键；不再保存来自实例文件的 `stability` 等镜像。
3. **校验器检查目录树而不是平表。** 每个目录/非隐藏文件必须被 tree 覆盖；key 解析只允许一个真实目录或一个非隐藏文件（YAML 按契约/模板校验，其它扩展名按文档叶处理）；目录必须有 `$desc`；YAML 文件的 `id` 必须等于文件顶层 `id`；`meta` 必须指向已知模板；模板的 `impl` 所覆盖的契约叶节点集合必须与该模板 `meta` 反向引用的集合完全一致；`gen` 必须是 Makefile 中存在的 make 目标，`test` 必须是存在的 Go `_test.go`。
4. **流程说明归还文档。** 删除 index 的 `routes`；改契约步骤留在 `docs/playbooks/contract-change.md`，命令以 Makefile 为准。README 只做契约模型、选型、总体建议与全局禁止事项，不再维护按任务阅读路径。
5. **全部 `_meta/*.yaml` 强制非空 `do_not`。** 读取方（`contractspec`、`styles`、widget 注册校验）接受该字段；`checkMetaDoNotCoverage` 校验每个 `_meta/*.yaml` 的 `do_not` 为非空列表且带 `[设计]/[流程]/[安全]` 分类前缀；`checkDoNotDuplicates` 统一拒绝全仓契约 `do_not` 与 README 条目的归一化完全重复。`_meta.do_not` 只承载该类型通用、无法机检的负面指导；字段描述已表达的、`rules` 已断言并绑定的、或脚本强制的东西不再重写。实例 `do_not` 仍只写本实例标识相关的事项。
6. **迁移旧的软指导。** 旧 README 中的类型级指导（如迁移破坏性限制、时间/ID 约定、查询不写 SQL、错误码与权限点只增不改、环境分支、日志脱敏、启动依赖、页面/iframe/popup 的选型边界等）迁入对应 `_meta` 的 `do_not`；跨类型的视觉实现边界仍留在总 README。迁移时逐句与字段、`rules`、脚本和实例 `do_not` 对照，避免复制；`data.*` 规则文案里“通用规则放组 README”的旧说法一并改为 `_meta.do_not`。

## 否决方案

- **在 index 保留 routes 或另建 workflow 字段**：都是流程信息，属于 playbook/Makefile，会让索引无法只靠目录树寻址。
- **contracts 用平表 `items` + path**：虽然可以校验，但 key 不能直接形成 `contracts.biz.services.account` 的目录结构，目录说明也没有自然归属。
- **每个 `_meta` 只有空 do_not 或只给部分类型加**：软指导继续散落在 README 或被删 README 丢失；空列表无法区分“没有指导”和“还没迁移”。
- **把所有旧 README 文案搬进 do_not**：会制造与字段/rules/脚本重复的假约束；因此只迁移不可机检且不重复的部分，已执行的约束以 checker/测试为准。
- **恢复 enforcement/enforcement_gates 自报**：生成/测试证据现在由 `gen`/`test` 关联到具体契约条目并由 checker 验证目标/文件存在；不需要再维护第二套档位与 gate 清单。

## 后果

- 新增/删除/改名任何目录或文件都要同步 contracts 树；新增契约文件需同时写 `id/desc/meta`（以及已有类型共用的 `gen`/`test`）。漏项由 `contract-check` 拒绝。
- `contracts/_meta/*.yaml` 从此都必须维护非空 `do_not`；新增 `_meta` 文件若没有可机检之外的禁止项，应先把可机检部分落入字段/rules/测试，再写真正不可机检的 `do_not`。
- index 不再有可执行的流程与命令清单；找步骤看 playbook，找契约/模板/生成/测试关联看 index。
- 实例文件自身的 `schema_version`、`stability` 未在本 ADR 中改动；它们是实例元数据，若确认没有消费者应在独立变更中统一清理。

## 补记：边界与审查（2026-12-25）

- **index key 边界**：`_meta` 是扁平目录，模板 key 可以包含文件 stem 的 `.`；其余 key 一律不得含 `.`，任何 key 不得为空/带首尾空白/含路径分隔符；同一 stem 存在多个文件、隐藏路径、或 `_meta` 子目录都明确报错。文件路径解析每个目录只读取一次；`.yaml`/`.yml` 按 YAML 校验，非 YAML 文件按只允许 `desc` 的文档叶处理；叶子 YAML 加载失败会报 `schema.load`；诊断中的带点 key 用 `contracts._meta["..."]` 显示。
- **`do_not` 分类**：每条 `_meta.do_not` 必须以 `[设计] ` / `[流程] ` / `[安全] ` 开头；类型级通用、不可机检的负面指导才留在 `_meta`，通用流程步骤进入 playbook/guide，实例特有内容留在实例 `do_not`。实际迁移了数据迁移的生成/人工调整/破坏性扩展收缩流程、外部版本升级 `make versions-report` 流程、错误码/权限点只增不改的兼容红线；分类定义、审查清单与剩余流程项复核见 [`docs/guides/contract-do-not-review.md`](../guides/contract-do-not-review.md)。
- **重复检测**：`contract-check` 强制全仓契约 `do_not`（`_meta`、实例、`_base`）与 README 条目归一化后的完全重复；`make audit-do-not` 输出分类计数与跨 `_meta`/实例/README 的近似重复 pair（LCS 相似度阈值 0.60；短文本完整包含且最短长度≥20 时用 0.85 包含度补充；归一化后短于 12 字的条目不参与），默认只提示、可 `-strict` 阻断；`contract-check` 也运行该提示。


## 补记：contracts 与 apps 双树（2026-12-25）

- `entries` 字段改名为 `contracts`，与 `contracts/` 目录同名；索引自身新增文件头 `id`、`summary`、`do_not` 与 `_meta/index.yaml` 字段模板。
- 新增与 `contracts` 平级的 `apps` 树：按真实 `apps/` 逐项登记所有目录和文件；目录值含 `$props`（`desc/kind/ignore/contracts/gen/test`），文件值是同一组属性；`kind` 取 `infra`/`contract`/`free`，`ignore` 取 `none`/`git`/`ai`/`all`；`kind: contract` 必须声明 `contracts` 与 `gen`。`ignore` 为 `git`/`all` 的条目可不存在且目录不展开子项。
- 原先由单独架构契约承载的 apps 目录树（含规则、依赖、关系及 audit 工具）整体移除；不再保留旧文件、旧规则 ID、旧命令或兼容入口。索引只登记目录/文件与契约/生成/测试关联，不承载依赖方向或 import 白名单。
- `contracts/README.md` 按目录要求重构为简介、入口、指导建议、禁止事项、契约清单与参考文档；契约清单一表收拢分组、契约类型、职责与类型级禁止事项。
