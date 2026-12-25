# apps/api/tools

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/tools` 说明：支撑本项目开发的工具程序；这些工具可以 import `apps/api` 的 `pkg` 与 `internal`（同属 `apps/api` 父目录，满足 Go internal 规则）。

仓库级契约工具链固定在根 `scripts/cmd/`（独立 Go module）。本目录预留给应用级维护工具，例如后续的种子数据导入器、迁移检查器或本地可观测性辅助程序：每个工具一个独立 `main` 包子目录，不能成为运行时依赖，也不承载业务 service。当前没有已实现工具，新增时同步 apps 索引。
