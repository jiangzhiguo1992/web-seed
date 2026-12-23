<script setup lang="ts">
import { defineComponent, h, ref, type PropType } from 'vue'
import CommonToastHost from '../../shared/CommonToastHost.vue'
import CommonAlertHost from '../../shared/CommonAlertHost.vue'
import PageShell from '../../shared/PageShell.vue'
import type { PageRefresh } from '../../shared/page-route'
import type { PageMeta } from '../../generated/page-types'

const params = new URLSearchParams(window.location.search)
const probe = params.get('probe') === '1'
const page = ref(probe ? 'feature.pages.probe' : (params.get('page') ?? 'feature.pages.account_detail'))
const fail = params.get('fail') === '1'
const failCode = params.get('failCode') ?? ''
const failOperation = params.get('failOperation') ?? ''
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

const lifecycle: string[] = []
;(window as unknown as { __lifecycle: typeof lifecycle }).__lifecycle = lifecycle

const VISIBLE = 'feature.pages.probe.actions.can_show'
const ENABLE = 'feature.pages.probe.actions.can_enable'
const CREATED = 'feature.pages.probe.actions.created'
const DESTROYED = 'feature.pages.probe.actions.destroyed'

const ProbePage = defineComponent({
  props: { guards: { type: Object as PropType<Record<string, boolean>>, default: () => ({}) } },
  emits: ['action'],
  setup(props, { emit }) {
    return () => h('main', { 'data-page': 'probe_page' }, [
      h('span', { 'data-testid': 'probe-visible' }, props.guards[VISIBLE] === false ? 'hidden' : 'visible'),
      h('button', {
        'data-testid': 'probe-action',
        disabled: props.guards[ENABLE] === false,
        onClick: () => emit('action', 'feature.pages.probe.actions.click', undefined, undefined, ENABLE),
      }, 'Probe'),
    ])
  },
})

const Probe2Page = defineComponent({
  setup() {
    return () => h('main', { 'data-page': 'probe2_page' }, 'probe2')
  },
})

const probeMeta = {
  id: 'feature.pages.probe',
  inits: [],
  actions: [
    { name: 'can_show', summary: 'can show', returns: [{ id: 'visible', type: '_types.basics.boolean', required: false }], steps: [{ id: 'call', kind: 'operations', summary: 'can show', operation: 'probe.can_show', output: [{ id: 'visible', type: '_types.basics.boolean' }], goto: '$end' }] },
    { name: 'can_enable', summary: 'can enable', returns: [{ id: 'enabled', type: '_types.basics.boolean', required: false }], steps: [{ id: 'call', kind: 'operations', summary: 'can enable', operation: 'probe.can_enable', output: [{ id: 'enabled', type: '_types.basics.boolean' }], goto: '$end' }] },
    { name: 'created', summary: 'created', returns: [], steps: [{ id: 'call', kind: 'operations', summary: 'created', operation: 'probe.created', goto: '$end' }] },
    { name: 'destroyed', summary: 'destroyed', returns: [], steps: [{ id: 'call', kind: 'operations', summary: 'destroyed', operation: 'probe.destroyed', goto: '$end' }] },
    { name: 'click', summary: 'click', returns: [], steps: [] },
  ],
  operations: {
    'probe.can_show': { http: 'probe.can_show', returns: ['visible'] },
    'probe.can_enable': { http: 'probe.can_enable', returns: ['enabled'] },
    'probe.created': { http: 'probe.created' },
    'probe.destroyed': { http: 'probe.destroyed' },
  },
  widgetVisibility: { probe_visible: VISIBLE },
  widgetEnable: { probe_action: ENABLE },
  widgetLifecycle: { probe_action: { showed: CREATED, hided: DESTROYED } },
} as unknown as PageMeta

const probeLoaders = {
  'feature.pages.probe': async () => ({ default: ProbePage, pageMeta: probeMeta }),
  'feature.pages.probe2': async () => ({ default: Probe2Page, pageMeta: { ...probeMeta, id: 'feature.pages.probe2', widgetVisibility: {}, widgetEnable: {}, widgetLifecycle: {} } }),
}

function onRefresh(payload: PageRefresh) {
  refreshes.push(payload)
}

const api = {
  call: async (operation: string, params: Record<string, unknown>) => {
    calls.push({ operation, params })
    if (fail || failCode && (!failOperation || operation === failOperation)) {
      const error = Object.assign(new Error('forced failure'), { code: failCode || 'platform.errors.account.errors.AccountAlreadyDeleted' })
      throw error
    }
    if (operation === 'cap.protocols.http.account.paths.admin.v1.account.post') return { id: 'A-101', number: 'A-101' }
    if (operation === 'cap.protocols.http.dictionary.paths.admin.v1.dictionary.post') return { id: 'D-101', code: 'demo' }
    if (operation === 'cap.protocols.http.account.paths.admin.v1.account.get') return [{ nickname: '旧页面数据' }]
    if (operation === 'cap.protocols.http.attachment.paths.admin.v1.attachment/{id}.get') return { original_name: '刷新后的附件' }
    if (operation === 'cap.protocols.http.attachment.paths.admin.v1.attachment.get') return [{ original_name: '刷新后的附件' }]
    if (operation === 'probe.can_show') return false
    if (operation === 'probe.can_enable') return false
    if (operation === 'probe.created') { lifecycle.push('created'); return null }
    if (operation === 'probe.destroyed') { lifecycle.push('destroyed'); return null }
  },
  can: () => !forbidden,
}
</script>

<template>
  <PageShell v-if="probe" :page="page" :api="api" :loaders="probeLoaders" />
  <PageShell v-else-if="refreshMode" :page="page" :api="api" :route-params="routeParams" :refresh="onRefresh" />
  <PageShell v-else :page="page" :api="api" :route-params="routeParams" @refresh="onRefresh" />
  <CommonToastHost />
  <CommonAlertHost />
</template>
