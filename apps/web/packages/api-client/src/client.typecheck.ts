import { createApiClient } from './client'

// 编译期校验：operation 的请求/响应类型来自生成的 OpenAPI 类型。
async function checkTypes() {
  const client = createApiClient()

  const deleted: void = await client.call('cap.protocols.http.account.paths./admin/{id}.delete', { id: 1 })
  void deleted

  // @ts-expect-error delete 必须带 path 参数 id
  await client.call('cap.protocols.http.account.paths./admin/{id}.delete', {})

  // @ts-expect-error status 必须是生成的 AccountStatus 字面量
  await client.call('cap.protocols.http.account.paths./admin.get', { status: 'unknown' })
}

void checkTypes
