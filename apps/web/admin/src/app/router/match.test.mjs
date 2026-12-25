import test from 'node:test'
import assert from 'node:assert/strict'
import { matchPathPattern, normalizeAdminPath, sortRoutesBySpecificity } from './match.ts'

test('normalizes trailing slashes but keeps the root path', () => {
  assert.equal(normalizeAdminPath('/account/'), '/account')
  assert.equal(normalizeAdminPath(''), '/')
  assert.equal(normalizeAdminPath('dictionary'), '/dictionary')
})

test('extracts route params', () => {
  const matched = matchPathPattern('/account/:id/security', '/account/42/security')
  assert.deepEqual(matched?.params, { id: '42' })
  assert.equal(matched?.staticSegments, 2)
})

test('static segments sort before parameterized routes', () => {
  const sorted = sortRoutesBySpecificity([
    { id: 'account-detail', path: '/account/:id' },
    { id: 'account-create', path: '/account/new' },
    { id: 'dictionary-code', path: '/dictionary/code/:code' },
    { id: 'dictionary-detail', path: '/dictionary/:id' },
  ])
  assert.deepEqual(sorted.map((route) => route.id), [
    'account-create',
    'dictionary-code',
    'account-detail',
    'dictionary-detail',
  ])
  assert.equal(matchPathPattern('/account/:id', '/account/new')?.params.id, 'new')
})

test('does not match different path lengths or segment counts', () => {
  assert.equal(matchPathPattern('/account/:id', '/account/1/attachments'), null)
  assert.equal(matchPathPattern('/account/:id', '/dictionary/1'), null)
})
