import { expect, test } from '@playwright/test'

// 回归 gen_pages 的 on.action / on.state 条件布局：body 子节点顺序必须随布局切换。
test('generated conditional layout switches on action and state', async ({ page }) => {
  await page.goto('/e2e/conditional.html')

  const body = page.locator('[data-region="body"]')
  const first = body.locator(':scope > *').first()

  await expect(first).toContainText('条件布局标题')

  await page.getByRole('button', { name: '加载态' }).click()
  await expect(first).toContainText('操作失败，请重试')

  await page.getByRole('button', { name: '默认态' }).click()
  await expect(first).toContainText('条件布局标题')

  await page.getByRole('button', { name: '展开' }).click()
  await expect(first).toContainText('无权限执行该操作')
})
