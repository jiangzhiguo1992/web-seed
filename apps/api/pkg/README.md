# apps/api/pkg

project-layout 的 `/pkg`：**可被本仓库之外的 Go 代码导入的公共契约包**。只放契约生成或契约错误语义中与运行时无关、可稳定复用的类型，不放数据库、HTTP、队列等适配器。

| 包 | 内容 | 为什么放这里 |
|---|---|---|
| `pkg/model` | `model_gen.go`：由 `data.entities` / `data.enums` / `data.tables` 全量生成的读模型与枚举 | 外部消费者（未来的独立工具/服务、contract 客户端）只需要这些纯数据类型，不应耦合 `internal` |
| `pkg/errcode` | `errors_gen.go`：由 `plug.errors` + HTTP response + i18n 生成并导出的错误码/错误目录 | 错误码是跨语言、跨进程的稳定契约；可被外部 Go 服务映射，无需 import `internal/pkg` |
| `pkg/apperr` | `Error` 错误载体（`Code` / `Error()` / `ErrorCode()`） | 业务服务与外部调用方共享的轻量错误协议 |

边界：

- `pkg/*` 只能依赖 Go 标准库、`pkg/model`、`pkg/errcode` 这类契约公共类型；不得 import `internal/*`，不得依赖 pgx/redis/chi 或连接池。
- 数据库、HTTP、队列、缓存、对象存储、调度、RBAC 策略、i18n 运行时等私有技术适配全部留在 `apps/api/internal/pkg/`；`internal/pkg` 不 import service/data，业务实现可以 import 它但不能反向。
- 业务服务、仓储、handler、composition root 留在 `internal/*`；它们不是公共 API，不因为 `pkg` 存在就上移。
- `make contract-check` 的 `apps.api.pkg.*` 节点必须登记（`kind`/`contracts`/`skeleton` 由索引校验）：`model`、`errcode` 为 `generated`，`apperr` 为 `contract`（同时错误码目录是生成物）；新增公共包前先确认外部消费者并同步索引与测试。
