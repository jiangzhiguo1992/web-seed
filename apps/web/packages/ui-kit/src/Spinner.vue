<script setup lang="ts">
const props = withDefaults(
  defineProps<{ size?: 'sm' | 'md' | 'lg'; label?: string }>(),
  { size: 'md', label: '加载中' },
)
</script>

<template>
  <span
    role="status"
    :aria-label="props.label"
    :class="['ui-spinner', `ui-spinner--${props.size}`]"
  />
</template>
