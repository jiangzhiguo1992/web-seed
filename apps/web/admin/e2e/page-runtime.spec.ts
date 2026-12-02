import { expect, test } from '@playwright/test'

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
})

test('permission denial keeps the dialog open and shows forbidden', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?forbidden=1')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()
  await expect(page.locator('[data-page="account_delete_confirm"]').getByText('无权限执行该操作')).toBeVisible()
})

test('api failure maps to the action onError ui', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.goto('/e2e/pages.html?fail=1')
  await page.getByRole('button', { name: '删除（弹窗确认）' }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('[data-page="account_delete_confirm"]')).toBeVisible()
  await expect(page.locator('[data-page="account_delete_confirm"]').getByText('操作失败，请重试')).toBeVisible()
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
  expect(page.url()).toContain('/pages/account_list')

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
    operation: 'cap.protocols.http.account.paths./admin.post',
    params: { number: 'A-101', nickname: 'Carol' },
  })
})
