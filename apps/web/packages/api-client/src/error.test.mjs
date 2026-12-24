import { test } from 'node:test'
import assert from 'node:assert/strict'
import { ApiError } from './error.ts'

test('ApiError carries code, status and message', () => {
  const error = new ApiError('plug.errors.base.errors.CommonBadRequest', 400, 'bad request')
  assert.ok(error instanceof Error)
  assert.equal(error.name, 'ApiError')
  assert.equal(error.code, 'plug.errors.base.errors.CommonBadRequest')
  assert.equal(error.status, 400)
  assert.equal(error.message, 'bad request')
  assert.equal(new ApiError('X', 0).message, 'X')
})
