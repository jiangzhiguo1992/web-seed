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

// 行为与无障碍由 Reka UI 提供；视觉来自 _meta/_styles.yaml 的 dialog recipe。
// 遮罩是 portal 中的独立元素，使用 token 变量在 ui-kit/styles.css 中定义。
const props = withDefaults(
  defineProps<{
    open?: boolean
    title: string
    description?: string
    triggerLabel?: string
    closeLabel?: string
  }>(),
  {
    open: false,
    description: '',
    triggerLabel: '打开',
    closeLabel: '关闭',
  },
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
      <DialogContent class="ui-dialog ui-dialog--modal">
        <DialogClose class="ui-dialog-close" :aria-label="props.closeLabel">×</DialogClose>
        <header data-part="header">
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
        <footer data-part="footer">
          <slot name="footer">
            <DialogClose as-child>
              <button type="button" class="ui-button ui-button--secondary ui-button--md">
                {{ props.closeLabel }}
              </button>
            </DialogClose>
          </slot>
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
