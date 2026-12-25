// 字典浏览、创建、移动与导入流程（view.flows.dictionary） 的前端实现边界。
// 由页面通过 FSD 公共 API 消费；具体 operation 走本 feature 的 api segment 与 entities 模型，
// 不直接访问 data.* 契约，不在组件内绕过 HTTP 契约拼请求。
export {}
