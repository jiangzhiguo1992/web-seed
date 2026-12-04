<script setup lang="ts">
import { ref } from 'vue'
import PageShell from '../../shared/PageShell.vue'
import type { PageRefresh } from '../../shared/page-route'

const params = new URLSearchParams(window.location.search)
const page = ref(params.get('page') ?? 'feature.pages.account_detail')
const fail = params.get('fail') === '1'
const forbidden = params.get('forbidden') === '1'
const refreshMode = params.get('refresh') === 'prop'
const routeParams = params.get('id') ? { id: params.get('id') } : undefined
;(window as unknown as { __setPage: (next: string) => void }).__setPage = (next) => {
  page.value = next
}

const calls: { operation: string; params: Record<string, unknown> }[] = []
;(window as unknown as { __calls: typeof calls }).__calls = calls

const refreshes: PageRefresh[] = []
;(window as unknown as { __refreshes: typeof refreshes }).__refreshes = refreshes

function onRefresh(payload: PageRefresh) {
  refreshes.push(payload)
}

const api = {
  call: async (operation: string, params: Record<string, unknown>) => {
    calls.push({ operation, params })
    if (fail) {
      const error = Object.assign(new Error('forced failure'), { code: 'platform.errors.account.errors.ACCOUNT_ALREADY_DELETED' })
      throw error
    }
    if (operation === 'cap.protocols.http.account.paths./admin.post') return { id: 'A-101', number: 'A-101' }
    if (operation === 'cap.protocols.http.dictionary.paths./admin.post') return { id: 'D-101', code: 'demo' }
    if (operation === 'cap.protocols.http.account.paths./admin.get') return [{ nickname: '旧页面数据' }]
    if (operation === 'cap.protocols.http.attachment.paths./admin/{id}.get') return { original_name: '刷新后的附件' }
    if (operation === 'cap.protocols.http.attachment.paths./admin.get') return [{ original_name: '刷新后的附件' }]
  },
  can: () => !forbidden,
}
</script>

<template>
  <PageShell v-if="refreshMode" :page="page" :api="api" :route-params="routeParams" :refresh="onRefresh" />
  <PageShell v-else :page="page" :api="api" :route-params="routeParams" @refresh="onRefresh" />
</template>
