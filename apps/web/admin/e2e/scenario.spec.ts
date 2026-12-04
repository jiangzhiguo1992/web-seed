import { expect, test, type Locator, type Page } from '@playwright/test'

import {
  loadPageManifest,
  loadPageRoutes,
  loadRoutes,
  pageName,
  routePath,
  stepInput,
  stepPathParams,
  stepRow,
  stepClock,
  stepThen,
  stepDialog,
  type DBExpect,
} from './manifest'
import { pageTestId } from '../src/shared/testing/testid'
import { PageDB, type Diff } from './db'
import { actionTestId, elementTestId, fieldTestId, rowKeyValue, rowTestId, stateTestId } from '../src/shared/testing/testid'

const manifest = loadPageManifest()
const routes = loadRoutes()
const pageRoutes = loadPageRoutes()
const enabled = process.env.E2E_PAGES_READY === '1'
const includePending = process.env.E2E_INCLUDE_PENDING === '1'
const databaseURL = process.env.ACCEPTANCE_DATABASE_URL ?? ''
const baseURL = process.env.E2E_BASE_URL ?? 'http://127.0.0.1:5173'

test.describe.configure({ mode: 'serial' })

if (!enabled || !databaseURL) {
  test('page scenarios skipped', () => {
    test.skip(true, '前端页面未实现或缺少 ACCEPTANCE_DATABASE_URL；设置 E2E_PAGES_READY=1 后启用')
  })
} else {
  for (const scenario of manifest.scenarios) {
    if (scenario.pending && !includePending) continue
    test(scenario.id, async ({ page }) => {
    page.on('dialog', (dialog) => dialog.accept())
    const db = new PageDB(databaseURL)
    await db.connect()
    try {
      await db.reset(scenario.given.clock)
      await db.seed(scenario.given.db)
      const tables = db.allTables()
      let before = await db.snapshot(tables)
      for (const step of scenario.steps) {
        await page.context().setExtraHTTPHeaders(acceptanceHeaders(scenario, stepClock(step)))
        const name = pageName(step.page)
        const routeID = pageRoutes[step.page]
        if (!routeID) {
          throw new Error(`page ${step.page} has no route`)
        }
        await page.goto(routePath(routeID, stepPathParams(step), routes))
        const then = stepThen(step)
        const row = stepRow(step)
        let scope: Page | Locator = page
        if (row) {
          const rowLocator = page.getByTestId(rowTestId(name, row.table, rowKeyValue(row.key)))
          await expect(rowLocator).toBeVisible()
          scope = rowLocator
        }
        for (const [field, value] of Object.entries(stepInput(step))) {
          const locator = scope.getByTestId(fieldTestId(name, field))
          await fill(locator, value)
        }
        await scope.getByTestId(actionTestId(name, step.action)).click()
        const dialog = stepDialog(step)
        if (dialog) {
          const dialogName = pageName(dialog.page)
          const dialogRoot = page.locator(`[data-page="${dialogName}"]`)
          await expect(dialogRoot).toBeVisible()
          for (const [field, value] of Object.entries(dialog.input ?? {})) {
            await fill(dialogRoot.getByTestId(fieldTestId(dialogName, field)), value)
          }
          await dialogRoot.getByTestId(actionTestId(dialogName, dialog.action)).click()
          await expect(dialogRoot).toHaveCount(0)
        }
        await page.waitForLoadState('networkidle')

        if (then.route) {
          await expect(page).toHaveURL(routeRegex(then.route))
        }
        if (then.state) {
          await expect(page.getByTestId(stateTestId(name, then.state))).toBeVisible()
        }
        for (const id of then.visible ?? []) {
          await expect(page.getByTestId(elementTestId(name, id))).toBeVisible()
        }
        for (const id of then.hidden ?? []) {
          await expect(page.getByTestId(elementTestId(name, id))).toBeHidden()
        }
        if (step.dimension === 'negative' && then.error) {
          const errorState = page.getByTestId(stateTestId(name, 'error'))
          await expect(errorState).toBeVisible()
          await expect(errorState).toHaveAttribute('data-error-code', then.error)
        }
        if (then.data) {
          await assertDataContains(page, name, then.data)
        }
        if (then.events?.length) {
          test.info().annotations.push({ type: 'events-unverified', description: then.events.join(', ') })
        }
        before = await waitForDB(db, before, tables, then.db)
        }
      } finally {
        await db.close()
      }
    })
  }
}

