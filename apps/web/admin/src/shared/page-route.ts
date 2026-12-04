import { pageLoaders, pageRoutePaths, pageRoutes } from '../generated/page-registry'

const PREFIX = '/pages/'
const SLUG = /^[a-z0-9_]+$/

export type MatchedPage = {
  page: string
  routeID: string
  params: Record<string, string>
}

type RoutePattern = {
  routeID: string
  page: string
  regex: RegExp
  names: string[]
}

function compileRoute(routeID: string, path: string): RoutePattern {
  const names: string[] = []
  const source = path
    .replace(/\/+$/, '')
    .replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    .replace(/:([A-Za-z_][A-Za-z0-9_]*)/g, (_, name: string) => {
      names.push(name)
      return '([^/]+)'
    })
  return { routeID, page: pageRoutes[routeID as keyof typeof pageRoutes], regex: new RegExp(`^${source}/?$`), names }
}

const routePatterns = Object.entries(pageRoutePaths)
  .map(([routeID, path]) => compileRoute(routeID, path))
  .filter((pattern) => Boolean(pattern.page))

export function pageRouteFromPath(pathname: string): MatchedPage | null {
  const normalized = pathname.replace(/\/+$/, '') || '/'
  for (const pattern of routePatterns) {
    const match = pattern.regex.exec(normalized)
    if (!match) continue
    const params: Record<string, string> = {}
    pattern.names.forEach((name, index) => {
      params[name] = decodeURIComponent(match[index + 1] ?? '')
    })
    return { page: pattern.page, routeID: pattern.routeID, params }
  }
  return null
}

export function pageFromPath(pathname: string): string | null {
  const matched = pageRouteFromPath(pathname)
  if (matched) return matched.page
  if (!pathname.startsWith(PREFIX)) return null
  const slug = pathname.slice(PREFIX.length)
  if (!SLUG.test(slug)) return null
  const page = `feature.pages.${slug}`
  return page in pageLoaders ? page : null
}

export function pagePath(page: string): string {
  return `${PREFIX}${page.replace(/^feature\.pages\./, '')}`
}

export function routePath(routeID: string, params?: Record<string, unknown>): string {
  const path: string = pageRoutePaths[routeID as keyof typeof pageRoutePaths] ?? ''
  if (!path) return ''
  return Object.entries(params ?? {}).reduce((current: string, [key, value]) => {
    return current.replace(new RegExp(`:${key}\\b`, 'g'), encodeURIComponent(String(value)))
  }, path)
}

/** PageShell 的 refresh 事件契约：宿主按 page 与 sources 重新加载对应顶层 sources。 */
export type PageRefresh = { page: string; sources: string[] }
