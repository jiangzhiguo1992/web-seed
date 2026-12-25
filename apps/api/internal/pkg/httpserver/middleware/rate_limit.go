package middleware

// rateLimit：按 plug.access 的 global/ip/account/device 维度做滑动窗口限流；存储故障失败关闭。
