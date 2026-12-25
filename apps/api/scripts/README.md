# apps/api/scripts

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/scripts` 说明：用于执行构建、安装、分析等操作的脚本，目的是让仓库根 `Makefile` 保持简短；根 `Makefile` 与仓库级 `scripts/` 仍是全仓任务入口。

本应用中，原 `db/` 已按约定整体改名为 `scripts/`，当前直接承载数据库操作脚本与 SQL 资产：

- `schema.sql`：`make gen-db` 从 `contracts/data/tables` 生成的 PostgreSQL 目标态 DDL（sqlc schema 输入）；禁止手改。
- `migrations/`：由 `make gen-db` 生成的迁移基线（当前 `0001_baseline.sql`）；后续变更按时间戳新增迁移文件，禁止手改。
- `tables/`：sqlc 查询源（按表/域组织的 SQL），每个 `data.queries.<module>` 契约一个同名 `.sql` 文件；新增 module 时新增文件。
- `sqlc.yaml` 留在 module 根，路径指向 `scripts/schema.sql` 与 `scripts/tables`，生成输出在 `internal/data/sqlc/`。

后续应用级构建/检查/分析脚本也放本目录，并保持根 `Makefile` 只是简单转发；脚本自身不要偷偷成为第二套契约或构建入口。
