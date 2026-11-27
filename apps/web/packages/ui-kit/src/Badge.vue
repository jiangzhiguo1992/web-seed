<script setup lang="ts">
const props = withDefaults(
  defineProps<{ variant?: 'default' | 'success' | 'warning' | 'danger' | 'info' }>(),
  { variant: 'default' },
)
</script>

<template>
  <span :class="['ui-badge', `ui-badge--${props.variant}`]">
    <slot />
  </span>
</template>
