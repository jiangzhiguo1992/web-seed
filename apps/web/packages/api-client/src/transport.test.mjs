import test from 'node:test'
import assert from 'node:assert/strict'
import { ApiError } from './error.ts'
import { ApiTransport } from './transport.ts'

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

test('unwraps success envelope and injects bearer token', async () => {
  let captured
  const transport = new ApiTransport({
    baseUrl: 'http://api.test',
    getAccessToken: () => 'access-token',
    fetcher: async (input, init) => {
      captured = { input, init }
      return jsonResponse({ code: 0, msg: 'ok', data: { id: 7 } })
    },
  })
  const data = await transport.request('/admin/v1/account/7', { query: { verbose: true, omitted: undefined } })
  assert.deepEqual(data, { id: 7 })
  assert.equal(captured.input, 'http://api.test/admin/v1/account/7?verbose=true')
  assert.equal(captured.init.method, 'GET')
  assert.equal(captured.init.headers.Authorization, 'Bearer access-token')
})

test('throws ApiError on non-zero envelope even with HTTP 200', async () => {
  const transport = new ApiTransport({
    fetcher: async () => jsonResponse({ code: 60001, msg: '账号不存在' }),
  })
  await assert.rejects(
    transport.request('/admin/v1/account/404'),
    (error) => error instanceof ApiError && error.code === '60001' && error.status === 200,
  )
})

test('throws ApiError on HTTP error and supports 204', async () => {
  const failed = new ApiTransport({
    fetcher: async () => new Response('', { status: 503, statusText: 'Unavailable' }),
  })
  await assert.rejects(failed.request('/readyz'), (error) => error instanceof ApiError && error.status === 503)

  const empty = new ApiTransport({ fetcher: async () => new Response(null, { status: 204 }) })
  assert.equal(await empty.request('/admin/v1/account/1'), undefined)
})

test('serializes JSON bodies and content type only when body exists', async () => {
  let captured
  const transport = new ApiTransport({
    fetcher: async (input, init) => {
      captured = { input, init }
      return jsonResponse({ code: 0, data: { ok: true } })
    },
  })
  await transport.request('/admin/v1/account', { method: 'POST', body: { nickname: 'n' } })
  assert.equal(captured.init.method, 'POST')
  assert.equal(captured.init.headers['Content-Type'], 'application/json')
  assert.equal(captured.init.body, '{"nickname":"n"}')
})
