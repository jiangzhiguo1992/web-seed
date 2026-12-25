export interface MatchedPath {
  params: Record<string, string>
  staticSegments: number
}

export function normalizeAdminPath(raw: string): string {
  const absolute = raw.startsWith('/') ? raw : `/${raw}`
  const normalized = absolute.replace(/\/+$/, '')
  return normalized === '' ? '/' : normalized
}

export function matchPathPattern(pattern: string, path: string): MatchedPath | null {
  const patternSegments = normalizeAdminPath(pattern).split('/').filter(Boolean)
  const pathSegments = normalizeAdminPath(path).split('/').filter(Boolean)
  if (patternSegments.length !== pathSegments.length) return null
  const params: Record<string, string> = {}
  let staticSegments = 0
  for (let index = 0; index < patternSegments.length; index += 1) {
    const expected = patternSegments[index]
    const actual = pathSegments[index]
    if (expected.startsWith(':')) {
      if (actual === '') return null
      params[expected.slice(1)] = decodeURIComponent(actual)
    } else {
      if (expected !== actual) return null
      staticSegments += 1
    }
  }
  return { params, staticSegments }
}

// 静态段更多的路由优先，避免 /account/:id 抢在 /account/new 前匹配。
export function sortRoutesBySpecificity<T extends { path: string }>(routes: T[]): T[] {
  return routes
    .map((route) => ({
      route,
      staticSegments: route.path.split('/').filter((segment) => segment && !segment.startsWith(':')).length,
    }))
    .sort((left, right) => right.staticSegments - left.staticSegments)
    .map(({ route }) => route)
}
