import { afterEach, test } from 'node:test'
import assert from 'node:assert/strict'
import { closeCommonAlert, commonAlert, openCommonAlert } from './common-alert.ts'

afterEach(() => {
  commonAlert.items.splice(0)
})

test('common alert stacks prompts until the user closes one', () => {
  openCommonAlert('第一条提示')
  openCommonAlert('请确认删除', 'warning')
  assert.deepEqual(commonAlert.items.map((item) => [item.message, item.tone]), [
    ['第一条提示', 'default'],
    ['请确认删除', 'warning'],
  ])
  closeCommonAlert(commonAlert.items[0].id)
  assert.deepEqual(commonAlert.items.map((item) => item.message), ['请确认删除'])
  closeCommonAlert()
  assert.equal(commonAlert.items.length, 0)
})
