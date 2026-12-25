// Package access 消费 plug.access 与 plug.rbac：入口限流滑动窗口、限流失败关闭与维度计数。
// 限流只挂在 HTTP 入口管线，不进入 service；当前为契约落点占位。
package access
