<script setup lang="ts">
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import type { TabItem } from './types'

const props = withDefaults(
  defineProps<{
    modelValue?: string
    tabs: TabItem[]
    label?: string
    variant?: 'default' | 'pills'
  }>(),
  { modelValue: '', label: '标签页', variant: 'default' },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
</script>

<template>
  <TabsRoot
    :model-value="props.modelValue"
    @update:model-value="emit('update:modelValue', String($event))"
  >
    <TabsList class="ui-tabs" :aria-label="props.label">
      <TabsTrigger
        v-for="tab in props.tabs"
        data-part="trigger"
        :key="tab.value"
        :value="tab.value"
        :class="`ui-tabs--${props.variant}`"
      >
        {{ tab.label }}
      </TabsTrigger>
    </TabsList>
    <TabsContent
      v-for="tab in props.tabs"
      :key="tab.value"
      :value="tab.value"
      class="ui-tabs-panel"
    >
      <slot :name="`panel-${tab.value}`" :active="props.modelValue" />
    </TabsContent>
  </TabsRoot>
</template>