async function assertDataContains(page: Page, pageName: string, data: Record<string, unknown>): Promise<void> {
  const root = page.getByTestId(pageTestId(pageName))
  for (const value of flattenPrimitives(data)) {
    await expect(root.getByText(value, { exact: false }).first()).toBeVisible()
  }
}

function flattenPrimitives(value: unknown, out: string[] = []): string[] {
  if (value === null || value === undefined) return out
  if (Array.isArray(value)) {
    for (const item of value) flattenPrimitives(item, out)
    return out
  }
  if (typeof value === 'object') {
    for (const item of Object.values(value as Record<string, unknown>)) flattenPrimitives(item, out)
    return out
  }
  const text = String(value)
  if (text !== '') out.push(text)
  return out
}

function acceptanceHeaders(scenario: (typeof manifest.scenarios)[number], stepClock?: string): Record<string, string> {
  const headers: Record<string, string> = {
    'X-Acceptance-Clock': stepClock ?? scenario.given.clock,
    'X-Acceptance-Id-Seq': (scenario.given.id_seq ?? []).join(','),
    'X-Acceptance-Anonymous': String(scenario.actor.anonymous),
  }
  if (scenario.actor.account_id) {
    headers['X-Acceptance-Account-ID'] = String(scenario.actor.account_id)
  }
  if (scenario.actor.role) {
    headers['X-Acceptance-Role'] = scenario.actor.role
  }
  if (scenario.actor.permissions?.length) {
    headers['X-Acceptance-Permissions'] = scenario.actor.permissions.join(',')
  }
  if (scenario.given.request?.ip) {
    headers['X-Acceptance-Request-IP'] = scenario.given.request.ip
  }
  if (scenario.given.request?.device_id) {
    headers['X-Acceptance-Device-ID'] = scenario.given.request.device_id
  }
  if (scenario.given.request?.location) {
    headers['X-Acceptance-Request-Location'] = scenario.given.request.location
  }
  if (scenario.given.request?.operator) {
    headers['X-Acceptance-Operator'] = scenario.given.request.operator
  }
  return headers
}

async function fill(locator: Locator, value: unknown) {
  const tag = await locator.evaluate((el: Element) => el.tagName.toLowerCase())
  if (tag === 'select') {
    await locator.selectOption(String(value))
    return
  }
  const type = await locator.getAttribute('type')
  if (tag === 'input' && type === 'checkbox') {
    if (value) await locator.check()
    else await locator.uncheck()
    return
  }
  try {
    await locator.fill(String(value ?? ''))
  } catch {
    await locator.evaluate((el: HTMLInputElement, v: string) => {
      el.value = v
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }, String(value ?? ''))
  }
}

function routeRegex(routeID: string): RegExp {
  const path = routes[routeID]
  if (!path) throw new Error(`unknown route ${routeID}`)
  const escaped = path
    .split('/')
    .map(segment => (segment.startsWith(':') ? '[^/]+' : escapeRegExp(segment)))
    .join('/')
  return new RegExp(`^${escapeRegExp(new URL(baseURL).origin)}${escaped}$`)
}

function dbTimeout(): number {
  const value = Number(process.env.E2E_DB_TIMEOUT_MS ?? 15_000)
  return Number.isFinite(value) && value > 0 ? value : 15_000
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

async function waitForDB(
  db: PageDB,
  before: Record<string, Array<Record<string, unknown>>>,
  tables: string[],
  want: DBExpect,
): Promise<Record<string, Array<Record<string, unknown>>>> {
  await expect
    .poll(async () => {
      const after = await db.snapshot(tables)
      const diff: Diff = await db.diff(before, after)
      return db.assertDB(diff, want).join('; ')
    }, { timeout: dbTimeout() })
    .toBe('')
  return db.snapshot(tables)
}
