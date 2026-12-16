# 0050 契约工具链 YAML 解析统一迁移到 go.yaml.in/yaml/v4
> 2026-12-16 后续变更：[ADR 0052](0052-platform-architecture-tree-contract.md) 将架构契约合并为单例 `platform.architecture`（全量 tree + relations + dependencies）；本文涉及的旧 layout/dependencies 路径与字段仅作历史记录。


- 状态：Accepted（2026-12-16 已实施）
- 日期：2026-12-16
- 关联：`scripts/cmd/go.mod`、`scripts/cmd/go.sum`、`scripts/cmd/**/*.go`、`contracts/platform/architecture/dependencies.yaml`、`contracts/platform/versions.yaml`、`scripts/cmd/internal/check/versions_test.go`
- 修订：[ADR 0049](0049-platform-versions-groups-and-identifiers.md) 中版本矩阵的 YAML 与 pgx/sqlx 选型说明。

## 背景

- `scripts/cmd` 直接依赖 `gopkg.in/yaml.v3 v3.0.1`，59 个 Go 文件导入它，其中 19 个文件操作 `yaml.Node` AST 做字段顺序、引号风格与源码位置校验。`go.yaml.in/yaml/v4 v4.0.0` 仅由 `kin-openapi` 间接引入，项目并未主动统一到 v4。
- `gopkg.in/yaml.v3` 是 Go 解析库的旧大版本（不是 YAML 文件格式版本）；上游 v2/v3 API 已冻结、仅接受安全修复，v4 为活跃开发版本，并与 v3 高度兼容。
- 新项目继续直接依赖旧大版本缺乏合理理由；此前契约中“现有代码大量基于 yaml.v3 节点、迁移成本高”只说明不采用 AST 模型不同的 `goccy/go-yaml`，不能作为停留在 v3 的依据。
- 版本矩阵中 `pgx` 的 `sqlx` 说明也需修正：`sqlx` 是 `database/sql` 扫描扩展而非数据库驱动，不构成 pgx 在 MySQL 场景下的同层替代。

## 决策

1. **统一 v4 导入**：`scripts/cmd` 下 59 个 Go 文件全部改用 `go.yaml.in/yaml/v4`，不保留 `gopkg.in/yaml.v3` 导入或兼容别名。
2. **依赖与契约同步**：`scripts/cmd/go.mod` 将 `go.yaml.in/yaml/v4 v4.0.0` 提升为直接依赖并移除 `gopkg.in/yaml.v3`；`go mod tidy` 同时清理了不再需要的 `github.com/kr/pretty`、将 `jsonschema/v6` 归为间接依赖。版本矩阵删除 `yaml_v3` 与 `kr_pretty` 行，`yaml_v4` 记录 `github.com/goccy/go-yaml` 为 forbidden；`contracts/platform/architecture/dependencies.yaml` 的 tools 层白名单改为 `go.yaml.in/yaml/v4`。
3. **说明修正**：`pgx` 两行的 `github.com/jmoiron/sqlx` forbidden 原因改写为“`database/sql` 扫描扩展而非驱动，可与 `pgx/stdlib` 叠加；若未来只用 MySQL 应先更换 MySQL 驱动再评估是否引入 `sqlx`”。
4. **不兼容旧版本**：不保留旧 YAML 库导入、备用依赖或读取旧依赖矩阵行的分支。`go.sum` 中可能仍出现 `gopkg.in/yaml.v3` 的校验和，它来自 `kin-openapi` / `pgx` 等上游模块自身的传递模块图，不是本仓库代码导入或直接依赖；`go mod tidy` 后无法从校验和中消除。

## 影响

- 契约工具链只保留一个 YAML 解析库 `go.yaml.in/yaml/v4`；生成器、校验器、测试与文档都按 v4 编译运行。
- 版本报告依赖数更新为 apps.api 9 / apps.web 19 / scripts.cmd 9，共 37 行；forbidden 记录仍为 20 个条目 56 条（`yaml_v3` 的 1 条迁至 `yaml_v4`，`sqlx` 保留并修正原因）。
- 验证：`scripts/cmd` 全部 Go 测试、`make contract-check`、`make gen-check`、`make versions-report`、`scripts/check-docs.sh` 全部通过；源码与直接依赖中不再存在 `gopkg.in/yaml.v3` / `yaml_v3`。

## 迁移复核

- 经典入口保持 v3 输出语义：`yaml.NewEncoder` 使用 v3 兼容输出设置，`yaml.Marshal` 使用 v3 默认值并保持不限行宽；在 `SetIndent(2)` 下脚手架缩进、flow 排版与双引号风格均保持一致，`make gen-check` 无生成物差异。
- 工具链没有依赖 Node 类型的 `UnmarshalYAML(*yaml.Node)` 自定义钩子；仅有的 `MarshalYAML` 脚手架方法在 v4 下通过现有测试。没有对旧 `*yaml.TypeError` 的类型断言；严格解码 `KnownFields(true)` 仍拒绝未知字段。
- 重复键检测、引号/flow 样式检查、`yamlcmp` 语义比较等现有测试全部通过；补充了 `contractspec` classic 编解码格式与 strict 字段测试、`yamlcmp` 引号与数字标量区分测试，以及版本契约中数字版本必须加引号的 schema 类型测试。
