package httpserver

// request.go 是 plug.protocol.http.request 的适配落点：统一请求头、Content-Type、
// 请求体/上传上限和 StrictServer 输入结构的接入。不能从 handler 直接读取未声明的 query/header。
