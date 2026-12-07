import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

test('ui kit page has no axe violations', async ({ page }) => {
  await page.goto('/e2e/ui.html')
  const results = await new AxeBuilder({ page }).analyze()
  expect(results.violations).toEqual([])
})

test('open dialog has no axe violations', async ({ page }) => {
  await page.goto('/e2e/ui.html')
  await page.getByRole('button', { name: '打开对话框' }).click()
  await expect(page.getByRole('dialog', { name: '确认操作' })).toBeVisible()

  const results = await new AxeBuilder({ page }).analyze()
  expect(results.violations).toEqual([])
})
