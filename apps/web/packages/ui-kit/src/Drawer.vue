<script setup lang="ts">
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from 'reka-ui'

const props = withDefaults(
  defineProps<{
    open?: boolean
    title: string
    description?: string
    side?: 'left' | 'right' | 'bottom'
    triggerLabel?: string
  }>(),
  { open: false, description: '', side: 'right', triggerLabel: '打开' },
)
const emit = defineEmits<{ 'update:open': [value: boolean] }>()
</script>

<template>
  <DialogRoot :open="props.open" @update:open="emit('update:open', $event)">
    <DialogTrigger as-child>
      <slot name="trigger">
        <button type="button" class="ui-button ui-button--secondary ui-button--md">
          {{ props.triggerLabel }}
        </button>
      </slot>
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="ui-dialog-overlay" />
      <DialogContent :class="['ui-drawer', `ui-drawer--${props.side}`]">
        <DialogClose class="ui-dialog-close" aria-label="关闭">×</DialogClose>
        <header>
          <DialogTitle class="ui-text-heading-3">{{ props.title }}</DialogTitle>
          <DialogDescription
            :class="props.description ? 'ui-text-body-sm mt-1 text-text-muted' : 'sr-only'"
          >
            {{ props.description }}
          </DialogDescription>
        </header>
        <div class="mt-4">
          <slot />
        </div>
        <footer>
          <slot name="footer" />
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
