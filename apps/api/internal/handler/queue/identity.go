// queue.go：biz.queues.TokenIssued 的消费者边界：由 RecordIssued 消费 token_issued 并写审计。
//
// 本文件当前是契约实现落点占位，尚未接入业务逻辑；实现时按对应契约的
// services/lifecycles/queries/rules 补齐，并增加覆盖成功、失败与边界条件的测试。
package queue
