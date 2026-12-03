<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import type { Component } from 'vue'
import { Toast, toast } from '@webseed/ui-kit'
import { pageLoaders, pageRoutes } from '../generated/page-registry'
import type { PageAction, PageMeta } from '../generated/page-types'
import { pageFromPath, pagePath, type PageRefresh } from './page-route'

type PageApi = {
  call: (operation: string, params: Record<string, unknown>) => Promise<unknown>
  can: (permission: string) => boolean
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

const props = withDefaults(defineProps<{
  page: string
  data?: Record<string, unknown>
  api?: PageApi
  routeParams?: Record<string, unknown>
  refresh?: (payload: PageRefresh) => void | Promise<void>
}>(), {
  data: () => ({}),
})

const emit = defineEmits<{ refresh: [payload: PageRefresh] }>()

const defaultApi: PageApi = {
  call: async () => undefined,
  can: () => true,
}

function pageFromLocation(): string | null {
  const candidate = pageFromPath(window.location.pathname) ?? new URLSearchParams(window.location.search).get('page')
  return candidate && loaders[candidate] ? candidate : null
}

const currentPage = ref(pageFromLocation() ?? props.page)
const hostData = ref<Record<string, unknown>>({ ...props.data })
const dialogData = ref<Record<string, unknown>>({})
const pageStates = ref<Record<string, string>>({})
const dialogPage = ref<string | null>(null)
const dialogRefreshOnClose = ref<PageRefresh | null>(null)
const loaded = shallowRef<Record<string, LoadedPage>>({})
const pending = new Map<string, Promise<void>>()

function dataFor(page: string | null | undefined): Record<string, unknown> {
  return page && page === dialogPage.value ? dialogData.value : hostData.value
}

function stateFor(page: string | null | undefined): string {
  return page ? pageStates.value[page] ?? 'idle' : 'idle'
}

function setState(page: string | null | undefined, value: string) {
  if (!page) return
  pageStates.value = { ...pageStates.value, [page]: value }
}

function setData(page: string | null | undefined, key: string, value: unknown) {
  if (!page) return
  if (page === dialogPage.value) {
    dialogData.value = { ...dialogData.value, [key]: value }
  } else {
    hostData.value = { ...hostData.value, [key]: value }
  }
}

async function ensureLoaded(page: string | null) {
  if (!page || !loaders[page]) return
  if (!loaded.value[page]) {
    let task = pending.get(page)
    if (!task) {
      task = loaders[page]()
        .then((module) => {
          loaded.value = {
            ...loaded.value,
            [page]: { component: module.default, meta: module.pageMeta },
          }
        })
        .catch(() => {
          pending.delete(page)
          setState(page, 'error')
        })
      pending.set(page, task)
    }
    await task
  }
  const meta = (loaded.value[page] as LoadedPage | undefined)?.meta
  if (meta?.sources) void loadSources(meta, Object.keys(meta.sources), page, false)
}

watch(currentPage, (page) => void ensureLoaded(page), { immediate: true })
watch(dialogPage, (page) => void ensureLoaded(page))

function requestRefresh(page: string | undefined, sources: string[] | undefined) {
  if (!page || !sources || sources.length === 0) return
  const payload: PageRefresh = { page, sources: [...sources] }
  if (props.refresh) {
    try {
      void Promise.resolve(props.refresh(payload)).catch(() => {})
    } catch {
      // refresh 回调失败不能影响 action 的后续 effects。
    }
    return
  }
  const meta = (loaded.value[page] as LoadedPage | undefined)?.meta
  if (meta) void loadSources(meta, sources, page)
  emit('refresh', payload)
}

async function loadSources(meta: PageMeta, sources: string[], page: string, reportError = true) {
  if (!meta.sources) return
  const api = props.api ?? defaultApi
  for (const key of sources) {
    const source = meta.sources[key]
    if (!source) continue
    try {
      const value = await api.call(source.operation, resolveParams(source.params, page))
      setData(page, key, value)
    } catch {
      if (reportError) setState(page, 'error')
    }
  }
}

function closeDialog(refreshOnClose: boolean) {
  const refresh = refreshOnClose ? dialogRefreshOnClose.value : null
  const closed = dialogPage.value
  dialogPage.value = null
  dialogRefreshOnClose.value = null
  dialogData.value = {}
  if (closed) setState(closed, 'idle')
  if (refresh) requestRefresh(refresh.page, refresh.sources)
}

function switchPage(page: string, mode: 'push' | 'replace' | 'none') {
  if (!page || !loaders[page] || page === currentPage.value) return
  setState(currentPage.value, 'idle')
  setState(page, 'idle')
  currentPage.value = page
  dialogPage.value = null
  dialogRefreshOnClose.value = null
  dialogData.value = {}
  hostData.value = {}
  if (mode === 'push') window.history.pushState({}, '', pagePath(page))
  if (mode === 'replace') window.history.replaceState({}, '', pagePath(page))
}

function navigateTo(page: string) {
  switchPage(page, 'push')
}

function onPopState() {
  const page = pageFromLocation()
  if (page) switchPage(page, 'none')
}

watch(
  () => props.page,
  (page) => {
    if (page) switchPage(page, 'replace')
  },
)

watch(
  () => props.routeParams,
  () => {
    const loadedPage = loaded.value[currentPage.value]
    if (loadedPage?.meta.sources) {
      void loadSources(loadedPage.meta, Object.keys(loadedPage.meta.sources), currentPage.value, false)
    }
  },
  { deep: true },
)

watch(
  () => props.data,
  (value) => {
    hostData.value = { ...value }
  },
  { deep: true },
)

function onField(name: string, value: unknown, page: string | null) {
  setData(page, name, value)
}

onMounted(() => window.addEventListener('popstate', onPopState))
onUnmounted(() => window.removeEventListener('popstate', onPopState))

const entry = computed(() => loaded.value[currentPage.value])
const dialogEntry = computed(() => (dialogPage.value ? loaded.value[dialogPage.value] : undefined))

function readPath(value: unknown, path: string): unknown {
  if (!path) return value
  return path.split('.').reduce<unknown>((current, key) => {
    if (current && typeof current === 'object') return (current as Record<string, unknown>)[key]
    return undefined
  }, value)
}

function contextValue(scope: string, page: string | null): unknown {
  const data = dataFor(page)
  if (scope === 'form') return data
  if (scope === 'route') return props.routeParams ?? data.route
  return data[scope]
}

function resolveFrom(from: string, page: string | null): unknown {
  const parts = from.split('.')
  const scope = parts[0]
  const key = parts.slice(1).join('.')
  if (scope === 'route' && props.routeParams && key.startsWith('params.')) {
    return readPath(props.routeParams, key.slice('params.'.length))
  }
  return readPath(contextValue(scope, page), key)
}

function resolveParams(params: Record<string, unknown> | undefined, page: string | null): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [key, raw] of Object.entries(params ?? {})) {
    if (raw && typeof raw === 'object' && 'from' in raw) {
      const spec = raw as Record<string, unknown>
      let value = resolveFrom(String(spec.from), page)
      if ((value === undefined || value === null || value === '') && 'default' in spec) value = spec.default
      if (value !== undefined && value !== null && value !== '') out[key] = value
    } else {
      out[key] = raw
    }
  }
  return out
}

