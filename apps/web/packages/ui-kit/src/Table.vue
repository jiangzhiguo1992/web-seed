<script lang="ts">
import { defineComponent, h } from 'vue'
import TableCore from './TableCore.vue'
import type { TableColumn, TableRow } from './types'

// 公开 Table 只保留默认视图；list/tree 由生成组件固定，避免页面传 variant 选错结构。
export default defineComponent({
  name: 'Table',
  props: {
    columns: { type: Array as () => TableColumn[], required: true },
    rows: { type: Array as () => TableRow[], required: true },
    rowKey: { type: String, default: '' },
    density: { type: String as () => 'sm' | 'md' | 'lg', default: 'md' },
    caption: { type: String, default: '' },
    emptyText: { type: String, default: '暂无数据' },
  },
  setup(props, { slots, attrs }) {
    return () => h(TableCore, { ...attrs, ...props, variant: 'default', size: 'default' }, slots)
  },
})
</script>
