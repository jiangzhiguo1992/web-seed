import { expect, test } from '@playwright/test'

test('root path redirects to account list', async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('[data-page="account_list"]')).toBeVisible()
})

test('dialog page opens and closes through open_page/close_page', async ({ page }) => {
  await page.goto('/pages/account_detail')
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()

  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()

  await page.getByRole('button', { name: '取消' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toHaveCount(0)
})

test('confirm action runs calls and closes the dialog', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?page=feature.pages.account_detail')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()

  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toHaveCount(0)
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __refreshes: { page: string; sources: string[] }[] }).__refreshes))
    .toContainEqual({ page: 'feature.pages.account_detail', sources: ['detail', 'form'] })
})

test('permission denial keeps the dialog open and shows forbidden', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?forbidden=1')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()
  await expect(page.locator('[data-page="common_alert"]')).toContainText('无权限执行该操作')
})

test('api failure maps to the action onError ui', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?fail=1')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()
  await expect(page.locator('[data-page="common_alert"]')).toContainText('账号已删除')
})

test('common routes.codes open the global alert', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?failCode=platform.errors.base.errors.CommonInternal&failOperation=cap.protocols.http.account.paths.admin.v1.account/%7Bid%7D.delete')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()
  await expect(page.locator('[data-page="common_alert"]')).toContainText('服务端错误')
})

test('common routes.codes navigate to the target page', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?failCode=platform.errors.account.errors.AuthTokenExpired&failOperation=cap.protocols.http.account.paths.admin.v1.account/%7Bid%7D.delete')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="login"]')).toBeVisible()
})

test('drawer page opens and closes through open_page/close_page', async ({ page }) => {
  await page.goto('/pages/account_list')
  await page.getByRole('button', { name: '筛选（抽屉）' }).click()
  await expect(page.locator('[data-page="account_filter_drawer"]')).toBeVisible()

  await page.getByRole('button', { name: '取消' }).click()
  await expect(page.locator('[data-page="account_filter_drawer"]')).toHaveCount(0)
})

test('navigate effect updates the page and URL, and browser back restores it', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?page=feature.pages.account_detail')
  await page.getByRole('button', { name: '删除', exact: true }).click()
  await expect(page.locator('[data-page="account_list"]')).toBeVisible()
  expect(page.url()).toContain('/account')

  await page.goBack()
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()
})

test('form input feeds action params', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.account_create')
  await page.getByLabel('账号编号').fill('A-101')
  await page.getByLabel('昵称').fill('Carol')
  await page.locator('form').evaluate((form) => (form as HTMLFormElement).requestSubmit())
  await page.waitForFunction(() => (window as unknown as { __calls?: unknown[] }).__calls?.length)

  const calls = await page.evaluate(() => (window as unknown as { __calls: { operation: string; params: Record<string, unknown> }[] }).__calls)
  expect(calls[0]).toMatchObject({
    operation: 'cap.protocols.http.account.paths.admin.v1.account.post',
    params: { number: 'A-101', nickname: 'Carol' },
  })
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()
  expect(page.url()).toContain('/account/')
})

test('refresh effect runs widget on_refreshed actions', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.attachment_detail')
  await expect(page.getByText('刷新后的附件')).toBeVisible()
  await page.evaluate(() => {
    ;(window as unknown as { __calls: unknown[] }).__calls.length = 0
  })
  await page.getByRole('button', { name: '完成上传' }).click()
  await expect(page.getByText('刷新后的附件')).toBeVisible()
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __calls: { operation: string }[] }).__calls
      .map((call) => call.operation)
      .filter((operation) => operation.endsWith('.get'))))
    .toEqual([
      'cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.get',
      'cap.protocols.http.attachment.paths.admin.v1.attachment/{id}/download.get',
    ])
})

test('dismissing a dialog does not refresh the host', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.attachment_list')
  await page.getByRole('button', { name: '上传附件' }).click()
  await expect(page.locator('[data-page="attachment_upload"]')).toBeVisible()

  await page.locator('.ui-dialog-overlay').click({ position: { x: 5, y: 5 } })
  await expect(page.locator('[data-page="attachment_upload"]')).toHaveCount(0)
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __refreshes: unknown[] }).__refreshes.length))
    .toBe(0)
})

test('cancelling a dialog does not refresh the host', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?page=feature.pages.account_detail')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()

  const before = await page.evaluate(() => (window as unknown as { __refreshes: unknown[] }).__refreshes.length)
  await page.getByRole('button', { name: '取消' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toHaveCount(0)
  expect(await page.evaluate(() => (window as unknown as { __refreshes: unknown[] }).__refreshes.length)).toBe(before)
})

test('refresh prop handles refresh without the event path', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.attachment_detail&refresh=prop')
  await page.getByRole('button', { name: '完成上传' }).click()
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __refreshes: { page: string; sources: string[] }[] }).__refreshes))
    .toEqual([{ page: 'feature.pages.attachment_detail', sources: ['detail', 'download'] }])
})

