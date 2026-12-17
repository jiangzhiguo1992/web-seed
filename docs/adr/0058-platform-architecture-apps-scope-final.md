# ADR 0058：platform.architecture 的范围最终收口为仅 apps 目录

- 状态：已采纳（澄清并取代 ADR 0056/0057 中把 relations 扩展到 contracts/docs 等 apps 外路径的结论；`{name}` 通配文件模板与规则域隐式子目录机制保留）
- 日期：2026-12-17
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/audit_architecture/main.go`

## 背景

前两轮曾按照「relations 可表达 tables↔entities 等映射」的讨论，把 relations 扩展为仓库级映射，写入了 contracts 之间的映射以及 docs/contracts/generated 等产物。但用户再次明确：**architecture 只负责 apps 目录下的约束，apps 目录之外的不管**。因此 architecture 中出现任何 contracts/docs/scripts 等路径都超出了其职责，应由其他契约/生成器/工具自行负责。

## 决策

1. **范围唯一**：`platform.architecture` 的 `tree`、`dependencies`、`relations` 全部只允许 `apps/` 路径；`apps/` 之外的内容不定义、不校验、不遍历。
   - tree 唯一根为 `apps`；
   - dependencies 仅 apps 内目录；
   - relations 的 primary/mapped 只允许 `apps/` 内文件或含 `{name}` 通配占位符的文件路径模板，模板骨架与渲染结果都必须在 `apps/` 内；越界直接在 `architecture-relation` 报错。
2. **relations 只保留 apps 内约束**：删除 `table-entity`、`error-i18n`、`service-query`、`http-protocol-scenario`、`service-scenario`、`page-renderer` 等以 contracts 为 primary/mapped 的关系，删除 config-output（primary 在 contracts）、rbac-output（mapped 在 docs）及 error-outputs/style-outputs 里的 docs 输出映射；仅保留 6 条 apps 内同一生成器同源产物映射：model-outputs、db-outputs、error-outputs、style-outputs、page-aggregate-outputs、widget-outputs；api-client-outputs（openapi.ts↔operations.ts）因来自不同生成器/输入，不满足 primary↔mapped 语义，复核后移除。
   - contracts 目录之间的一对一映射（tables/entities 等）不属于 architecture，由负责这些契约的校验/生成工具处理；
   - 页面契约→renderer 级联也不在 architecture 中声明，仍由 `gen_pages` 的新增/删除/陈旧 renderer 检测负责（上一轮已加）。
3. **relations 语法保留**：字面文件对与 `{name}` 通配文件路径模板（匹配单个路径段，可捕获完整文件名或后接后缀，支持可逆大小写变换）；目录路径不是合法端点，遇到时报错并提示用 `dir/{name}` 模板。所有模板仍必须在 apps 内。
4. **规则域与 `.gitkeep` 保持现口径**：`apps/` 内隐式文件/目录规则域、显式特殊节点例外、`.gitkeep` 不进入 tree 且不参与任何校验；显式特殊目录为独立规则域边界。
5. 同步更新 checker、meta/README/playbook/guide、测试断言与规则映射；`contract-check` 对非 apps 的 relation 路径、tree/dependency 路径一律报错。

## 后果

- platform.architecture 只描述 apps 源码架构；apps 外的契约/文档/脚本结构变动不会触发 architecture 约束，也不会写入 architecture。
- 非 apps 的映射关系不再由 architecture 承担；当前仅保留 apps 内 6 条同生成器 relations 作为源码生成物完整性校验。未纳入 relations 的 apps 生成物（config_gen.go、页面 renderer、openapi.ts/operations.ts）均没有 apps 内同生成器 primary，由各自生成器 `-check`/陈旧文件检查负责。
