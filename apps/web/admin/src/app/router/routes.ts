import { defineAsyncComponent, type Component } from 'vue'
import { normalizeAdminPath, sortRoutesBySpecificity } from './match'

export type AdminLayoutKind = 'app' | 'auth'
export type AdminRouteKind = 'page' | 'iframe' | 'popup'

export interface AdminRouteRecord {
  id: string
  contractId: string
  path: string
  title: string
  layout: AdminLayoutKind
  kind: AdminRouteKind
  component: Component
}

// 路由来源：contracts/view/routes.yaml；页面/弹窗/内联容器来源为对应 view.* 契约。
// 未注册独立路径的 page 容器（dictionary_create、dictionary_import、attachment_upload）
// 由父页面以 page_in 打开，不在这里另造 URL。
export const adminRoutes: AdminRouteRecord[] = [
  {
    id: 'account_list',
    contractId: 'view.pages.account_list',
    path: '/account',
    title: '账号列表',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/account-list/index.ts')),
  },
  {
    id: 'dictionary_list',
    contractId: 'view.pages.dictionary_list',
    path: '/dictionary',
    title: '字典列表',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/dictionary-list/index.ts')),
  },
  {
    id: 'attachment_list',
    contractId: 'view.pages.attachment_list',
    path: '/account/:id/attachments',
    title: '附件列表',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/attachment-list/index.ts')),
  },
  {
    id: 'account_create',
    contractId: 'view.pages.account_create',
    path: '/account/new',
    title: '新建账号',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/account-create/index.ts')),
  },
  {
    id: 'account_detail',
    contractId: 'view.pages.account_detail',
    path: '/account/:id',
    title: '账号详情',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/account-detail/index.ts')),
  },
  {
    id: 'account_security',
    contractId: 'view.pages.account_security',
    path: '/account/:id/security',
    title: '账号认证安全',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/account-security/index.ts')),
  },
  {
    id: 'login',
    contractId: 'view.pages.login',
    path: '/login',
    title: '登录',
    layout: 'auth',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/login/index.ts')),
  },
  {
    id: 'current_account',
    contractId: 'view.pages.current_account',
    path: '/me',
    title: '当前账号',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/current-account/index.ts')),
  },
  {
    id: 'dictionary_detail',
    contractId: 'view.pages.dictionary_detail',
    path: '/dictionary/:id',
    title: '字典详情',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/dictionary-detail/index.ts')),
  },
  {
    id: 'dictionary_code_detail',
    contractId: 'view.pages.dictionary_code_detail',
    path: '/dictionary/code/:code',
    title: '字典编码详情',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/dictionary-code-detail/index.ts')),
  },
  {
    id: 'attachment_detail',
    contractId: 'view.pages.attachment_detail',
    path: '/attachment/:id',
    title: '附件详情',
    layout: 'app',
    kind: 'page',
    component: defineAsyncComponent(() => import('../../pages/attachment-detail/index.ts')),
  },
  {
    id: 'attachment_guide',
    contractId: 'view.iframes.attachment_guide',
    path: '/attachment/guide',
    title: '附件上传规范',
    layout: 'app',
    kind: 'iframe',
    component: defineAsyncComponent(() => import('../../pages/attachment-guide/index.ts')),
  },
  {
    id: 'account_filter_drawer',
    contractId: 'view.popups.account_filter_drawer',
    path: '/account/filter',
    title: '账号筛选',
    layout: 'app',
    kind: 'popup',
    component: defineAsyncComponent(() => import('../../features/account/index.ts').then((m) => m.AccountFilterDrawer)),
  },
  {
    id: 'account_delete_confirm',
    contractId: 'view.popups.account_delete_confirm',
    path: '/account/:id/delete',
    title: '确认删除账号',
    layout: 'app',
    kind: 'popup',
    component: defineAsyncComponent(() => import('../../features/account/index.ts').then((m) => m.AccountDeleteConfirm)),
  },
  {
    id: 'common_toast',
    contractId: 'view.popups.common_toast',
    path: '/common/toast',
    title: '通用轻提示',
    layout: 'app',
    kind: 'popup',
    component: defineAsyncComponent(() => import('../../shared/ui/index.ts').then((m) => m.CommonToast)),
  },
  {
    id: 'common_alert',
    contractId: 'view.popups.common_alert',
    path: '/common/alert',
    title: '通用提示框',
    layout: 'app',
    kind: 'popup',
    component: defineAsyncComponent(() => import('../../shared/ui/index.ts').then((m) => m.CommonAlert)),
  },
]

export const homePath = '/account'

export const notFoundRoute: AdminRouteRecord = {
  id: 'not_found',
  contractId: 'view.pages.not_found',
  path: '',
  title: '页面不存在',
  layout: 'app',
  kind: 'page',
  component: defineAsyncComponent(() => import('../../pages/not-found/index.ts')),
}

const orderedRoutes = sortRoutesBySpecificity(adminRoutes)

export function matchAdminRoute(path: string): AdminRouteRecord {
  const normalized = normalizeAdminPath(path)
  return orderedRoutes.find((route) => matchRoutePath(route.path, normalized)) ?? notFoundRoute
}

function matchRoutePath(pattern: string, path: string): boolean {
  const patternSegments = normalizeAdminPath(pattern).split('/').filter(Boolean)
  const pathSegments = normalizedSegments(path)
  if (patternSegments.length !== pathSegments.length) return false
  return patternSegments.every((segment, index) => segment.startsWith(':') || segment === pathSegments[index])
}

function normalizedSegments(path: string): string[] {
  return normalizeAdminPath(path).split('/').filter(Boolean)
}