function applyEffects(action: PageAction, pageID: string | undefined, didCall: boolean) {
  for (const effect of action.effects) {
    if (effect.effect === 'navigate') {
      const target = effect.route ? routes[effect.route] : undefined
      if (target) navigateTo(target)
    } else if (effect.effect === 'open_page') {
      dialogData.value = {}
      dialogPage.value = effect.page ?? null
      dialogRefreshOnClose.value = pageID && effect.page && effect.refreshOnClose?.length
        ? { page: pageID, sources: [...effect.refreshOnClose] }
        : null
    } else if (effect.effect === 'close_page') {
      closeDialog(didCall)
    } else if (effect.effect === 'refresh') {
      requestRefresh(pageID, effect.sources)
    } else if (effect.effect === 'toast') {
      toast(action.label)
    }
  }
}

function handleError(action: PageAction, error: unknown, pageID: string | undefined) {
  const code = String((error as { code?: unknown })?.code ?? 'COMMON_INTERNAL')
  const ui = action.onError.find((item) => item.error === code)?.ui ?? 'toast'
  if (ui === 'forbidden') {
    setState(pageID, 'forbidden')
    return
  }
  if (ui === 'error' || ui === 'inline' || ui === 'panel') {
    setState(pageID, 'error')
  } else if (stateFor(pageID) === 'loading') {
    setState(pageID, '')
  }
  toast(`${action.label}: ${code}`)
}

async function applyAction(source: LoadedPage | undefined, name: string) {
  const pageID = source?.meta.id
  const action = source?.meta.actions.find((item) => item.name === name)
  if (!action) return
  if (action.permission && !(props.api ?? defaultApi).can(action.permission)) {
    setState(pageID, 'forbidden')
    return
  }
  if (action.confirm && !window.confirm(action.label)) return
  const calls = action.calls ?? []
  if (calls.length > 0) {
    try {
      if (action.pending && action.pending !== 'none') setState(pageID, 'loading')
      for (const call of calls) {
        await (props.api ?? defaultApi).call(call.operation, resolveParams(call.params, pageID ?? null))
      }
      if (stateFor(pageID) === 'loading') setState(pageID, '')
    } catch (error) {
      handleError(action, error, pageID)
      return
    }
  }
  applyEffects(action, pageID, calls.length > 0)
}

const onAction = (name: string) => applyAction(entry.value, name)
const onDialogAction = (name: string) => applyAction(dialogEntry.value, name)
const onHostField = (name: string, value: unknown) => onField(name, value, currentPage.value)
const onDialogField = (name: string, value: unknown) => onField(name, value, dialogPage.value)
</script>

<template>
  <component :is="entry.component" v-if="entry" :data="hostData" :state="stateFor(currentPage)" @action="onAction" @field="onHostField" />
  <div v-if="dialogEntry" class="ui-dialog-overlay" @click.self="closeDialog(false)">
    <component :is="dialogEntry.component" :data="dialogData" :state="stateFor(dialogPage)" @action="onDialogAction" @field="onDialogField" />
  </div>
  <Toast />
</template>
