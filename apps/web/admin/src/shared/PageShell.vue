<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import type { Component } from 'vue'
import { Toast, toast } from '@webseed/ui-kit'
import { pageLoaders, pageRoutes } from '../generated/page-registry'
import { pageFromPath, pagePath } from './page-route'

type PageEffect = {
  effect: string
  route?: string
  page?: string
  sources?: string[]
  refreshOnClose?: string[]
}

type PageCall = {
  capability: string
  operation: string
  params?: Record<string, unknown>
}

type PageAction = {
  name: string
  label: string
  confirm: boolean
  danger: boolean
  pending: string
  permission: string
  effects: PageEffect[]
  onError: { error: string; ui: string }[]
  calls: PageCall[]
}

type PageApi = {
  call: (operation: string, params: Record<string, unknown>) => Promise<unknown>
  can: (permission: string) => boolean
}

type PageMeta = {
  id: string
  presentation: string
  route: string | null
  layout: string
  actions: PageAction[]
}

type PageModule = {
  default: Component
  pageMeta: PageMeta
}

type LoadedPage = {
  component: Component
  meta: PageMeta
}

const loaders = pageLoaders as unknown as Record<string, () => Promise<PageModule>>
const routes = pageRoutes as Record<string, string>

const props = withDefaults(defineProps<{ page: string; data?: Record<string, unknown>; api?: PageApi }>(), {
  data: () => ({}),
})

const defaultApi: PageApi = {
  call: async () => undefined,
  can: () => true,
}

function pageFromLocation(): string | null {
  const candidate = pageFromPath(window.location.pathname) ?? new URLSearchParams(window.location.search).get('page')
  return candidate && loaders[candidate] ? candidate : null
}

const currentPage = ref(pageFromLocation() ?? props.page)
const localData = ref<Record<string, unknown>>({ ...props.data })
const state = ref('idle')
const dialogPage = ref<string | null>(null)
const loaded = shallowRef<Record<string, LoadedPage>>({})
const pending = new Map<string, Promise<void>>()

async function ensureLoaded(page: string | null) {
  if (!page || loaded.value[page] || !loaders[page]) return
  let task = pending.get(page)
  if (!task) {
    task = loaders[page]().then((module) => {
      loaded.value = {
        ...loaded.value,
        [page]: { component: module.default, meta: module.pageMeta },
      }
    })
    pending.set(page, task)
  }
  await task
}

watch(currentPage, (page) => void ensureLoaded(page), { immediate: true })
watch(dialogPage, (page) => void ensureLoaded(page))

function navigateTo(page: string) {
  currentPage.value = page
  dialogPage.value = null
  state.value = 'idle'
  window.history.pushState({}, '', pagePath(page))
}

function onPopState() {
  const page = pageFromLocation()
  if (page) {
    currentPage.value = page
    dialogPage.value = null
    state.value = 'idle'
  }
}

watch(
  () => props.data,
  (value) => {
    localData.value = { ...value }
  },
  { deep: true },
)

function onField(name: string, value: unknown) {
  localData.value = { ...localData.value, [name]: value }
}

onMounted(() => window.addEventListener('popstate', onPopState))
onUnmounted(() => window.removeEventListener('popstate', onPopState))

const entry = computed(() => loaded.value[currentPage.value])
const dialogEntry = computed(() => (dialogPage.value ? loaded.value[dialogPage.value] : undefined))

function resolveFrom(from: string): unknown {
  const parts = from.split('.')
  const scope = parts[0]
  const key = parts.slice(1).join('.')
  if (scope === 'form') return localData.value[key]
  if (scope === 'row') return (localData.value.row as Record<string, unknown> | undefined)?.[key]
  if (scope === 'query') return (localData.value.query as Record<string, unknown> | undefined)?.[key]
  if (scope === 'route') return (localData.value.route as Record<string, unknown> | undefined)?.[key]
  return localData.value[from] ?? localData.value[key]
}

function resolveParams(params: Record<string, unknown> | undefined): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [key, raw] of Object.entries(params ?? {})) {
    if (raw && typeof raw === 'object' && 'from' in raw) {
      const value = resolveFrom(String((raw as { from: unknown }).from))
      if (value !== undefined && value !== null && value !== '') out[key] = value
    } else {
      out[key] = raw
    }
  }
  return out
}

function applyEffects(action: PageAction) {
  for (const effect of action.effects) {
    if (effect.effect === 'navigate') {
      const target = effect.route ? routes[effect.route] : undefined
      if (target) navigateTo(target)
    } else if (effect.effect === 'open_page') {
      dialogPage.value = effect.page ?? null
    } else if (effect.effect === 'close_page') {
      dialogPage.value = null
    } else if (effect.effect === 'toast') {
      toast(action.label)
    }
  }
}

function handleError(action: PageAction, error: unknown) {
  const code = String((error as { code?: unknown })?.code ?? 'COMMON_INTERNAL')
  const ui = action.onError.find((item) => item.error === code)?.ui ?? 'toast'
  if (ui === 'forbidden') {
    state.value = 'forbidden'
    return
  }
  if (ui === 'error' || ui === 'inline' || ui === 'panel') {
    state.value = 'error'
  } else if (state.value === 'loading') {
    state.value = ''
  }
  toast(`${action.label}: ${code}`)
}

async function applyAction(source: LoadedPage | undefined, name: string) {
  const action = source?.meta.actions.find((item) => item.name === name)
  if (!action) return
  if (action.permission && !(props.api ?? defaultApi).can(action.permission)) {
    state.value = 'forbidden'
    return
  }
  if (action.confirm && !window.confirm(action.label)) return
  const calls = action.calls ?? []
  try {
    if (calls.length > 0) {
      if (action.pending && action.pending !== 'none') state.value = 'loading'
      for (const call of calls) {
        await (props.api ?? defaultApi).call(call.operation, resolveParams(call.params))
      }
      if (state.value === 'loading') state.value = ''
    }
    applyEffects(action)
  } catch (error) {
    handleError(action, error)
  }
}

const onAction = (name: string) => applyAction(entry.value, name)
const onDialogAction = (name: string) => applyAction(dialogEntry.value, name)
</script>

<template>
  <component :is="entry.component" v-if="entry" :data="localData" :state="state" @action="onAction" @field="onField" />
  <div v-if="dialogEntry" class="ui-dialog-overlay" @click.self="dialogPage = null">
    <component :is="dialogEntry.component" :data="localData" :state="state" @action="onDialogAction" @field="onField" />
  </div>
  <Toast />
</template>
