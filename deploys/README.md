# deploys

环境级部署资产统一放在这里；应用目录只保留代码与构建上下文自己的忽略文件。

- `compose.yaml`：本地依赖编排（PostgreSQL 17、Redis 8，`profiles: ["core"]`）。
- `api/Dockerfile`：构建上下文 `apps/api`，`docker build -f deploys/api/Dockerfile apps/api`。
- `web/Dockerfile`：构建上下文 `apps/web`，`docker build -f deploys/web/Dockerfile apps/web`。
- `.dockerignore` 属于各自构建上下文根：`apps/api/.dockerignore` 与 `apps/web/.dockerignore`。

不要在仓库根目录新增 `compose.yaml`、`Dockerfile`、`.dockerignore` 或依赖目录；根目录边界由
`contracts/platform/architecture.yaml` 的 `tree` 根节点约束，`make contract-check` 会拒绝未登记条目。

校验入口：

- `make deploy-check`：静态解析 Dockerfile 的构建上下文与 `COPY` 源路径，并执行
  `docker compose --profile core -f deploys/compose.yaml config -q`（CI `deploys` job 使用）。
- `make deploy-build`：在 `deploy-check` 之上执行
  `docker build -f deploys/api/Dockerfile -t web-seed-api:local apps/api` 与
  `docker build -f deploys/web/Dockerfile -t web-seed-web:local apps/web`；需要可用的 Docker daemon 与镜像仓库网络。
