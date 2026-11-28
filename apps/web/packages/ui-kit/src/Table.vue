<script setup lang="ts">
import { computed } from 'vue'
import { cn } from './cn'
import type { TableColumn, TableRow } from './types'

// 视觉来自 _meta/_styles.yaml 的 table recipe；表头、单元格、行状态由 parts 提供。
// 组件只负责语义结构与数据投影，不定义颜色/间距。
const props = withDefaults(
  defineProps<{
    columns: TableColumn[]
    rows: TableRow[]
    rowKey?: string
    variant?: 'default' | 'compact' | 'list'
    density?: 'sm' | 'md' | 'lg'
    compact?: boolean
    caption?: string
    emptyText?: string
  }>(),
  { rowKey: '', variant: 'default', density: 'md', compact: false, caption: '', emptyText: '暂无数据' },
)

const tableClass = computed(() => {
  const variant = props.variant === 'default' && props.compact ? 'compact' : props.variant
  return cn('ui-table', `ui-table--${variant}`, `ui-table--${props.density}`)
})

function cellClass(column: TableColumn) {
  if (column.align === 'right') return 'text-right'
  if (column.align === 'center') return 'text-center'
  return 'text-left'
}

function rowId(row: TableRow, index: number) {
  if (!props.rowKey) return index
  const value = row[props.rowKey]
  return value == null ? index : String(value)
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
    <table :class="tableClass">
      <caption v-if="props.caption" class="sr-only">{{ props.caption }}</caption>
      <thead>
        <tr>
          <th
            v-for="column in props.columns"
            :key="column.key"
            scope="col"
            :class="cellClass(column)"
          >
            {{ column.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, index) in props.rows" :key="rowId(row, index)">
          <td
            v-for="column in props.columns"
            :key="column.key"
            :class="cellClass(column)"
            :data-label="props.variant === 'list' ? column.label : undefined"
          >
            <slot :name="`cell-${column.key}`" :row="row" :value="row[column.key]">
              {{ format(row[column.key]) }}
            </slot>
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
