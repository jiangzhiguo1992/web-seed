import { ApiError } from '@webseed/api-client'
import { apiError } from '../generated/errors.ts'

// 前端自产生错误（errors[].kind = frontend）的消费入口：
// 文案来自生成的 errors.ts，没有 HTTP bizCode/status，不经过 API transport。
export function frontendError(code: string): ApiError {
  const entry = apiError(code)
  if (!entry || entry.bizCode !== undefined) {
    throw new Error(`not a frontend error code: ${code}`)
  }
  return new ApiError(code, 0, entry.message)
}

export function frontendErrorMessage(error: unknown): string {
  const code = (error as { code?: unknown })?.code
  if (typeof code === 'string') {
    const entry = apiError(code)
    if (entry && entry.bizCode === undefined) return entry.message
  }
  return error instanceof Error ? error.message : String(error)
}
