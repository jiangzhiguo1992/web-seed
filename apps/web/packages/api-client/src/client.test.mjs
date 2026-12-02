import { test } from 'node:test'
import assert from 'node:assert/strict'
import { ApiError, createApiClient } from './client.ts'

function response(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/json' },
  })
}

test('builds path, query and wrapped body from contract operation', async () => {
  const calls = []
  const client = createApiClient({
    baseUrl: '/',
    fetch: async (url, init) => {
      calls.push({ url, init })
      return response({ ok: true })
    },
  })

  await client.call('cap.protocols.http.account.paths./admin.get', { status: 'active', offset: 0, limit: 20 })
  await client.call('cap.protocols.http.account.paths./admin/{id}.patch', { id: 7, nickname: 'Alice' })

  assert.equal(calls[0].url, '/v1/account/admin?status=active&offset=0&limit=20')
  assert.equal(calls[1].url, '/v1/account/admin/7')
  assert.equal(calls[1].init.method, 'PATCH')
  assert.deepEqual(JSON.parse(calls[1].init.body), { input: { nickname: 'Alice' } })
})

test('maps numeric biz code to the contract error symbol', async () => {
  const client = createApiClient({
    fetch: async () => response({ code: 2007, msg: '账号已删除' }, 409),
  })

  await assert.rejects(
    () => client.call('cap.protocols.http.account.paths./admin/{id}.delete', { id: 7 }),
    (error) => {
      assert.ok(error instanceof ApiError)
      assert.equal(error.code, 'platform.errors.account.errors.ACCOUNT_ALREADY_DELETED')
      assert.equal(error.status, 409)
      return true
    },
  )
})

test('rejects missing path parameters before fetching', async () => {
  let fetched = false
  const client = createApiClient({
    fetch: async () => {
      fetched = true
      return response({})
    },
  })

  await assert.rejects(() => client.call('cap.protocols.http.account.paths./admin/{id}.delete', {}), ApiError)
  assert.equal(fetched, false)
})
