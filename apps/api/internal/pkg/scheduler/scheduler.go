// Package scheduler 是 biz.crons 的调度适配层：按 UTC cron、misfire=skip、
// overlap=forbid 运行服务，并接收 plug.inits.backend 的 start/stop 编排。
// 当前为契约落点占位，尚未启动任务。
package scheduler
