import { ApiTransport } from '@webseed/api-client'

let accessTokenProvider: () => string | null = () => null

// shared 层不能 import entities：由 app/providers 在启动时注入 token 读取函数。
export function configureApiAuth(provider: () => string | null): void {
  accessTokenProvider = provider
}

// admin 唯一 API 传输实例；业务页面与 feature 只能经由这里，不直接调用 fetch。
export const apiTransport = new ApiTransport({
  baseUrl: '',
  getAccessToken: () => accessTokenProvider(),
})
