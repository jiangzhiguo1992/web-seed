import test from 'node:test'
import assert from 'node:assert/strict'
import { MAX_PIE_SLICES, pieSlices } from './chart-slices.ts'

test('pieSlices keeps up to the categorical color limit', () => {
  const labels = Array.from({ length: MAX_PIE_SLICES }, (_, index) => `分类${index}`)
  const values = labels.map((_, index) => index + 1)
  const result = pieSlices(labels, values)
  assert.equal(result.aggregated, false)
  assert.deepEqual(result.labels, labels)
  assert.deepEqual(result.values, values)
})

test('pieSlices aggregates the tail into 其他', () => {
  const labels = Array.from({ length: 10 }, (_, index) => `分类${index}`)
  const values = [10, 90, 20, 80, 30, 70, 40, 60, 50, 5]
  const result = pieSlices(labels, values)
  assert.equal(result.aggregated, true)
  assert.equal(result.labels.length, MAX_PIE_SLICES)
  assert.deepEqual(result.labels, ['分类1', '分类3', '分类5', '分类7', '分类8', '分类6', '分类4', '其他'])
  assert.equal(result.values.at(-1), 35)
})
