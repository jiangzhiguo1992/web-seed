import { afterEach, test } from 'node:test'
import assert from 'node:assert/strict'
import { closeCommonToast, commonToast, openCommonToast } from './common-toast.ts'
import { useAccountActions } from './useAccountActions.ts'

afterEach(() => {
  commonToast.items.splice(0)
})

test('common toast queues messages in insertion order', () => {
  openCommonToast('第一条提示')
  openCommonToast('已保存', 'success')
  assert.deepEqual(commonToast.items.map((item) => [item.message, item.tone]), [
    ['第一条提示', 'default'],
    ['已保存', 'success'],
  ])
  closeCommonToast()
  assert.deepEqual(commonToast.items.map((item) => item.message), ['已保存'])
  closeCommonToast()
  assert.equal(commonToast.items.length, 0)
})

test('account actions route their feedback through the common toast queue', () => {
  const { refresh, logout } = useAccountActions()
  refresh()
  logout()
  assert.deepEqual(commonToast.items.map((item) => [item.message, item.tone]), [
    ['JWT 已刷新', 'success'],
    ['已退出登录', 'default'],
  ])
})
