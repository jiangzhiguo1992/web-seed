import { ApiError } from './error.ts'

export type ApiMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface ApiRequestOptions {
  method?: ApiMethod
  query?: Record<string, string | number | boolean | null | undefined>
  body?: unknown
  signal?: AbortSignal
}

export interface ApiEnvelope<T> {
  code: number
  msg?: string
  data?: T
}

export type ApiFetcher = (input: string, init?: RequestInit) => Promise<Response>

export interface ApiTransportOptions {
  baseUrl?: string
  fetcher?: ApiFetcher
  getAccessToken?: () => string | null
}

// 唯一的前端 HTTP 传输边界：统一 Bearer 注入、query 序列化、{code,msg,data} 信封与 ApiError。
export class ApiTransport {
  private readonly baseUrl: string
  private readonly fetcher: ApiFetcher
  private readonly getAccessToken: () => string | null

  constructor(options: ApiTransportOptions = {}) {
    this.baseUrl = options.baseUrl ?? ''
    this.fetcher = options.fetcher ?? ((input, init) => fetch(input, init))
    this.getAccessToken = options.getAccessToken ?? (() => null)
  }

  async request<T>(path: string, options: ApiRequestOptions = {}): Promise<T> {
    const search = new URLSearchParams()
    for (const [key, value] of Object.entries(options.query ?? {})) {
      if (value !== undefined && value !== null) search.set(key, String(value))
    }
    const query = search.toString()
    const headers: Record<string, string> = { Accept: 'application/json' }
    if (options.body !== undefined) headers['Content-Type'] = 'application/json'
    const token = this.getAccessToken()
    if (token) headers.Authorization = `Bearer ${token}`

    const response = await this.fetcher(`${this.baseUrl}${path}${query ? `?${query}` : ''}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    })

    const text = await response.text()
    let payload: unknown = null
    if (text !== '') {
      try {
        payload = JSON.parse(text)
      } catch {
        payload = text
      }
    }
    const envelope = isEnvelope<T>(payload) ? payload : undefined
    if (!response.ok || (envelope !== undefined && envelope.code !== 0)) {
      throw new ApiError(String(envelope?.code ?? response.status), response.status, envelope?.msg)
    }
    if (response.status === 204) return undefined as T
    return envelope !== undefined ? (envelope.data as T) : (payload as T)
  }
}

function isEnvelope<T>(value: unknown): value is ApiEnvelope<T> {
  return typeof value === 'object' && value !== null && 'code' in value
}
