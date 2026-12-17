# ADR 0057：relations 的目录下同名文件映射用 {name} 通配文件模板表达，目录不作为关系端点
- 2026-12-17 后续变更：[ADR 0058](0058-platform-architecture-apps-scope-final.md) 重申 architecture 只负责 apps 目录，移除所有 apps 外 relations（含目录/模板示例仅作历史记录）；`{name}` 通配文件模板与规则域机制保留

- 状态：已采纳（修正 ADR 0056 的「目录对」关系形态；tree 规则域、`.gitkeep` 忽略与 apps-only 范围不变）
- 日期：2026-12-17
- 关联：`contracts/platform/architecture.yaml`、`contracts/_meta/platform.architecture.yaml`、`scripts/cmd/internal/check/architecture.go`、`scripts/cmd/internal/check/architecture_contract_test.go`

## 背景

ADR 0056 把 `primary: contracts/data/tables`、`mapped: [ contracts/data/entities ]` 这类目录对当作一种 relations 形态，checker 按目录递归镜像文件。这会带来两种歧义：

1. 阅读上容易误解为「整个目录级别」的级联（目录整体存在/删除/任意子目录结构都跟随），而实际想表达的是「tables 下每个文件在 entities 下有同名文件」的文件级映射；
2. checker 需要额外的目录递归/缺失/孤儿分支，且与 `{name}` 模板能力重叠，同一个语义有两种写法。

用户指出应写成 `primary: contracts/data/tables/{name}`、`mapped: [ contracts/data/entities/{name} ]`，用 `{name}` 指明这是目录下通配文件的映射。

## 决策

1. **relations 只接受文件路径或含 `{name}` 通配占位符的文件路径模板**；目录路径不再是合法端点。若 primary 或 mapped 指向目录，checker 报 `architecture-relation` 配置错误并提示改写为 `dir/{name}` 模板。
2. `{name}` 匹配单个路径段（`[^/]+`）：在 `contracts/data/tables/{name}` 中捕获完整文件名（如 `account.yaml`、`_base.yaml`）；模板可后接固定扩展名/后缀（如 `{name}.yaml`、`{name:pascal}Page.generated.ts`），也支持 `{name:pascal|camel|snake|kebab}` 可逆大小写变换。mapped 占位符集合必须与 primary 一致，主模板占位符不得带变换。
3. 五条契约文件映射恢复/改为 `{name}` 通配模板：
   - `table-entity`: `contracts/data/tables/{name}` → `contracts/data/entities/{name}`
   - `error-i18n`: `contracts/platform/errors/{name}` → `contracts/platform/i18n/{name}`
   - `service-query`: `contracts/capabilities/services/{name}` → `contracts/data/queries/{name}`
   - `http-protocol-scenario`: `contracts/capabilities/protocols/http/{name}` → `contracts/scenarios/protocols/http/{name}`
   - `service-scenario`: `contracts/capabilities/services/{name}` → `contracts/scenarios/tables/{name}`
   - `page-renderer` 继续使用 `contracts/features/pages/{name}.yaml` → `apps/web/admin/src/generated/{name:pascal}Page.generated.ts`
   - apps 内同源生成物保持字面文件映射。
4. 删除 checker 的目录镜像专用分支与测试，只保留字面文件对、模板正反向扫描/逆推/冲突检测；audit 复用的 `ArchitectureRelationFindings` 同步只返回文件缺失/孤儿 mapped。
5. **真实映射补充**：把 gen-errors 的 docs/contracts/generated/errors.md、gen-styles 的 styles.md/style-preview.html 纳入对应生成物组；补充 config-output（contracts/platform/configs.yaml → apps/api/internal/generated/config_gen.go）、rbac-output（contracts/platform/rbac.yaml → docs/contracts/generated/rbac.md）与 api-client-outputs（openapi.ts ↔ operations.ts）三条同源产出关系。
6. **规则域边界排查与修复**：显式声明的特殊目录是独立规则域边界，父目录的 `dir_file_formats` 只约束隐式规则域，不向下穿透显式目录（修复 growth 递归误伤显式特殊目录内文件的问题）；补充隐式目录/文件 public/import 边界、显式父目录 `public=false` 阻断、依赖作用域可覆盖未来隐式模块目录等测试。`dependencies` 仍只允许 apps 目录，可引用由 `dir_naming` 隐式覆盖的目录；`tree` 中 `.gitkeep` 仍不参与任何校验。

## 后果

- relations 的语义单一：每个命中 primary 模板的文件映射到一个 mapped 文件；目录下通配文件映射无需枚举且不会误读为目录级关系。
- 目录端点直接在 `contract-check` 阶段被拒绝并得到 `{name}` 改写提示，避免静默按目录递归解释。
- 隐式规则域在显式特殊目录处停止，特殊目录可使用与父目录不同的文件规则而不被父规则误伤。
