// 契约生成的模型类型 + 按 operation ID 调用的 fetch transport。
export * from './generated/model.ts'
export * from './generated/operations.ts'
export * from './generated/openapi.ts'
export { ApiError, createApiClient } from './client.ts'
export type { ApiClient, ApiOptions } from './client.ts'
