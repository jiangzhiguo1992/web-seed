<script setup lang="ts">
import { SwitchRoot, SwitchThumb } from 'reka-ui'

const props = withDefaults(
  defineProps<{ modelValue?: boolean; disabled?: boolean; label?: string }>(),
  { modelValue: false, disabled: false, label: '开关' },
)
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()
</script>

<template>
  <SwitchRoot
    :model-value="props.modelValue"
    :disabled="props.disabled"
    :aria-label="props.label"
    class="ui-switch ui-switch--default"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <SwitchThumb class="ui-switch-thumb" />
  </SwitchRoot>
</template>
