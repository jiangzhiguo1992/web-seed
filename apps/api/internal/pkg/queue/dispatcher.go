// dispatcher.go 负责消费者注册、并发上限、执行超时、租约续期、指数退避与死信。
// 消费逻辑归业务模块，composition 只做显式注册；当前为契约落点占位。
package queue
