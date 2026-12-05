<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import type { Component } from 'vue'
import { Toast, toast } from '@webseed/ui-kit'
import { pageLoaders, pageRoutes } from '../generated/page-registry'
import type { PageAction, PageMeta, PageStep, PageStepInput } from '../generated/page-types'
import { pageFromPath, pagePath, pageRouteFromPath, routePath, type PageRefresh } from './page-route'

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

type PendingOpen = {
  source: LoadedPage
  action: PageAction
  pageID: string
  name: string
  index: number
  outputs: Record<string, unknown>
  stepID: string
}

let pendingOpen: PendingOpen | null = null

const defaultLoaders = pageLoaders as unknown as Record<string, () => Promise<PageModule>>
const routes = pageRoutes as Record<string, string>

const props = withDefaults(defineProps<{
  page: string
  data?: Record<string, unknown>
  api?: PageApi
  routeParams?: Record<string, unknown>
  refresh?: (payload: PageRefresh) => void | Promise<void>
  loaders?: Record<string, () => Promise<PageModule>>
}>(), {
  data: () => ({}),
})

const loaders = () => props.loaders ?? defaultLoaders

const emit = defineEmits<{ refresh: [payload: PageRefresh] }>()

const defaultApi: PageApi = {
  call: async () => undefined,
  can: () => true,
}

function pageFromLocation(): string | null {
  const candidate = pageFromPath(window.location.pathname) ?? new URLSearchParams(window.location.search).get('page')
  return candidate && loaders()[candidate] ? candidate : null
}

const initialRoute = pageRouteFromPath(window.location.pathname)
const currentPage = ref(initialRoute?.page ?? pageFromLocation() ?? props.page)
const hostData = ref<Record<string, unknown>>(initialRoute ? { route: { params: initialRoute.params } } : { ...props.data })
const dialogData = ref<Record<string, unknown>>({})
const pageStates = ref<Record<string, string>>({})
const localStates = ref<Record<string, Record<string, string>>>({})
const guardStates = ref<Record<string, Record<string, boolean>>>({})
const dialogPage = ref<string | null>(null)
const loaded = shallowRef<Record<string, LoadedPage>>({})
const pending = new Map<string, Promise<void>>()

function dataFor(page: string | null | undefined): Record<string, unknown> {
  return page && page === dialogPage.value ? dialogData.value : hostData.value
}

function stateFor(page: string | null | undefined): string {
  return page ? pageStates.value[page] ?? 'idle' : 'idle'
}

function localStateFor(page: string | null | undefined): Record<string, string> {
  if (!page) return {}
  const meta = (loaded.value[page] as LoadedPage | undefined)?.meta
  const defaults: Record<string, string> = {}
  for (const [widget, groups] of Object.entries(meta?.widgetStates ?? {})) {
    for (const [group, state] of Object.entries(groups)) {
      defaults[`${widget}.${group}`] = state.initial
    }
  }
  return { ...defaults, ...(localStates.value[page] ?? {}) }
}

function setLocalState(page: string, state: string, value: string) {
  localStates.value = { ...localStates.value, [page]: { ...localStateFor(page), [state]: value } }
}

function setState(page: string | null | undefined, value: string) {
  if (!page) return
  pageStates.value = { ...pageStates.value, [page]: value }
  void dispatchStateChange(page, undefined, 'page', value)
}

const dispatchingStates = new Set<string>()

