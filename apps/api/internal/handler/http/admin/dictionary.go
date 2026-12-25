package admin

// 本文件将实现 HTTP 契约 biz.protocols.http.dictionary 的请求解析、服务调用与响应映射。
// 目标业务边界：internal/service/dictionary + internal/data/dictionary。
// 契约中的路径、方法和 response 映射以 contracts/biz/protocols/http/dictionary.yaml 为准；
// 在业务能力可用前不要挂载该适配器，避免出现“路由成功但业务为空”的假实现。
