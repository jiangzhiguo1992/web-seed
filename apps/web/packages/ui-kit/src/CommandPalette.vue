<script setup lang="ts">
import { DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { computed, nextTick, ref, watch } from 'vue'

export interface CommandItem {
  label: string
  value: string
  keywords?: string
}

const props = withDefaults(
  defineProps<{
    open?: boolean
    items?: CommandItem[]
    label?: string
    placeholder?: string
  }>(),
  { open: false, items: () => [], label: '命令面板', placeholder: '搜索命令' },
)
const emit = defineEmits<{ 'update:open': [value: boolean]; select: [value: string] }>()

const query = ref('')
const inputRef = ref<HTMLInputElement | null>(null)
watch(
  () => props.open,
  async (open) => {
    if (!open) return
    query.value = ''
    await nextTick()
    inputRef.value?.focus()
  },
)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.items
  return props.items.filter(
    (item) =>
      item.label.toLowerCase().includes(q) || (item.keywords ?? '').toLowerCase().includes(q),
  )
})

function choose(value: string) {
  emit('select', value)
  emit('update:open', false)
}
</script>

<template>
  <DialogRoot :open="props.open" @update:open="emit('update:open', $event)">
    <DialogPortal>
      <DialogOverlay class="ui-dialog-overlay" />
      <DialogContent
        class="ui-command_palette ui-command_palette--default"
        :aria-label="props.label"
      >
        <DialogTitle class="sr-only">{{ props.label }}</DialogTitle>
        <input
          ref="inputRef"
          data-part="input"
          v-model="query"
          class="ui-command_palette-input"
          :placeholder="props.placeholder"
          :aria-label="props.placeholder"
        />
        <ul class="mt-2">
          <li v-for="item in filtered" :key="item.value">
            <button type="button" data-part="item" class="ui-command_palette-item" @click="choose(item.value)">
              {{ item.label }}
            </button>
          </li>
        </ul>
        <p v-if="filtered.length === 0" class="ui-text-body-sm text-text-muted">没有匹配的命令</p>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
