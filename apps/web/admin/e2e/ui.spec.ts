import { expect, test } from '@playwright/test'

// 组件层验收：Table 渲染语义表格；Dialog 由 Reka UI 管理打开/关闭与焦点返回。
test('ui-kit table and dialog', async ({ page }) => {
  await page.goto('/')

  const table = page.getByRole('table', { name: '账号列表' })
  await expect(table).toBeVisible()
  await expect(table.getByRole('cell', { name: 'admin' })).toBeVisible()
  await expect(table.getByRole('cell', { name: '启用' })).toBeVisible()

  const trigger = page.getByRole('button', { name: '打开对话框' })
  await trigger.click()

  const dialog = page.getByRole('dialog', { name: '确认操作' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('此操作会立即生效，请确认。')).toBeVisible()
  await expect(dialog.getByRole('button', { name: '关闭' })).toBeFocused()

  await dialog.getByRole('button', { name: '取消' }).click()
  await expect(dialog).toBeHidden()
  await expect(trigger).toBeFocused()
})

// Select / Tabs / Toast：验证 Reka UI 行为与契约视觉的组合。
test('ui-kit select, tabs and toast', async ({ page }) => {
  await page.goto('/')

  const select = page.getByRole('combobox', { name: '角色' })
  await select.click()
  await page.getByRole('option', { name: '审计员' }).click()
  await expect(select).toContainText('审计员')

  await page.getByRole('tab', { name: '成员' }).click()
  await expect(page.getByText('当前视图：members')).toBeVisible()

  await page.getByRole('button', { name: '显示提示' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已保存' })).toBeVisible()
})

test('ui-kit data grid selection', async ({ page }) => {
  await page.goto('/')

  const grid = page.getByRole('grid', { name: '可选账号' })
  await expect(grid).toBeVisible()

  await grid.getByRole('checkbox', { name: '选择 admin' }).check()
  await expect(grid.locator('tbody tr').first()).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('已选择 1 项')).toBeVisible()

  await grid.getByRole('checkbox', { name: '全选' }).check()
  await expect(page.getByText('已选择 2 项')).toBeVisible()
})

test('ui-kit data grid keyboard and range selection', async ({ page }) => {
  await page.goto('/')

  const grid = page.getByRole('grid', { name: '可选账号' })
  await grid.locator('tbody tr').first().focus()
  await page.keyboard.press('Space')
  await expect(page.getByText('已选择 1 项')).toBeVisible()

  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Shift+Space')
  await expect(page.getByText('已选择 2 项')).toBeVisible()

  await page.keyboard.press('Control+a')
  await expect(page.getByText('已选择 2 项')).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(page.getByText('已选择 0 项')).toBeVisible()
})

test('ui-kit toast pauses while hovered', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('button', { name: '显示提示' }).click()

  const status = page.getByRole('status').filter({ hasText: '已保存' })
  await expect(status).toBeVisible()
  await status.hover()
  await page.waitForTimeout(5500)
  await expect(status).toBeVisible()

  await page.mouse.move(0, 0)
  await expect(status).toBeHidden({ timeout: 7000 })
})

// 基础样式组件：Tooltip / Popover / Drawer / Switch / Progress / Spinner。
test('ui-kit tooltip, popover, drawer, switch, progress, spinner', async ({ page }) => {
  await page.goto('/')

  await page.getByRole('button', { name: '悬停提示' }).hover()
  await expect(page.getByRole('tooltip')).toContainText('工具提示内容')

  await page.getByRole('button', { name: '打开浮层' }).click()
  await expect(page.getByText('浮层内容由 Reka UI 管理焦点。')).toBeVisible()
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: '打开抽屉' }).click()
  const drawer = page.getByRole('dialog', { name: '抽屉' })
  await expect(drawer).toBeVisible()
  await expect(drawer.getByText('抽屉内容。')).toBeVisible()
  await drawer.getByRole('button', { name: '关闭' }).click()
  await expect(drawer).toBeHidden()

  const toggle = page.getByRole('switch', { name: '通知' })
  await expect(toggle).toHaveAttribute('aria-checked', 'true')
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-checked', 'false')

  await expect(page.getByRole('progressbar', { name: '进度' })).toHaveAttribute(
    'aria-valuenow',
    '64',
  )
  await expect(page.getByRole('status', { name: '加载中' })).toBeVisible()
})

// 基础展示组件：Avatar / Badge / Breadcrumb / DropdownMenu。
test('ui-kit avatar, badge, breadcrumb and dropdown menu', async ({ page }) => {
  await page.goto('/')

  await expect(page.getByRole('navigation', { name: '面包屑' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: '面包屑' }).getByText('账号')).toBeVisible()

  await page.getByRole('button', { name: '菜单' }).click()
  await page.getByRole('menuitem', { name: '编辑' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已选择 edit' })).toBeVisible()
})

// 日期选择器与命令面板。
test('current account page: tabs, date picker and command palette', async ({ page }) => {
  await page.goto('/me')

  await page.getByRole('tab', { name: '安全' }).click()
  await expect(page.getByText('当前视图：security')).toBeVisible()

  const dateTrigger = page.getByRole('button', { name: /日期/ })
  await expect(dateTrigger).toContainText('2026-11-27')
  await expect(dateTrigger).toHaveAccessibleName('日期 2026-11-27')
  await dateTrigger.click()
  const calendar = page.getByRole('dialog')
  await expect(calendar).toBeVisible()
  await calendar.getByText('15', { exact: true }).click()
  await expect(dateTrigger).toContainText('2026-11-15')
  await expect(dateTrigger).toHaveAccessibleName('日期 2026-11-15')

  await page.keyboard.press('Control+k')
  const dialog = page.getByRole('dialog', { name: '命令面板' })
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('搜索命令').fill('刷新')
  await dialog.getByRole('button', { name: '刷新 JWT' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'JWT 已刷新' })).toBeVisible()

  await page.keyboard.press('Control+k')
  await dialog.getByLabel('搜索命令').fill('退出')
  await dialog.getByRole('button', { name: '退出登录' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已退出登录' })).toBeVisible()
})
