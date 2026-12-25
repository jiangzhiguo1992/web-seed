import { reactive, readonly } from 'vue'

interface SessionState {
  accountId: number | null
  accessToken: string | null
}

// access JWT 只驻留内存（plug.configs.frontend.security.token.access_storage=memory）。
const state = reactive<SessionState>({ accountId: null, accessToken: null })

export const session = readonly(state)

export function signIn(accountId: number, accessToken: string): void {
  state.accountId = accountId
  state.accessToken = accessToken
}

export function clearSession(): void {
  state.accountId = null
  state.accessToken = null
}
