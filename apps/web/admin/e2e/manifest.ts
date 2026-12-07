import fs from 'node:fs'
import path from 'node:path'
import { parse } from 'yaml'

export interface PageScenarioManifest {
  scenarios: PageScenario[]
}

export interface PageScenario {
  id: string
  pending?: boolean
  flow: string
  actor: Actor
  given: Given
  steps: PageStep[]
}

export interface Actor {
  anonymous: boolean
  account_id?: number
  role?: string
  permissions?: string[]
}

export interface Given {
  clock: string
  id_seq: number[]
  db: Record<string, Array<Record<string, unknown>>>
  request?: { ip?: string; device_id?: string; location?: string; operator?: string }
}

export interface DialogStep {
  page: string
  action: string
  input?: Record<string, unknown>
}

export interface PageStep {
  id: string
  dimension?: 'positive' | 'negative'
  operation: string
  page: string
  action: string
  rules?: string[]
  protocols?: string[]
  scenario: Record<string, unknown>
  dialog?: DialogStep
}

export interface Then {
  route?: string
  state?: string
  visible?: string[]
  hidden?: string[]
  error?: string
  data?: Record<string, unknown>
  db: DBExpect
  events?: string[]
}

export interface DBExpect {
  added: Record<string, Array<Record<string, unknown>>>
  changed: Record<string, Array<Record<string, unknown>>>
  removed: Record<string, Array<Record<string, unknown>>>
  ignore_columns?: Record<string, string[]>
  unchanged: string
}

export const repoRoot = path.resolve(process.cwd(), '../../..')

export function loadPageManifest(): PageScenarioManifest {
  const file = path.join(repoRoot, 'contracts/generated/scenarios/pages.yaml')
  return parse(fs.readFileSync(file, 'utf8')) as PageScenarioManifest
}

const routeMetaKeys = new Set(['id', 'summary', 'schema_version', 'stability', 'do_not', 'redirects', 'not_found'])

function routeClients(): Array<[string, Array<{ id: string; path: string; page: string }>]> {
  const file = path.join(repoRoot, 'contracts/features/routes.yaml')
  const doc = parse(fs.readFileSync(file, 'utf8')) as Record<string, unknown>
  const out: Array<[string, Array<{ id: string; path: string; page: string }>]> = []
  for (const [client, routes] of Object.entries(doc)) {
    if (routeMetaKeys.has(client) || !Array.isArray(routes)) continue
    out.push([client, routes as Array<{ id: string; path: string; page: string }>])
  }
  return out
}

export function loadRoutes(): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [client, routes] of routeClients()) {
    for (const route of routes) {
      out[`feature.routes.${client}.${route.id}`] = route.path
    }
  }
  return out
}

export function loadPageRoutes(): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [client, routes] of routeClients()) {
    for (const route of routes) {
      out[route.page] = `feature.routes.${client}.${route.id}`
    }
  }
  return out
}

export function stepInput(step: PageStep): Record<string, unknown> {
  return (step.scenario.input as Record<string, unknown> | undefined) ?? {}
}

export function stepPathParams(step: PageStep): Record<string, unknown> | undefined {
  return step.scenario.path_params as Record<string, unknown> | undefined
}

export function stepRow(step: PageStep): { table: string; key: Record<string, unknown> } | undefined {
  return step.scenario.row as { table: string; key: Record<string, unknown> } | undefined
}

export function stepClock(step: PageStep): string | undefined {
  return step.scenario.clock as string | undefined
}

export function stepDialog(step: PageStep): DialogStep | undefined {
  return step.dialog ?? (step.scenario.dialog as DialogStep | undefined)
}

export function stepThen(step: PageStep): Then {
  return step.scenario.then as Then
}

export function pageName(pageID: string): string {
  return pageID.split('.').pop() ?? pageID
}

export function routePath(routeID: string, params: Record<string, unknown> | undefined, routes: Record<string, string>): string {
  let path = routes[routeID]
  if (!path) {
    throw new Error(`unknown route ${routeID}`)
  }
  for (const [key, value] of Object.entries(params ?? {})) {
    path = path.replace(new RegExp(`:${key}\\b`, 'g'), encodeURIComponent(String(value)))
    path = path.replace(new RegExp(`\\{${key}\\}`, 'g'), encodeURIComponent(String(value)))
  }
  return path
}

