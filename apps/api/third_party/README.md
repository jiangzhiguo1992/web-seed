# apps/api/third_party

按 [golang-standards/project-layout](https://github.com/golang-standards/project-layout) 的 `/third_party` 说明：外部辅助工具、fork 的代码与其他第三方工具（例如需要内嵌的 Swagger UI、外部 UI 资源等）。

普通 Go 依赖走 `go.mod`/`go.sum`（需要 vendoring 时放 `vendor/`），不要放这里。当前本目录没有第三方源码；后续如 fork/复制第三方代码，必须在此记录来源 URL、版本、许可证与本地改动原因，并同步 `contracts/plug/versions.yaml` 的相关版本/来源约束。
