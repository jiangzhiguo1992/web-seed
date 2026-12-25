// 契约生成的模型类型 + 前端错误类型 + 统一 HTTP 传输。
export * from './generated/model.ts'
export { ApiError } from './error.ts'
export { ApiTransport } from './transport.ts'
export type { ApiEnvelope, ApiFetcher, ApiMethod, ApiRequestOptions, ApiTransportOptions } from './transport.ts'