async function dispatchStateChange(page: string, widget: string | undefined, group: string, value: string) {
  const entry = loaded.value[page]
  if (!entry?.meta.widgetStates) return
  const key = `${page}:${widget ?? '*'}:${group}:${value}`
  if (dispatchingStates.has(key)) return
  dispatchingStates.add(key)
  try {
    const groups = widget
      ? { [widget]: entry.meta.widgetStates[widget] }
      : entry.meta.widgetStates
    for (const states of Object.values(groups ?? {})) {
      for (const ref of states?.[group]?.onChanged?.[value] ?? []) {
        await runAction(entry, actionNameFromRef(ref))
      }
    }
  } finally {
    dispatchingStates.delete(key)
  }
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
  if (!page || !loaders()[page]) return
  if (!loaded.value[page]) {
    let task = pending.get(page)
    if (!task) {
      task = loaders()[page]()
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
  if (!meta || !loaded.value[page]) return
  for (const name of meta.init ?? []) {
    await runAction(loaded.value[page], name)
  }
  await evaluateGuards(page)
  await runLifecycle(page, 'created')
}

watch(currentPage, (page) => void ensureLoaded(page), { immediate: true })
watch(dialogPage, (page) => void ensureLoaded(page))

async function requestRefresh(page: string | undefined, sources: string[] | undefined) {
  if (!page || !sources || sources.length === 0) return
  const payload: PageRefresh = { page, sources: [...sources] }
  if (props.refresh) {
    try {
      await props.refresh(payload)
    } catch {
      // refresh 回调失败不能影响 action 的后续步骤。
    }
    return
  }
  const meta = (loaded.value[page] as LoadedPage | undefined)?.meta
  if (meta) await loadSources(meta, sources, page)
  emit('refresh', payload)
}

function actionNameFromRef(ref: string): string {
  const marker = '.actions.'
  const index = ref.lastIndexOf(marker)
  return index >= 0 ? ref.slice(index + marker.length) : ref
}

function guardsFor(page: string | null | undefined): Record<string, boolean> {
  return page ? guardStates.value[page] ?? {} : {}
}

async function evaluateGuards(page: string) {
  const entry = loaded.value[page]
  const meta = entry?.meta
  if (!meta) return
  const ids = new Set<string>([
    ...Object.values(meta.widgetVisibility ?? {}),
    ...Object.values(meta.widgetEnable ?? {}),
  ])
  if (ids.size === 0) return
  const values: Record<string, boolean> = {}
  for (const id of ids) {
    const result = await runAction(entry, id, undefined, undefined, undefined, undefined, true)
    const flag = result?.visible ?? result?.enabled
    if (typeof flag === 'boolean') values[id] = flag
  }
  guardStates.value = { ...guardStates.value, [page]: values }
}

async function runLifecycle(page: string | null | undefined, phase: 'created' | 'destroyed') {
  if (!page) return
  const entry = loaded.value[page]
  const lifecycle = entry?.meta.widgetLifecycle
  if (!entry || !lifecycle) return
  const actions = new Set<string>()
  for (const item of Object.values(lifecycle)) {
    const ref = item[phase]
    if (ref) actions.add(ref)
  }
  for (const ref of actions) {
    await runAction(entry, ref, undefined, undefined, undefined, undefined, true)
  }
  if (phase === 'created') void evaluateGuards(page)
}

async function loadSources(meta: PageMeta, sources: string[], page: string, reportError = true) {
  if (!meta.sources) return
  const api = props.api ?? defaultApi
  await Promise.all(sources.map(async (key) => {
    const source = meta.sources?.[key]
    if (!source) return
    const binding = source.actions.find((item) => item.from === 'returns')
    if (!binding) return
    const action = meta.actions.find((item) => item.name === actionNameFromRef(binding.action))
    if (!action) return
    const step = action.steps.find((item) => item.kind === 'operations' && item.operation && item.output?.some((output) => output.id === binding.field)) ??
      action.steps.find((item) => item.kind === 'operations' && item.operation)
    if (!step?.operation) return
    const loadKey = `${page}:${key}`
    let task = sourceLoads.get(loadKey)
    if (!task) {
      task = (async () => {
        try {
          const operation = meta.operations?.[step.operation!]?.http ?? step.operation ?? ''
          const value = await api.call(operation, resolveInputs(step.input, page, {}))
          setData(page, key, value)
        } catch {
          if (reportError) setState(page, 'error')
        } finally {
          sourceLoads.delete(loadKey)
        }
      })()
      sourceLoads.set(loadKey, task)
    }
    await task
  }))
}

function closeDialog(refresh: boolean, returns?: Record<string, unknown>) {
  const pending = pendingOpen
  pendingOpen = null
  const closed = dialogPage.value
  const hostPage = pending?.pageID ?? currentPage.value
  void runLifecycle(closed, 'destroyed')
  dialogPage.value = null
  dialogData.value = {}
  if (closed) setState(closed, 'idle')
  if (refresh) {
    const hostMeta = loaded.value[hostPage]?.meta
    void requestRefresh(hostPage, hostMeta?.sources ? Object.keys(hostMeta.sources) : undefined)
  }
  if (pending && returns) {
    pending.outputs[pending.stepID] = returns
    void executeAction(pending.source, pending.action, pending.pageID, pending.name, undefined, undefined, undefined, pending.index, pending.outputs)
  } else if (pending && stateFor(pending.pageID) === 'loading') {
    setState(pending.pageID, '')
  }
}

function switchPage(page: string, mode: 'push' | 'replace' | 'none', params?: Record<string, unknown>, routeID?: string) {
  if (!page || !loaders()[page]) return
  if (page === currentPage.value) {
    if (params) hostData.value = { ...hostData.value, route: { params } }
    return
  }
  setState(currentPage.value, 'idle')
  setState(page, 'idle')
  void runLifecycle(currentPage.value, 'destroyed')
  currentPage.value = page
  dialogPage.value = null
  dialogData.value = {}
  hostData.value = params ? { route: { params } } : {}
  const path = routeID ? routePath(routeID, params) : pagePath(page)
  if (mode === 'push') window.history.pushState({}, '', path)
  if (mode === 'replace') window.history.replaceState({}, '', path)
}

function navigateTo(page: string, params?: Record<string, unknown>, routeID?: string) {
  switchPage(page, 'push', params, routeID)
}

function openDialog(page: string, params?: Record<string, unknown>) {
  dialogData.value = params ? { route: { params } } : {}
  setState(page, 'idle')
  dialogPage.value = page
}

function onPopState() {
  const matched = pageRouteFromPath(window.location.pathname)
  if (matched) {
    switchPage(matched.page, 'none', matched.params, matched.routeID)
    return
  }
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
  (value) => {
    if (value) hostData.value = { ...hostData.value, route: { params: value } }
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
onUnmounted(() => {
  window.removeEventListener('popstate', onPopState)
  void runLifecycle(currentPage.value, 'destroyed')
})

const entry = computed(() => loaded.value[currentPage.value])
const dialogEntry = computed(() => (dialogPage.value ? loaded.value[dialogPage.value] : undefined))

function readPath(value: unknown, path: string): unknown {
  if (!path) return value
  return path.replace(/\[(\d+)\]/g, '.$1').split('.').filter(Boolean).reduce<unknown>((current, key) => {
    if (current && typeof current === 'object') return (current as Record<string, unknown>)[key]
    return undefined
  }, value)
}

function contextValue(scope: string, page: string | null): unknown {
  const data = dataFor(page)
  if (scope === 'form') return data
  if (scope === 'route') return (data.route as Record<string, unknown> | undefined) ?? props.routeParams ?? {}
  return data[scope]
}

function resolveFrom(from: string, page: string | null): unknown {
  const parts = from.split('.')
  const scope = parts[0]
  const key = parts.slice(1).join('.')
  if (scope === 'route' && key.startsWith('params.')) {
    const local = dataFor(page).route as Record<string, unknown> | undefined
    const params = (local?.params as Record<string, unknown> | undefined) ?? props.routeParams
    return readPath(params, key.slice('params.'.length))
  }
  return readPath(contextValue(scope, page), key)
}

function resolveInputs(inputs: readonly PageStepInput[] | undefined, page: string | null, outputs: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const input of inputs ?? []) {
    let value: unknown
    if (input.value.startsWith('step.')) {
      const parts = input.value.split('.')
      const stepID = parts[1]
      const outputID = parts[3]
      const path = parts.slice(4).join('.')
      value = readPath(readPath(outputs[stepID], outputID), path)
    } else {
      value = resolveFrom(input.value, page)
    }
    if ((value === undefined || value === null || value === '') && 'default' in input) value = input.default
    if (value !== undefined && value !== null && value !== '') out[input.id] = value
  }
  return out
}

function literal(raw: string): unknown {
  const text = raw.trim()
  if (text === 'true') return true
  if (text === 'false') return false
  if (text === 'null') return null
  if ((text.startsWith('"') && text.endsWith('"')) || (text.startsWith("'") && text.endsWith("'"))) {
    return text.slice(1, -1)
  }
  const number = Number(text)
  if (!Number.isNaN(number)) return number
  return text
}

function compare(input: unknown, operator: string, expected: unknown): boolean {
  switch (operator) {
    case '==': return input === expected
    case '!=': return input !== expected
    case '>': return Number(input) > Number(expected)
    case '>=': return Number(input) >= Number(expected)
    case '<': return Number(input) < Number(expected)
    case '<=': return Number(input) <= Number(expected)
    default: return false
  }
}

function evalTerm(term: string, values: Record<string, unknown>): boolean {
  let text = term.trim()
  let negate = false
  while (text.startsWith('!')) {
    negate = !negate
    text = text.slice(1).trim()
  }
  const match = /^input\.([a-zA-Z0-9_.]+)\s*(==|!=|>=|<=|>|<)\s*(.+)$/.exec(text)
  let result: boolean
  if (match) {
    const path = match[1]
    const left = readPath(values, path)
    result = compare(left, match[2], literal(match[3]))
  } else if (text.startsWith('input.')) {
    result = Boolean(readPath(values, text.slice('input.'.length)))
  } else {
    result = Boolean(literal(text))
  }
  return negate ? !result : result
}

function evalExpr(expr: string, values: Record<string, unknown>): boolean {
  return expr.split('||').some((group) => group.split('&&').every((term) => evalTerm(term, values)))
}

function nextIndex(step: { goto?: string; when?: readonly { expr: string; goto: string }[] }, values: Record<string, unknown>, index: number, indexByID: Map<string, number>): number {
  for (const branch of step.when ?? []) {
    if (evalExpr(branch.expr, values)) {
      return branch.goto === '$end' ? -1 : indexByID.get(branch.goto) ?? index + 1
    }
  }
  if (step.goto === '$end') return -1
  if (step.goto) return indexByID.get(step.goto) ?? index + 1
  return index + 1
}

function errorCode(error: unknown): string {
  const code = (error as { code?: unknown })?.code
  return typeof code === 'string' && code !== '' ? code : 'COMMON_INTERNAL'
}

function handleError(step: PageStep, error: unknown, pageID: string | undefined) {
  const code = errorCode(error)
  const mapping = step.errors?.find((item) => item.error === code)
  const show = mapping?.show ?? 'toast'
  if (show === 'toast') {
    toast(`${step.summary}: ${code}`)
    return
  }
  setState(pageID, 'error')
}

const dispatchingTopics = new Set<string>()
const runningActions = new Set<string>()
const sourceLoads = new Map<string, Promise<void>>()

async function dispatchTopic(topic: string, payload: Record<string, unknown>) {
  if (dispatchingTopics.has(topic)) return
  dispatchingTopics.add(topic)
  try {
    for (const target of [entry.value, dialogEntry.value]) {
      if (!target) continue
      const receiver = target.meta.receivers?.[topic]
      for (const action of receiver?.actions ?? []) {
        await runAction(target, action, undefined, undefined, payload)
      }
    }
  } finally {
    dispatchingTopics.delete(topic)
  }
}

async function runAction(source: LoadedPage | undefined, ref: string, confirmMessage?: string, row?: Record<string, unknown>, topicPayload?: Record<string, unknown>, enableAction?: string, skipGuards = false): Promise<Record<string, unknown> | undefined> {
  const meta = source?.meta
  const name = actionNameFromRef(ref)
  const action = meta?.actions.find((item) => item.name === name)
  if (!meta || !action) return
  if (enableAction && guardsFor(meta.id)[enableAction] === false) return
  const pageID = meta.id
  const actionKey = `${pageID}.${name}`
  if (runningActions.has(actionKey)) return
  runningActions.add(actionKey)
  try {
    const result = await executeAction(source, action, pageID, name, confirmMessage, row, topicPayload)
    if (!skipGuards) void evaluateGuards(pageID)
    return result
  } finally {
    runningActions.delete(actionKey)
  }
}

async function executeAction(source: LoadedPage, action: PageAction, pageID: string, name: string, confirmMessage?: string, row?: Record<string, unknown>, topicPayload?: Record<string, unknown>, startIndex = 0, initialOutputs: Record<string, unknown> = {}): Promise<Record<string, unknown> | undefined> {
  const meta = source.meta
  const api = props.api ?? defaultApi
  if (confirmMessage && !window.confirm(confirmMessage)) return
  if (row !== undefined) setData(pageID, 'row', row)
  if (topicPayload) setData(pageID, 'topic', topicPayload)

  const outputs: Record<string, unknown> = { ...initialOutputs }
  const sourceActionNames = new Set<string>()
  for (const source of Object.values(meta.sources ?? {})) {
    for (const binding of source.actions) {
      if (binding.from === 'returns') sourceActionNames.add(actionNameFromRef(binding.action))
    }
  }
  const indexByID = new Map<string, number>()
  action.steps.forEach((step, index) => indexByID.set(step.id, index))
  const refreshSources: string[] = []
  const flushRefresh = async () => {
    if (refreshSources.length === 0) return
    const sources = [...refreshSources]
    refreshSources.length = 0
    await requestRefresh(pageID, sources)
  }
  let didCall = false
  let index = startIndex
  let currentStep: PageStep | undefined
  try {
    while (index >= 0 && index < action.steps.length) {
      const step = action.steps[index]
      currentStep = step
      const values = resolveInputs(step.input, pageID, outputs)
      if (step.kind !== 'views' || step.views?.kind !== 'refresh') {
        await flushRefresh()
      }
      if (step.kind === 'operations') {
        const operationID = step.operation
        const binding = operationID ? meta.operations?.[operationID] : undefined
        const permissions = binding?.permissions ?? []
        if (!sourceActionNames.has(name) && permissions.some((permission) => !api.can(permission))) {
          setState(pageID, 'forbidden')
          return
        }
        const operation = binding?.http ?? operationID ?? ''
        if (operation) {
          const value = await api.call(operation, values)
          const returns = binding?.returns ?? []
          outputs[step.id] = returns.length > 0 ? { [returns[0]]: value } : value
          for (const [sourceKey, source] of Object.entries(meta.sources ?? {})) {
            for (const sourceBinding of source.actions) {
              if (sourceBinding.from !== 'returns' || actionNameFromRef(sourceBinding.action) !== name) continue
              if (sourceBinding.field && !returns.includes(sourceBinding.field) && !step.output?.some((output) => output.id === sourceBinding.field)) continue
              setData(pageID, sourceKey, value)
            }
          }
          didCall = true
        }
      } else if (step.kind === 'broadcasts' && step.broadcast) {
        await dispatchTopic(step.broadcast, values)
      } else if (step.kind === 'views' && step.views) {
        const view = step.views
        if (view.kind === 'navigate' && view.target) {
          const target = routes[view.target]
          if (target) navigateTo(target, values, view.target)
        } else if (view.kind === 'open_page' && view.target) {
          openDialog(view.target, values)
          if (step.output && step.output.length > 0) {
            pendingOpen = { source, action, pageID, name, index: index + 1, outputs, stepID: step.id }
            return
          }
        } else if (view.kind === 'close_page') {
          closeDialog(didCall || Boolean(step.output && step.output.length > 0), step.output && step.output.length > 0 ? values : undefined)
        } else if (view.kind === 'refresh' && view.target) {
          refreshSources.push(view.target)
        } else if (view.kind === 'set_state' && view.target && view.state) {
          const [group, value] = view.state.split('.')
          if (group && value) {
            setLocalState(pageID, `${view.target}.${group}`, value)
            void dispatchStateChange(pageID, view.target, group, value)
          }
        }
      }
      index = nextIndex(step, values, index, indexByID)
    }
    await flushRefresh()
    const result: Record<string, unknown> = {}
    for (const ret of action.returns ?? []) {
      for (const step of action.steps) {
        if (!step.output?.some((output) => output.id === ret.id)) continue
        const value = outputs[step.id]
        if (value && typeof value === 'object' && ret.id in (value as Record<string, unknown>)) {
          result[ret.id] = (value as Record<string, unknown>)[ret.id]
        } else if (value !== undefined && (action.returns?.length ?? 0) === 1) {
          result[ret.id] = value
        }
        break
      }
    }
    return result
  } catch (error) {
    if (currentStep) handleError(currentStep, error, pageID)
    else toast(String(error))
  }
}

const onHostAction = (name: string, confirmMessage?: string, row?: Record<string, unknown>, topicPayload?: Record<string, unknown>, enableAction?: string) => runAction(entry.value, name, confirmMessage, row, topicPayload, enableAction)
const onDialogAction = (name: string, confirmMessage?: string, row?: Record<string, unknown>, topicPayload?: Record<string, unknown>, enableAction?: string) => runAction(dialogEntry.value, name, confirmMessage, row, topicPayload, enableAction)
const onHostField = (name: string, value: unknown) => onField(name, value, currentPage.value)
const onDialogField = (name: string, value: unknown) => onField(name, value, dialogPage.value)
</script>

<template>
  <component :is="entry.component" v-if="entry" :data="hostData" :state="stateFor(currentPage)" :local-state="localStateFor(currentPage)" :guards="guardsFor(currentPage)" @action="onHostAction" @field="onHostField" />
  <div v-if="dialogEntry" class="ui-dialog-overlay" @click.self="closeDialog(false)">
    <component :is="dialogEntry.component" :data="dialogData" :state="stateFor(dialogPage)" :local-state="localStateFor(dialogPage)" :guards="guardsFor(dialogPage)" @action="onDialogAction" @field="onDialogField" />
  </div>
  <Toast />
</template>
