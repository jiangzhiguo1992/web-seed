import { clearSession, session } from '../../entities/session'
import { configureApiAuth } from '../../shared/api/index.ts'

// plug.inits.frontend.admin._prepare：启动时清理上一次会话的内存状态，并把会话注入 API transport。
// _profile 恢复当前账号需要接入 view.flows.auth.operations.profile 后再调用，当前不伪造登录态。
export function bootstrapAdminApp(): void {
  clearSession()
  configureApiAuth(() => session.accessToken)
}
