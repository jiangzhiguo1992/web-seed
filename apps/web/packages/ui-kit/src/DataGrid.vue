<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { TableColumn, TableRow } from './types'

// 可选择的 grid：与只读 Table 分离，避免在普通 table 上误用 aria-selected。
const props = withDefaults(
  defineProps<{
    columns: TableColumn[]
    rows: TableRow[]
    rowKey: string
    selectedKeys?: string[]
    caption?: string
    emptyText?: string
    label?: string
    density?: 'sm' | 'md' | 'lg'
  }>(),
  {
    selectedKeys: () => [],
    caption: '',
    emptyText: '暂无数据',
    label: '数据表格',
    density: 'md',
  },
)

const emit = defineEmits<{ 'update:selectedKeys': [value: string[]] }>()

const selected = computed(() => new Set(props.selectedKeys.map(String)))
const rowKeys = computed(() => props.rows.map((row, index) => keyFor(row, index)))
const allSelected = computed(
  () => rowKeys.value.length > 0 && rowKeys.value.every((key) => selected.value.has(key)),
)
const someSelected = computed(() => rowKeys.value.some((key) => selected.value.has(key)))
const activeIndex = ref(0)
const anchorIndex = ref(0)
const rowEls = ref<HTMLElement[]>([])

watch(
  () => props.rows.length,
  (length) => {
    if (length === 0) {
      activeIndex.value = 0
      anchorIndex.value = 0
      return
    }
    activeIndex.value = Math.min(activeIndex.value, length - 1)
    anchorIndex.value = Math.min(anchorIndex.value, length - 1)
  },
)

function keyFor(row: TableRow, index: number) {
  const value = row[props.rowKey]
  return value == null ? String(index) : String(value)
}

function applySelection(keys: string[]) {
  emit('update:selectedKeys', [...new Set(keys)])
}

function toggle(key: string) {
  const next = new Set(selected.value)
  if (next.has(key)) {
    next.delete(key)
  } else {
    next.add(key)
  }
  applySelection([...next])
}

function toggleAll() {
  applySelection(allSelected.value ? [] : [...rowKeys.value])
}

function rowRef(index: number) {
  return (element: unknown) => {
    if (element instanceof HTMLElement) {
      rowEls.value[index] = element
    }
  }
}

function moveActive(index: number, extend: boolean) {
  const length = props.rows.length
  if (length === 0) return
  const next = Math.max(0, Math.min(index, length - 1))
  if (!extend) {
    anchorIndex.value = next
  }
  activeIndex.value = next
  nextTick(() => {
    rowEls.value[next]?.focus()
    if (extend) {
      selectRange(next)
    }
  })
}

function toggleActive(index: number) {
  const key = rowKeys.value[index]
  if (!key) return
  anchorIndex.value = index
  toggle(key)
}

function onRowToggle(index: number) {
  activeIndex.value = index
  anchorIndex.value = index
  toggleActive(index)
}

function selectRange(index: number) {
  const from = Math.min(anchorIndex.value, index)
  const to = Math.max(anchorIndex.value, index)
  const next = new Set(selected.value)
  for (let current = from; current <= to; current += 1) {
    const key = rowKeys.value[current]
    if (key) next.add(key)
  }
  applySelection([...next])
}

function onGridKeydown(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement) {
    return
  }
  const length = props.rows.length
  if (length === 0) return

  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      moveActive(activeIndex.value + 1, event.shiftKey)
      break
    case 'ArrowUp':
      event.preventDefault()
      moveActive(activeIndex.value - 1, event.shiftKey)
      break
    case 'Home':
      event.preventDefault()
      moveActive(0, event.shiftKey)
      break
    case 'End':
      event.preventDefault()
      moveActive(length - 1, event.shiftKey)
      break
    case ' ':
    case 'Spacebar':
      event.preventDefault()
      if (event.shiftKey) {
        selectRange(activeIndex.value)
      } else {
        toggleActive(activeIndex.value)
      }
      break
    case 'Escape':
      event.preventDefault()
      applySelection([])
      break
    case 'a':
    case 'A':
      if (event.metaKey || event.ctrlKey) {
        event.preventDefault()
        applySelection([...rowKeys.value])
      }
      break
  }
}

function cellClass(column: TableColumn) {
  if (column.align === 'right') return 'text-right'
  if (column.align === 'center') return 'text-center'
  return 'text-left'
}

function rowLabel(row: TableRow, index: number) {
  const first = props.columns[0]
  return first ? String(row[first.key] ?? index) : String(index)
}

function format(value: unknown) {
  if (value == null || value === '') return '—'
  if (typeof value === 'boolean') return value ? '是' : '否'
  if (value instanceof Date) return value.toLocaleString('zh-CN')
  if (Array.isArray(value)) return value.join('、')
  return String(value)
}
</script>

<template>
  <div class="overflow-x-auto">
    <table
      :class="['ui-table', 'ui-table--default', `ui-table--${props.density}`]"
      role="grid"
      :aria-label="props.label"
      aria-multiselectable="true"
      @keydown="onGridKeydown"
    >
      <caption v-if="props.caption" class="sr-only">{{ props.caption }}</caption>
      <thead>
        <tr role="row">
          <th scope="col" class="w-10 text-left">
            <input
              type="checkbox"
              class="ui-checkbox"
              :checked="allSelected"
              :indeterminate="someSelected && !allSelected"
              aria-label="全选"
              @change="toggleAll"
            >
          </th>
          <th
            v-for="column in props.columns"
            :key="column.key"
            scope="col"
            role="columnheader"
            :class="cellClass(column)"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(row, index) in props.rows"
          :key="keyFor(row, index)"
          :ref="rowRef(index)"
          role="row"
          :tabindex="index === activeIndex ? 0 : -1"
          :data-active="index === activeIndex"
          :aria-selected="selected.has(keyFor(row, index)) ? 'true' : undefined"
          @focus="activeIndex = index"
        >
          <td role="gridcell" class="w-10">
            <input
              type="checkbox"
              class="ui-checkbox"
              tabindex="-1"
              :checked="selected.has(keyFor(row, index))"
              :aria-label="`选择 ${rowLabel(row, index)}`"
              @change="onRowToggle(index)"
            >
          </td>
          <td
            v-for="column in props.columns"
            :key="column.key"
            role="gridcell"
            :class="cellClass(column)"
          >
            <slot :name="`cell-${column.key}`" :row="row" :value="row[column.key]">
              {{ format(row[column.key]) }}
            </slot>
          </td>
        </tr>
        <tr v-if="props.rows.length === 0">
          <td
            :colspan="props.columns.length + 1"
            role="gridcell"
            class="py-8 text-center text-text-muted"
          >
            <slot name="empty">{{ props.emptyText }}</slot>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
