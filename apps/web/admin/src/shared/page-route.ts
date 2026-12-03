import { pageLoaders } from '../generated/page-registry'

const PREFIX = '/pages/'
const SLUG = /^[a-z0-9_]+$/

export function pageFromPath(pathname: string): string | null {
  if (!pathname.startsWith(PREFIX)) return null
  const slug = pathname.slice(PREFIX.length)
  if (!SLUG.test(slug)) return null
  const page = `feature.pages.${slug}`
  return page in pageLoaders ? page : null
}

export function pagePath(page: string): string {
  return `${PREFIX}${page.replace(/^feature\.pages\./, '')}`
}

/** PageShell 的 refresh 事件契约：宿主按 page 与 sources 重新加载对应 ui.sources。 */
export type PageRefresh = { page: string; sources: string[] }
