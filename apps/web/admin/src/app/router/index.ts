import { computed, readonly, ref } from 'vue'
import { homePath, matchAdminRoute, notFoundRoute } from './routes'
import { normalizeAdminPath } from './match'

const currentPath = ref('/')
let installed = false

if (typeof window !== 'undefined') {
  currentPath.value = normalizeAdminPath(window.location.pathname)
  if (currentPath.value === '/') {
    window.history.replaceState(null, '', homePath)
    currentPath.value = homePath
  }
}

export function navigate(path: string): void {
  if (typeof window === 'undefined') return
  const next = normalizeAdminPath(path)
  if (next === currentPath.value) return
  window.history.pushState(null, '', next)
  currentPath.value = next
  window.scrollTo({ top: 0 })
}

// 安装浏览器历史监听；由 main.ts 在挂载前调用，避免模块求值阶段重复绑定。
export function installAdminRouter(): void {
  if (installed || typeof window === 'undefined') return
  installed = true
  window.addEventListener('popstate', () => {
    currentPath.value = normalizeAdminPath(window.location.pathname)
  })
}

export function useAdminRoute() {
  return computed(() => {
    if (currentPath.value === '/') return matchAdminRoute(homePath)
    return matchAdminRoute(currentPath.value) ?? notFoundRoute
  })
}

export const currentAdminPath = readonly(currentPath)
