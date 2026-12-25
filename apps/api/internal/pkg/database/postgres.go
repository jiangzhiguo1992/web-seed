// Package database 提供 PostgreSQL 连接、事务与健康检查适配（data.storage 的 postgres 部分）。
// 具体连接池从 internal/pkg/config/config_gen.go 的配置默认值装配；业务模块只依赖仓储接口。
package database
