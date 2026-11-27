<script setup lang="ts">
import { ProgressIndicator, ProgressRoot } from 'reka-ui'

const props = withDefaults(
  defineProps<{
    value?: number
    max?: number
    variant?: 'default' | 'success' | 'danger'
    label?: string
  }>(),
  { value: 0, max: 100, variant: 'default', label: '进度' },
)

const percent = () => Math.min(100, Math.max(0, (props.value / props.max) * 100))
</script>

<template>
  <ProgressRoot
    :model-value="props.value"
    :max="props.max"
    :aria-label="props.label"
    :class="['ui-progress', `ui-progress--${props.variant}`]"
  >
    <ProgressIndicator class="ui-progress-bar" :style="{ width: `${percent()}%` }" />
  </ProgressRoot>
</template>
