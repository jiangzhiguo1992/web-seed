# apps/api/pkg

project-layout 的 `/pkg` 是**允许外部项目导入的库代码**目录。本应用当前没有对外发布的稳定 Go 库：普通业务与基础设施分别放在 `internal/<feature>` 与 `internal/pkg`，因此这里暂不创建假的公共包。

只有出现真实的外部消费者、愿意承担兼容性承诺时才将库放到这里，并同步版本/兼容性文档。
