// Package audit：biz.queues.AuditEvent 的消费者边界：写入后端审计日志并隔离审计失败。
//
// 本文件当前是契约实现落点占位，尚未接入业务逻辑；实现时按对应契约的
// services/lifecycles/queries/rules 补齐，并增加覆盖成功、失败与边界条件的测试。
package queue
