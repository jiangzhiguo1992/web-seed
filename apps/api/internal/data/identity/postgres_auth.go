// postgres_auth.go：data.queries.auth 的持久化边界落点；接入时适配 sqlc 生成的 internal/generated/db。
//
// 本文件当前是契约实现落点占位，尚未接入业务逻辑；实现时按对应契约的
// services/lifecycles/queries/rules 补齐，并增加覆盖成功、失败与边界条件的测试。
package identity