test('route params resolve into source and action params', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.attachment_detail&id=42')
  await expect(page.getByText('刷新后的附件')).toBeVisible()
  await page.evaluate(() => {
    ;(window as unknown as { __calls: unknown[] }).__calls.length = 0
  })
  await page.getByRole('button', { name: '完成上传' }).click()
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __calls: { operation: string; params: Record<string, unknown> }[] }).__calls.filter((call) => call.operation.endsWith('.get')).map((call) => call.params)))
    .toEqual([{ id: '42' }, { id: '42' }])
})

test('page prop switches page and clears old host data', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.account_list')
  await expect(page.getByText('旧页面数据')).toBeVisible()

  await page.evaluate(() => (window as unknown as { __setPage: (next: string) => void }).__setPage('feature.pages.attachment_list'))
  await expect(page.locator('[data-page="attachment_list"]')).toBeVisible()
  await expect(page.locator('[data-page="account_list"]')).toHaveCount(0)
  await expect(page.getByText('旧页面数据')).toHaveCount(0)
})

test('dialog returns resume the host action with returned values', async ({ page }) => {
  await page.goto('/e2e/pages.html?page=feature.pages.dictionary_list')
  await page.getByRole('button', { name: '新建字典' }).click()
  const dialog = page.locator('[data-page="dictionary_create"]')
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('字典编码').fill('demo')
  await dialog.getByLabel('展示名').fill('Demo')
  await dialog.getByLabel('排序').fill('1')
  await dialog.locator('form').evaluate((form) => (form as HTMLFormElement).requestSubmit())
  await expect(dialog).toHaveCount(0)
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __refreshes: { page: string; sources: string[] }[] }).__refreshes))
    .toContainEqual({ page: 'feature.pages.dictionary_list', sources: ['list'] })
})

test('feature routes resolve to generated pages', async ({ page }) => {
  await page.goto('/account/1001')
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()
  expect(page.url()).toContain('/account/1001')
})

test('route matcher handles encoded params and trailing slash', async ({ page }) => {
  await page.goto('/account/ABC%2F123/')
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()
  expect(page.url()).toContain('/account/ABC%2F123/')
})

test('pages fallback still resolves generated pages', async ({ page }) => {
  await page.goto('/pages/account_detail')
  await expect(page.locator('[data-page="account_detail"]')).toBeVisible()
})

test('unmatched route keeps the demo shell', async ({ page }) => {
  await page.goto('/not-a-contract-route')
  await expect(page.locator('[data-page]')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'web-seed admin' })).toBeVisible()
})

test('visible/enable guards and widget lifecycle execute', async ({ page }) => {
  await page.goto('/e2e/pages.html?probe=1')
  await expect(page.getByTestId('probe-visible')).toHaveText('hidden')
  await expect(page.getByTestId('probe-action')).toBeDisabled()
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __lifecycle: string[] }).__lifecycle))
    .toContain('created')

  await page.evaluate(() => (window as unknown as { __setPage: (next: string) => void }).__setPage('feature.pages.probe2'))
  await expect(page.locator('[data-page="probe2_page"]')).toBeVisible()
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __lifecycle: string[] }).__lifecycle))
    .toContain('destroyed')
})

test('account detail widget lifecycle runs on_refreshed', async ({ page }) => {
  const operation = 'cap.protocols.http.account.paths.admin.v1.account/{id}.get'
  const calls = () => page.evaluate(() => (window as unknown as { __calls: { operation: string }[] }).__calls.map((call) => call.operation))
  await page.goto('/e2e/pages.html?page=feature.pages.account_detail')
  await expect.poll(async () => (await calls()).filter((call) => call === operation).length).toBeGreaterThanOrEqual(2)

  await page.evaluate(() => {
    ;(window as unknown as { __calls: unknown[] }).__calls.length = 0
  })
  await page.evaluate(() => (window as unknown as { __setPage: (next: string) => void }).__setPage('feature.pages.account_list'))
  await expect.poll(async () => (await calls()).filter((call) => call === operation).length).toBeGreaterThan(0)
})

test('route close_self returns to the previous page', async ({ page }) => {
  await page.goto('/account')
  await page.goto('/account/1001')
  await page.getByRole('button', { name: '返回账号列表' }).click()
  await expect(page).toHaveURL(/\/account$/)
})

test('current account actions open the common toast popup', async ({ page }) => {
  await page.goto('/me')
  await page.getByRole('button', { name: '刷新 JWT' }).click()
  const notice = page.locator('[data-page="common_toast"]')
  await expect(notice).toContainText('JWT 已刷新')
  await notice.getByRole('button', { name: '关闭轻提示' }).click()
  await expect(notice).toHaveCount(0)
})
