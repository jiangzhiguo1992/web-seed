<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { cn } from './cn'
import type { TableColumn, TableRow } from './types'

// 视觉来自 _meta/_styles.yaml 的 table recipe；表头、单元格、行状态由 parts 提供。
// 组件只负责语义结构与数据投影，不定义颜色/间距。
const props = withDefaults(
  defineProps<{
    columns: TableColumn[]
    rows: TableRow[]
    rowKey?: string
    variant?: 'default' | 'list' | 'tree'
    size?: 'default' | 'compact'
    density?: 'sm' | 'md' | 'lg'
    caption?: string
    emptyText?: string
    rowTestId?: string
  }>(),
  { rowKey: '', variant: 'default', size: 'default', density: 'md', caption: '', emptyText: '暂无数据', rowTestId: '' },
)

const tableClass = computed(() =>
  cn(
    'ui-table',
    `ui-table--${props.variant}`,
    props.size === 'compact' ? 'ui-table--compact' : '',
    `ui-table--${props.density}`,
  ),
)

type RenderRow = { row: TableRow; key: string; depth: number; hasChildren: boolean }

const expanded = ref<Set<string>>(new Set())

function cellClass(column: TableColumn) {
  if (column.align === 'right') return 'text-right'
  if (column.align === 'center') return 'text-center'
  return 'text-left'
}

function rowId(row: TableRow, index: number) {
  if (!props.rowKey) {
    return row.id == null ? index : String(row.id)
  }
  const value = row[props.rowKey]
  return value == null ? index : String(value)
}

function childrenOf(row: TableRow): TableRow[] {
  const children = row.children
  return Array.isArray(children) ? (children as TableRow[]) : []
}

function rowKeyAt(row: TableRow, index: number, parentKey: string) {
  const id = String(rowId(row, index))
  return parentKey ? `${parentKey}/${id}` : id
}

const renderRows = computed<RenderRow[]>(() => {
  const out: RenderRow[] = []
  const walk = (rows: TableRow[], depth: number, parentKey: string) => {
    rows.forEach((row, index) => {
      const key = rowKeyAt(row, index, parentKey)
      const children = childrenOf(row)
      out.push({ row, key, depth, hasChildren: children.length > 0 })
      if (children.length > 0 && expanded.value.has(key)) {
        walk(children, depth + 1, key)
      }
    })
  }
  walk(props.rows, 0, '')
  return out
})

function expandAll() {
  const keys = new Set<string>()
  const walk = (rows: TableRow[], parentKey: string) => {
    rows.forEach((row, index) => {
      const key = rowKeyAt(row, index, parentKey)
      const children = childrenOf(row)
      if (children.length > 0) {
        keys.add(key)
        walk(children, key)
      }
    })
  }
  walk(props.rows, '')
  expanded.value = keys
}

watch(() => [props.rows, props.variant], () => {
  if (props.variant === 'tree') expandAll()
  else expanded.value = new Set()
}, { immediate: true, deep: true })

function toggle(key: string) {
  const next = new Set(expanded.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  expanded.value = next
}

function indentClass(depth: number) {
  return ['', 'pl-4', 'pl-8', 'pl-12', 'pl-16'][Math.min(depth, 4)]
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
  <div class="overflow-x-auto" tabindex="0">
    <table :class="tableClass">
      <caption v-if="props.caption" class="sr-only">{{ props.caption }}</caption>
      <thead>
        <tr>
          <th
            v-for="column in props.columns"
            :key="column.key"
            data-part="header"
            scope="col"
            :class="cellClass(column)"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="entry in renderRows" :key="entry.key" data-part="row" :data-depth="entry.depth" :data-testid="props.rowTestId ? `${props.rowTestId}.${entry.key}` : undefined">
          <td
            v-for="(column, columnIndex) in props.columns"
            :key="column.key"
            data-part="cell"
            :class="cellClass(column)"
            :data-label="props.variant === 'list' ? column.label : undefined"
          >
            <div :class="columnIndex === 0 && props.variant === 'tree' ? indentClass(entry.depth) : ''">
              <button
                v-if="columnIndex === 0 && props.variant === 'tree' && entry.hasChildren"
                type="button"
                class="ui-button ui-button--ghost ui-button--icon mr-1"
                :aria-expanded="expanded.has(entry.key)"
                :aria-label="expanded.has(entry.key) ? '收起' : '展开'"
                @click="toggle(entry.key)"
              >
                {{ expanded.has(entry.key) ? '▾' : '▸' }}
              </button>
              <slot :name="`cell-${column.key}`" :row="entry.row" :value="entry.row[column.key]">
                {{ format(entry.row[column.key]) }}
              </slot>
            </div>
          </td>
        </tr>
        <tr v-if="props.rows.length === 0">
          <td :colspan="props.columns.length" class="py-8 text-center text-text-muted">
            <slot name="empty">{{ props.emptyText }}</slot>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
