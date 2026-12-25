// Package middleware 承载 plug.protocol.http.middleware 的请求管线实现。链顺序由契约 chain 固定；server.go 已落地的 requestId/traceId/problemWriter/realIp/accessLog/recoverer 仍为当前运行实现，本包为后续拆分职责的落点。
package middleware
