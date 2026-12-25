# apps/api/test

project-layout 的 `/test` 位置：额外的外部集成测试与测试数据。

当前与实现强绑定的 Go 单元测试按 Go 惯例与源码同包（`*_test.go`）。以后需要跨进程或外部依赖的 API 集成测试、契约探针、HTTP fixture 与测试数据放在本目录（如 `test/integration/`、`test/testdata/`）；单元测试不需要迁移到这里。
