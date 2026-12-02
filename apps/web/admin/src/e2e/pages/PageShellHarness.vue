<script setup lang="ts">
import PageShell from '../../shared/PageShell.vue'

const params = new URLSearchParams(window.location.search)
const page = params.get('page') ?? 'feature.pages.account_detail'
const fail = params.get('fail') === '1'
const forbidden = params.get('forbidden') === '1'

const calls: { operation: string; params: Record<string, unknown> }[] = []
;(window as unknown as { __calls: typeof calls }).__calls = calls

const api = {
  call: async (operation: string, params: Record<string, unknown>) => {
    calls.push({ operation, params })
    if (fail) {
      const error = Object.assign(new Error('forced failure'), { code: 'platform.errors.account.errors.ACCOUNT_ALREADY_DELETED' })
      throw error
    }
  },
  can: () => !forbidden,
}
</script>

<template>
  <PageShell :page="page" :api="api" />
</template>
