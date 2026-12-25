# apps/api/init

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/init` 说明：systemd、upstart、sysv 等系统初始化与 runit、supervisord 等进程管理器的配置。

本仓库默认用 `deploys/compose.yaml` 做本地依赖、用 `deploys/api/Dockerfile` 打容器镜像（distroless 内直接运行 `cmd/admin`），因此容器部署不需要本目录。这里的模板面向虚拟机/裸机的进程托管：`systemd/admin.service.example` 给出 admin API 的 unit 示例（复制到 `/etc/systemd/system/admin.service` 后按环境修改路径和 `EnvironmentFile`）；其他 init 系统需要时再补同构模板。
