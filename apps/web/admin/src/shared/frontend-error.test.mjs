import { test } from 'node:test'
import assert from 'node:assert/strict'
import { ApiError } from '@webseed/api-client'
import { frontendError, frontendErrorMessage } from './frontend-error.ts'

test('consumes frontend error from generated errors.ts', () => {
  const error = frontendError('platform.errors.account.errors.AccountUserIdInvalid')
  assert.ok(error instanceof ApiError)
  assert.equal(error.code, 'platform.errors.account.errors.AccountUserIdInvalid')
  assert.equal(error.status, 0)
  assert.equal(error.message, '关联用户 ID 格式不合法')
  assert.equal(frontendErrorMessage(error), '关联用户 ID 格式不合法')
})

test('rejects wire error as frontend error', () => {
  assert.throws(() => frontendError('platform.errors.account.errors.AccountNumberInvalid'), /not a frontend error code/)
})

test('falls back to Error message for unknown error', () => {
  assert.equal(frontendErrorMessage(new Error('boom')), 'boom')
})
