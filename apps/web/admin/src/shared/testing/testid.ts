/**
 * 页面契约五个槽位内 widget 的稳定测试锚点。
 *
 * 约定：
 * - 页面根：page.<page>
 * - 字段输入：page.<page>.field.<field>
 * - 动作触发：page.<page>.action.<action>
 * - 布局元素：page.<page>.element.<elementId>
 * - 表格行：page.<page>.row.<tableElementId>.<keyValue>
 * - 视图状态：page.<page>.state.<stateKey>
 *
 * 页面实现必须使用这些 testid；Playwright runner 只依赖 testid，不写 CSS 选择器。
 */
export function pageTestId(page: string): string {
  return `page.${page}`
}

export function fieldTestId(page: string, field: string): string {
  return `page.${page}.field.${field}`
}

export function actionTestId(page: string, action: string): string {
  return `page.${page}.action.${action}`
}

export function elementTestId(page: string, element: string): string {
  return `page.${page}.element.${element}`
}

export function rowTestId(page: string, table: string, key: string | number): string {
  return `page.${page}.row.${table}.${key}`
}

export function stateTestId(page: string, state: string): string {
  return `page.${page}.state.${state}`
}

export function rowKeyValue(key: Record<string, unknown>): string {
  if (key.id !== undefined && key.id !== null) {
    return String(key.id)
  }
  const first = Object.values(key)[0]
  return first === undefined || first === null ? '' : String(first)
}
