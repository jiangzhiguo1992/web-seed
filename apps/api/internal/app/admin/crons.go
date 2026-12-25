package admin

// 本文件是 biz.crons + plug.inits.backend 的启动装配落点：
// 生命周期启动时创建 scheduler，并按契约注册 CleanupStaleUploads、ExpireTokens、
// PurgeExpired、Cleanup；关闭时停止接收新触发并等待在途任务结束。
// 当前仅完成调度器与 cron 边界的目录规划，尚未启动任务。
