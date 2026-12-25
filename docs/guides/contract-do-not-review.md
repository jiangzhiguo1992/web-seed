# 契约 `do_not` 审查清单

`contracts/_meta/*.yaml` 的 `do_not` 是**类型级、无法机检的负面指导**。它补充字段规范、`rules`、checker/测试和实例 `do_not`，不替代它们。新增、修改、迁移或复查 `do_not` 时按本清单逐项判断。

## 先判定落点

| 内容 | 落点 |
|---|---|
| 能由 schema/字段、`rules`、checker 或测试判定 | 写字段规范、`rules` 与实现/测试；不要写进 `do_not` |
| 适用于整个契约类型的不可机检禁止项 | 对应 `_meta/<type>.yaml` 的带分类前缀 `do_not` |
| 只属于某个实例的禁止项 | 该实例文件的 `do_not`，必须提到具体标识 |
| 与具体契约类型无关的操作步骤/命令顺序 | `docs/playbooks/`、`docs/guides/` 或 `Makefile` |
| 跨类型的稳定事实、选型或设计原则 | [`contracts/README.md`](../../contracts/README.md) |
| 背景、取舍和历史 | `docs/adr/` |

`_meta.do_not` 不承载“怎么跑命令”的通用流程；只保留与该类型语义绑定的流程性边界（如路由地址不静默替换、架构例外显式登记）。通用迁移、版本升级步骤与错误码/权限点兼容红线已归 [`contract-change` playbook](../playbooks/contract-change.md) 与 [`architecture` guide](architecture.md)。

## 分类

每条 `_meta.do_not` 必须以分类前缀开头，分类与正文之间是一个空格：

| 前缀 | 回答的问题 | 例子 |
|---|---|---|
| `[设计]` | 这个类型的模型、选型、拆分或命名边界是什么？ | 枚举只收跨端共享值域；生命周期不建模 UI 状态 |
| `[流程]` | 这个类型的标识、地址或状态变更时要守什么顺序/稳定性边界？ | 路由地址变更保留旧路径的 redirect；架构例外在 tree 显式声明 |
| `[安全]` | 这个类型涉及哪些凭据、隐私、权限或泄露边界？ | PII 输出前脱敏；响应不暴露内部堆栈/SQL |

实例文件（`contracts/**` 中非 `_meta` 的 YAML）的 `do_not` 不加分类前缀。

## 审查清单

### 新增或修改一条 `do_not`

- [ ] 它是负面边界/禁止项，有明确动作或后果，不是背景说明。
- [ ] 它适用于整个类型，而不是单个场景；实例特有内容移到实例 `do_not`。
- [ ] 没有字段 `description`、字段约束、`rules`、checker 或测试已经覆盖同一约束。
- [ ] 不是通用操作步骤；若是，迁入 playbook/guide，而不是留在 `_meta`。
- [ ] 不是跨类型原则；若是，写入总 README。
- [ ] 分类选择符合上表，并写成 `[设计] ` / `[流程] ` / `[安全] ` 前缀格式。
- [ ] 已用 `rg` 检查同文件、其他 `_meta`、实例 `do_not` 与 README 是否有同句或近义句；运行 `make audit-do-not` 并复核提示。
- [ ] 若给出例外路径，例外必须是显式可审查的入口（如架构 tree 节点），不是口头放行。

### 修改字段、`rules`、checker 或 playbook 后

- [ ] 重读相关 `_meta.do_not`；已被机检或已由新 playbook 覆盖的条目删除，避免两套真相。
- [ ] `rules` 与 `implemented_by` 改动后运行生成与校验，确认不再声称一个已删除的规则。
- [ ] 新增/删除 `_meta` 类型时，确认新文件有非空、带分类前缀的 `do_not`；没有不可机检指导时先补机检，再写真正剩余的一条。

### 周期性复查

- [ ] `make audit-do-not` 查看分类计数，分类不是替代语义思考。
- [ ] 复核近似重复提示（LCS 相似度 ≥0.60；或短文本被更长的文本完整包含，且最短有效长度 ≥20、包含度 ≥0.85）：删重复、合并到更通用层，或确认两条确属不同类型的独立语义。
- [ ] `make contract-check` 通过（强制检查非空、分类前缀、完全重复）。

## 自动检查

| 命令 | 行为 |
|---|---|
| `make contract-check` | 强制每个 `_meta/*.yaml` 的 `do_not` 非空、字符串非空、分类前缀合法；强制全仓契约 `do_not` 与 README 条目归一化后完全重复；任何 `gen`/`index` 等结构校验也在此执行 |
| `make audit-do-not` | 只读提示：分类计数、跨 `_meta`/实例/README 的近似重复 pair（默认 LCS 阈值 0.60；或包含度 0.85 且最短长度 20；归一化后短于 12 个字符的条目不参与） |
| `cd scripts/cmd && go run ./audit_do_not -root ../.. -strict` | 有近似重复提示时退出 1；默认仅提示，不阻断 |

`make contract-check` 也会运行 `audit-do-not` 并打印提示；完全重复是错误，近似重复只供 review，没有自动豁免名单。
默认比较 `_meta`↔`_meta`、`_meta`↔实例、`_meta`↔README 与实例↔README；`-all` 额外比较实例↔实例，`-threshold` 可调整 LCS 阈值（必须在 (0,1]）。近似检测基于去掉分类前缀、Markdown 与标点后的文本；完全换述的语义重复仍需要人工判断，不能被 LCS 保证捕获。

## 近期已迁移到 playbook 的 `do_not`

- 数据迁移的生成/人工调整/文件名与破坏性扩展收缩流程：见 [`contract-change` §7](../playbooks/contract-change.md)。
- 外部版本升级后的 `make versions-report` 对账：见 [`contract-change` §7.1](../playbooks/contract-change.md)（与 [`architecture`](architecture.md) 的版本矩阵说明一致）。
- 错误码只增不改、权限点只增不改：见 [`contract-change` §2 兼容性红线](../playbooks/contract-change.md)。

## 剩余 `[流程]` 类条目复核（2026-12-25）

| 条目 | 结论 | 理由 |
|---|---|---|
| `plug.access.do_not`：新增/修改写入口同步设计访问策略 | 保留 `[流程]` | 这是 `plug.access` 对写入口的完整性责任；`access-coverage` 只机检写入口的审计覆盖，认证/限流仍需在新增写入口时同步设计。 |
| `plug.architecture.do_not`：特殊文件不放宽规则，tree 显式登记例外 | 保留 `[流程]` | 例外只能通过 architecture tree 的显式节点表达，是本类型契约可审查的一部分；已同步在 architecture guide 说明。 |
| `view.routes.do_not`：改地址保留旧路径 redirect 或新版本 | 保留 `[流程]` | 公开地址稳定性是路由类型自身的兼容边界；redirects 字段存在但旧地址映射无法机检。 |
