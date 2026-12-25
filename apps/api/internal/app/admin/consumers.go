package admin

// 本文件是 biz.queues 消费者的显式装配落点：
// TokenIssued -> identity.RecordIssued，NotifyDeleted -> identity.NotifyDeleted，
// AuditEvent -> audit.Record。消费失败按契约的 retry/dead_letter 策略处理；
// 当前仅完成队列适配层与模块边界规划，尚未启动消费者。
