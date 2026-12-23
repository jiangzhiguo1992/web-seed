import type { CommandItem } from '@webseed/ui-kit'
import { openCommonToast } from './common-toast.ts'

// 当前账号动作的唯一实现：命令面板与页面按钮共享同一套动作与文案。
export function useAccountActions() {
  const commands: CommandItem[] = [
    { label: '刷新 JWT', value: 'refresh', keywords: 'token' },
    { label: '退出登录', value: 'logout', keywords: 'auth' },
  ]

  const refresh = () => openCommonToast('JWT 已刷新', 'success')
  const logout = () => openCommonToast('已退出登录')
  const onCommand = (value: string) => {
    if (value === 'refresh') refresh()
    else if (value === 'logout') logout()
  }

  return { commands, refresh, logout, onCommand }
}
