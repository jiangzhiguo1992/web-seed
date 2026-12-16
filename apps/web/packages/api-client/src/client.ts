import { errorCodes, operations, type OperationSpec } from './generated/operations.ts'
import type { OperationID, OperationTypes } from './generated/openapi.ts'

export type ApiOptions = {
  baseUrl?: string
  token?: () => string | null | undefined
  fetch?: typeof fetch
}

export class ApiError extends Error {
  readonly code: string
  readonly status: number

  constructor(code: string, status: number, message?: string) {
    super(message ?? code)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

export type ApiClient = {
  call: <K extends OperationID>(operation: K, params: OperationTypes[K]['request']) => Promise<OperationTypes[K]['response']>
  operations: Record<string, OperationSpec>
}

export function createApiClient(options: ApiOptions = {}): ApiClient {
  const baseUrl = (options.baseUrl ?? '').replace(/\/$/, '')
  const doFetch = options.fetch ?? fetch

  async function call(operation: string, params: Record<string, unknown> = {}): Promise<unknown> {
    const spec = operations[operation]
    if (!spec) {
      throw new ApiError('platform.errors.base.errors.COMMON_NOT_FOUND', 404, `unknown operation ${operation}`)
    }

    const rest: Record<string, unknown> = { ...params }
    let path = spec.path
    for (const name of spec.pathParams) {
      const value = rest[name]
      if (value === undefined || value === null || value === '') {
        throw new ApiError('platform.errors.base.errors.COMMON_BAD_REQUEST', 400, `missing path parameter ${name}`)
      }
      path = path.replace(`{${name}}`, encodeURIComponent(String(value)))
      delete rest[name]
    }

    const query = new URLSearchParams()
    for (const name of spec.queryParams) {
      const value = rest[name]
      if (value === undefined || value === null || value === '') continue
      query.set(name, String(value))
      delete rest[name]
    }

    const headers: Record<string, string> = { Accept: 'application/json' }
    let body: string | undefined
    if (spec.bodyKey) {
      body = JSON.stringify({ [spec.bodyKey]: rest })
      headers['Content-Type'] = 'application/json'
    } else if (spec.method !== 'get' && Object.keys(rest).length > 0) {
      body = JSON.stringify(rest)
      headers['Content-Type'] = 'application/json'
    }

    if (spec.auth === 'Bearer') {
      const token = options.token?.()
      if (token) headers.Authorization = `Bearer ${token}`
    }

    const url = `${baseUrl}${path}${query.size > 0 ? `?${query.toString()}` : ''}`
    const response = await doFetch(url, {
      method: spec.method.toUpperCase(),
      headers,
      body,
      credentials: 'include',
    })

    if (!response.ok) {
      const payload = (await response.json().catch(() => null)) as
        | { code?: unknown; msg?: unknown; error?: { code?: unknown } }
        | null
      const raw = payload?.code ?? payload?.error?.code
      const code =
        typeof raw === 'number'
          ? (errorCodes[raw] ?? `HTTP_${response.status}`)
          : typeof raw === 'string'
            ? raw.startsWith('platform.') ? raw : `platform.errors.${raw}`
            : `HTTP_${response.status}`
      const message = typeof payload?.msg === 'string' ? payload.msg : undefined
      throw new ApiError(code, response.status, message)
    }

    if (response.status === 204) return undefined
    const payload = await response.json().catch(() => undefined)
    if (payload && typeof payload === 'object' && 'code' in payload && 'data' in payload) {
      return (payload as { data: unknown }).data
    }
    return payload
  }

  return { call: call as ApiClient['call'], operations }
}
