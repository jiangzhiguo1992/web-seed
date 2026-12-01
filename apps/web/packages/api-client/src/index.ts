// 契约生成的模型类型 + 按 operation ID 调用的 fetch transport。
export * from './generated/model'
export * from './generated/operations'
export * from './generated/openapi'
export { ApiError, createApiClient } from './client'
export type { ApiClient, ApiOptions } from './client'
